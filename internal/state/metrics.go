package state

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Event names the engagement cost-accounting log distinguishes.
const (
	MetricsSessionStart = "session-start"
	MetricsTurnStart    = "turn-start"
	MetricsTurnEnd      = "turn-end"
	MetricsApproval     = "approval"
	MetricsHandoff      = "handoff"
)

// MetricsDir is the version-controlled directory holding the engagement cost-accounting record: one append-only
// JSONL file per session plus the sessionless bucket. It is deliberately not gitignored — projects commit the
// files through their normal workflow, so a collecting agent reads usage from the repository alone and never
// connects to the machine where an agent works.
func MetricsDir(root string) string {
	return filepath.Join(root, "metrics")
}

// metricsNameLimit bounds how long a session id may be to name its own log verbatim.
const metricsNameLimit = 120

// MetricsSessionPath is the append-only JSONL log of one session: always one contained file directly under
// the tracked metrics/ directory. Session ids arrive from hook payloads, CLI flags, MCP and web callers and
// are not fully trusted, so they are mapped to a safe single-component file name (metricsFileName): no id
// can carry the path out of metrics/. The session itself is preserved in every event (MetricsEvent.Session),
// which is what the rollup keys on. Per-session files mean concurrent machines usually never share a file,
// so git merges usually do not conflict — the sessionless bucket is hostname-keyed and can still be shared.
func MetricsSessionPath(root, session string) string {
	return filepath.Join(MetricsDir(root), metricsFileName(session))
}

// metricsFileName maps a session id to a bounded single-component file name. A plain id (letters, digits,
// dot, dash and underscore only, within bounds, not all dots, not claiming the sessionless "unkeyed-"
// namespace) passes through verbatim to keep the human-readable metrics/<session>.jsonl layout; anything
// else becomes "sess-<sanitized prefix>-<sha256 of the full id>", collision-resistant and distinct from the
// unkeyed bucket's namespace. Containment is absolute; two deliberately crafted ids could still name one
// file, which merges their lines without misattributing them (every event carries its own session).
func metricsFileName(session string) string {
	if isPlainSessionName(session) {
		return session + ".jsonl"
	}
	sum := sha256.Sum256([]byte(session))
	prefix := sanitizeHostName(session)
	if len(prefix) > 32 {
		prefix = prefix[:32]
	}
	prefix = strings.TrimRight(prefix, "-.")
	if prefix == "" {
		prefix = "unknown"
	}
	return fmt.Sprintf("sess-%s-%x.jsonl", prefix, sum[:8])
}

// isPlainSessionName reports whether a session id is safe to use verbatim as a single-component file name.
func isPlainSessionName(session string) bool {
	if session == "" || len(session) > metricsNameLimit || strings.HasPrefix(session, "unkeyed-") {
		return false
	}
	if strings.Trim(session, ".") == "" {
		return false // "." or "..": all dots name no file
	}
	for i := 0; i < len(session); i++ {
		switch c := session[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

// MetricsUnkeyedPath is the bucket for events no session keys — a board approval with no writer lease held, say.
// It is named by hostname so machines appending to the same repository never share a file; the project commits
// the result like any other tracked file.
func MetricsUnkeyedPath(root string) string {
	return filepath.Join(MetricsDir(root), metricsLogName(""))
}

// metricsLogName is the single-component name of the log an event appends to: the session's own file, or the
// hostname-keyed unkeyed bucket when no session keys the event. The name never carries a path separator or a
// "..", so it stays contained under metrics/ however the session id was crafted.
func metricsLogName(session string) string {
	if session == "" {
		host, err := os.Hostname()
		if err != nil || host == "" {
			host = "unknown"
		}
		return "unkeyed-" + sanitizeHostName(host) + ".jsonl"
	}
	return metricsFileName(session)
}

// sanitizeHostName makes a hostname safe as a filename: one character per byte, filesystem-hostile characters
// replaced with "-", truncated before the 255-byte name limit.
func sanitizeHostName(host string) string {
	var b strings.Builder
	for _, r := range host {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '.', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
		if b.Len() >= 120 {
			break
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}

// MetricsEvent is one entry of the cost-accounting log: a timestamped identity record of when work happened, under
// which session, agent, branch and head commit. It deliberately carries no prompt text, no token counts and no
// currency amounts; cost joins offline from host-side usage data by session id.
type MetricsEvent struct {
	Ts       time.Time `json:"ts"`
	Event    string    `json:"event"`
	Session  string    `json:"session"`
	Agent    string    `json:"agent,omitempty"`
	Branch   string    `json:"branch,omitempty"`
	SHA      string    `json:"sha,omitempty"`
	Mode     string    `json:"mode,omitempty"`
	Issue    int       `json:"issue,omitempty"`
	Change   string    `json:"change,omitempty"`
	Approver string    `json:"approver,omitempty"`
}

// ErrMetricsLockBusy reports that the append's bounded state-lock acquisition timed out and the event was
// skipped. Cost-accounting events are best effort: hooks run under a 100ms hard ceiling, so a metrics append
// never waits on a lock held longer than metricsLockBudget.
var ErrMetricsLockBusy = errors.New("state lock busy")

// metricsLockBudget bounds how long a best-effort metrics append waits for the state lock before skipping.
const metricsLockBudget = 50 * time.Millisecond

// AppendEvent appends one event as a single JSON line to the session's file under the tracked metrics/
// directory, creating it when missing; sessionless events go to the hostname-keyed unkeyed bucket. The append
// runs under the same state lock every other writer takes, so events serialize against each other, but its
// acquisition is bounded: a lock held past metricsLockBudget skips the append with ErrMetricsLockBusy rather
// than blocking hook output. The recording switch ("metrics_off") is re-checked authoritatively under the
// lock, so a disable preceding the write is always observed. Hooks only write files and never run git — the
// project commits the metrics/ files through its normal workflow. Callers on the hook path drop the error: a
// failing append never changes a hook's output or exit status.
func AppendEvent(root string, ev MetricsEvent) error {
	return appendEventBounded(root, ev, metricsLockBudget)
}

func appendEventBounded(root string, ev MetricsEvent, budget time.Duration) error {
	dir := filepath.Join(root, ".ateam")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create .ateam dir: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(dir, "state.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open state lock: %w", err)
	}
	deadline := time.Now().Add(budget)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			_ = f.Close()
			return fmt.Errorf("acquire state lock: %w", err)
		}
		if !time.Now().Before(deadline) {
			_ = f.Close()
			return ErrMetricsLockBusy
		}
		time.Sleep(time.Millisecond)
	}
	defer func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}()
	return appendEventUnderLock(root, ev)
}

// metricsLeafOpen opens one leaf of the metrics directory without following symlinks, under the fd of the
// directory the Root already bounded inside the checkout. It is a variable so a test can deterministically
// interleave a leaf replacement between classification (enumeration, or the directory open) and this open —
// the window a static symlink fixture cannot reach. The open goes through golang.org/x/sys/unix, whose
// Openat exists on every platform ateam is documented to serve (the stdlib syscall package has Openat on
// Linux but not on Darwin); O_CLOEXEC is added here so a transient stats or writer descriptor is never
// inherited by a subprocess the board starts concurrently.
var metricsLeafOpen = func(dirfd int, name string, flags int, perm uint32) (int, error) {
	fd, err := unix.Openat(dirfd, name, flags|unix.O_CLOEXEC, perm)
	if err != nil {
		return -1, err
	}
	return fd, nil
}

func appendEventUnderLock(root string, ev MetricsEvent) error {
	// The off switch is checked here, under the append lock, so every caller observes a disable that
	// preceded the write: a snapshot read before a slow forge round-trip (the board approval path) must
	// not resurrect recording. An unreadable state file counts as recording: the switch is a request,
	// and a corrupt cache is not one.
	if st, err := Load(root); err == nil && st.MetricsOff {
		return nil
	}
	if ev.Ts.IsZero() {
		ev.Ts = time.Now().UTC()
	}
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	// Containment for the metrics directory comes from the checkout-rooted Root; the leaf rule is then
	// enforced by the open itself, not by a check before it. Rooted opens deliberately follow
	// in-checkout symlinks, so a leaf swapped between a pre-open check and the open could carry the
	// write through a link — and with O_CREAT, creation would go through a dangling link's target too.
	// Instead the directory is opened through the Root — which bounds it inside the checkout — with a
	// nonblocking open so a planted FIFO cannot stall the hook before the descriptor's directory check
	// refuses it, and the leaf is opened with a single no-follow openat under that directory's descriptor:
	// a leaf that is — or has become — a symlink fails with ELOOP, a dangling one creates nothing, and the
	// descriptor the regular check below validates is the descriptor written to. Writer and reader share one
	// validity rule: a log is a regular file directly in metrics/, and a symlink leaf is not a log to either
	// side.
	rootDir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer rootDir.Close()
	if err := rootDir.MkdirAll("metrics", 0o755); err != nil {
		return err
	}
	dirFile, err := rootDir.OpenFile("metrics", os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer dirFile.Close()
	if info, err := dirFile.Stat(); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("metrics is not a directory")
	}
	// The name is one safe single component, so the openat stays under the contained directory fd.
	// O_NONBLOCK keeps a planted FIFO from stalling the hook; the descriptor check then refuses it (or
	// any other non-regular entry) instead of writing through.
	name := metricsLogName(ev.Session)
	fd, err := metricsLeafOpen(int(dirFile.Fd()), name,
		unix.O_RDWR|unix.O_CREAT|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0o644)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return fmt.Errorf("metrics log %s is a symlink; logs must be regular files directly in metrics/", name)
		}
		return err
	}
	f := os.NewFile(uintptr(fd), filepath.Join("metrics", name))
	defer f.Close()
	if info, err := f.Stat(); err != nil {
		return err
	} else if !info.Mode().IsRegular() {
		return fmt.Errorf("metrics log %s is not a regular file", name)
	}
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		return err
	}
	// A crashed write can leave the log unterminated; delimit that torn tail so this event starts on
	// its own line and survives later reads instead of being joined onto and lost with the fragment.
	if info, err := f.Stat(); err == nil && info.Size() > 0 {
		tail := make([]byte, 1)
		if _, err := f.ReadAt(tail, info.Size()-1); err == nil && tail[0] != '\n' {
			if _, err := f.Write([]byte("\n")); err != nil {
				return err
			}
		}
	}
	_, err = f.Write(append(line, '\n'))
	return err
}

// ReadEvents reads every metrics/*.jsonl file and returns its events merge-sorted by timestamp, so the rollup
// sees one coherent history across sessions and machines. A missing directory (or checkout) is empty, not an
// error. Lines that are not valid JSON or carry no event name are skipped rather than failing the read, so one
// torn line cannot hide the rest of the history. The metrics directory is opened through a checkout-rooted
// Root with a nonblocking open, so a planted FIFO cannot stall the read — a FIFO opened for reading blocks
// until some writer shows up, and the descriptor's directory check refuses it without waiting — and a
// metrics/ swapped for a symlink out of the checkout is refused instead of the target being read; the
// directory is then listed literally, not globbed: a checkout path can carry glob metacharacters
// (client[west] and the like) that Glob would misread as a pattern and match nothing.
// Only regular entries directly in metrics/ are logs — never directories, symlinks or other files — and
// each listed leaf is opened with a no-follow openat under that directory's descriptor, so a leaf swapped
// between enumeration and open fails with ELOOP and is skipped: stats only ever reads files it opened as
// regular, and a symlink leaf is not a log to the read side either, matching the write side's refusal.
func ReadEvents(root string) ([]MetricsEvent, error) {
	rootDir, err := os.OpenRoot(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer rootDir.Close()
	metrics, err := rootDir.OpenFile("metrics", os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer metrics.Close()
	if info, err := metrics.Stat(); err != nil {
		return nil, err
	} else if !info.IsDir() {
		return nil, fmt.Errorf("metrics is not a directory")
	}
	entries, err := metrics.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	var events []MetricsEvent
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}
		fd, err := metricsLeafOpen(int(metrics.Fd()), entry.Name(),
			unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
		if err != nil {
			if errors.Is(err, unix.ELOOP) || errors.Is(err, fs.ErrNotExist) {
				continue // linked or removed between enumeration and open
			}
			return nil, err
		}
		f := os.NewFile(uintptr(fd), filepath.Join("metrics", entry.Name()))
		if info, err := f.Stat(); err != nil {
			_ = f.Close()
			return nil, err
		} else if !info.Mode().IsRegular() {
			_ = f.Close()
			continue // replaced with a non-regular entry after enumeration
		}
		fileEvents, err := readEventFile(f)
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		events = append(events, fileEvents...)
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Ts.Before(events[j].Ts) })
	return events, nil
}

func readEventFile(f *os.File) ([]MetricsEvent, error) {
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	var events []MetricsEvent
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var ev MetricsEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil || ev.Event == "" {
			continue
		}
		events = append(events, ev)
	}
	return events, nil
}

// StatsRollup is what ateam stats prints as one JSON object.
type StatsRollup struct {
	Sessions []SessionRollup `json:"sessions"`
	Totals   Totals          `json:"totals"`
}

// SessionRollup rolls one session's events up: turn counts, the duration of its turn-start to turn-end turns,
// approvals and handoffs keyed to it, and the last-seen agent, branch and head commit.
type SessionRollup struct {
	Session    string `json:"session"`
	Agent      string `json:"agent,omitempty"`
	Branch     string `json:"branch,omitempty"`
	SHA        string `json:"sha,omitempty"`
	Turns      int    `json:"turns"`
	DurationMS int64  `json:"duration_ms"`
	Approvals  int    `json:"approvals"`
	Handoffs   int    `json:"handoffs"`
}

// Totals sums the rollup over every session and carries the approvals no session is keyed to (the board approves
// in its own context, and only the writer lease, when held, gives one).
type Totals struct {
	Sessions   int   `json:"sessions"`
	Turns      int   `json:"turns"`
	DurationMS int64 `json:"duration_ms"`
	Approvals  int   `json:"approvals"`
	Handoffs   int   `json:"handoffs"`
}

// RollupMetrics groups events per session in first-seen order. Sessions always marshal as `[]`, never null,
// matching the doctor report convention (#621): a repository with no log prints the empty rollup.
func RollupMetrics(events []MetricsEvent) StatsRollup {
	rollup := StatsRollup{Sessions: []SessionRollup{}, Totals: Totals{}}
	bySession := map[string]*SessionRollup{}
	var order []string
	// Pending turn-starts, paired with each session's turn-ends: a turn's duration is prompt boundary
	// to boundary, so the idle gap before the first prompt and between turns belongs to no turn. Hook
	// events for one session are serial, so a second turn-start arriving before any turn-end means the
	// earlier turn was interrupted — a crashed host or a killed session, with its turn-end never written:
	// the newest start supersedes the abandoned one, and the interrupted turn contributes no duration
	// rather than lending its age to the next end. A turn-end consumes the pending start; a turn-end
	// without a pending start still counts the turn. Session-start events identify the session but anchor
	// no duration.
	pending := map[string]time.Time{}
	for _, ev := range events {
		sess := ev.Session
		sr := bySession[sess]
		if sr == nil && sess != "" {
			sr = &SessionRollup{Session: sess}
			bySession[sess] = sr
			order = append(order, sess)
		}
		if sr != nil {
			if ev.Agent != "" {
				sr.Agent = ev.Agent
			}
			if ev.Branch != "" {
				sr.Branch = ev.Branch
			}
			if ev.SHA != "" {
				sr.SHA = ev.SHA
			}
		}
		switch ev.Event {
		case MetricsTurnStart:
			pending[sess] = ev.Ts
		case MetricsTurnEnd:
			rollup.Totals.Turns++
			if sr != nil {
				sr.Turns++
			}
			if t, ok := pending[sess]; ok {
				delete(pending, sess)
				d := ev.Ts.Sub(t).Milliseconds()
				rollup.Totals.DurationMS += d
				if sr != nil {
					sr.DurationMS += d
				}
			}
		case MetricsApproval:
			rollup.Totals.Approvals++
			if sr != nil {
				sr.Approvals++
			}
		case MetricsHandoff:
			rollup.Totals.Handoffs++
			if sr != nil {
				sr.Handoffs++
			}
		}
	}
	rollup.Totals.Sessions = len(order)
	for _, sess := range order {
		rollup.Sessions = append(rollup.Sessions, *bySession[sess])
	}
	return rollup
}
