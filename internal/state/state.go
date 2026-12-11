// Package state manages hybrid repository state across git worktrees, GitHub/Gitea, OpenSpec, and the local .ateam cache.
package state

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/c360studio/ateam/internal/review"
)

// BuildCommit can be stamped at link time via -ldflags "-X github.com/c360studio/ateam/internal/state.BuildCommit=<sha>".
var BuildCommit string

// BuildRevision returns the short and full build revision embedded in the binary and whether the build tree was dirty.
// A `go install <module>@<tag>` binary carries no vcs.revision, so its revision is the tag (see IsModuleTag);
// a pseudo-version yields the 12-char commit it embeds (#251).
func BuildRevision() (shortRev, fullRev string, modified bool) {
	info, ok := debug.ReadBuildInfo()
	return buildRevision(BuildCommit, info, ok)
}

// pseudoVersionRe matches a Go pseudo-version and captures its 12-char commit
// (vX.0.0-ts-rev, vX.Y.Z-pre.0.ts-rev, vX.Y.(Z+1)-0.ts-rev).
var pseudoVersionRe = regexp.MustCompile(`^v\d+\.(?:0\.0-|\d+\.\d+-(?:[^+]*\.)?0\.)\d{14}-([0-9a-f]{12})(?:\+incompatible)?$`)

func buildRevision(stamped string, info *debug.BuildInfo, ok bool) (shortRev, fullRev string, modified bool) {
	if raw := strings.TrimSpace(stamped); raw != "" {
		return shortSHA(raw), raw, false
	}
	if !ok || info == nil {
		return "unknown", "", false
	}
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			fullRev = strings.TrimSpace(s.Value)
		case "vcs.modified":
			modified = strings.TrimSpace(s.Value) == "true"
		}
	}
	if fullRev != "" {
		return shortSHA(fullRev), fullRev, modified
	}
	v := strings.TrimSpace(info.Main.Version)
	if m := pseudoVersionRe.FindStringSubmatch(v); m != nil {
		return shortSHA(m[1]), m[1], false
	}
	if IsModuleTag(v) {
		return v, v, false
	}
	return "unknown", "", false
}

func shortSHA(rev string) string {
	if len(rev) > 7 {
		return rev[:7]
	}
	return rev
}

// IsModuleTag reports whether a build revision is a module version tag (a `go install <module>@<tag>` binary)
// rather than a commit. It relies on BuildCommit stamps being hex SHAs (Taskfile stamps `git rev-parse HEAD`),
// like vcs.revision; the fallbacks are "dev" / "unknown", so a leading "v" decides it.
func IsModuleTag(rev string) bool {
	return strings.HasPrefix(strings.TrimSpace(rev), "v")
}

// BuildLabel returns a compact build provenance identifier (e.g. "9f11a42", "9f11a42-dirty", "module", or "unknown").
func BuildLabel() string {
	info, ok := debug.ReadBuildInfo()
	return buildLabel(BuildCommit, info, ok)
}

func buildLabel(stamped string, info *debug.BuildInfo, ok bool) string {
	shortRev, _, modified := buildRevision(stamped, info, ok)
	if IsModuleTag(shortRev) {
		return "module" // the tag itself is the release version beside it (#251)
	}
	if modified && shortRev != "unknown" && shortRev != "dev" {
		return shortRev + "-dirty"
	}
	return shortRev
}

// Version overrides the release version when stamped at link time via
// -ldflags "-X github.com/c360studio/ateam/internal/state.Version=<v>". Left
// empty, ReleaseVersion reads the module version the Go toolchain embeds from
// VCS, so a build of a release tag reports that tag without a source edit (#193).
var Version string

// ReleaseVersion returns the stamped Version, else the embedded main module
// version (a tag, or a pseudo-version between tags), else "dev".
func ReleaseVersion() string {
	info, ok := debug.ReadBuildInfo()
	return releaseVersion(Version, info, ok)
}

func releaseVersion(stamped string, info *debug.BuildInfo, ok bool) string {
	if v := strings.TrimSpace(stamped); v != "" {
		return v
	}
	if ok && info != nil {
		if v := strings.TrimSpace(info.Main.Version); v != "" && v != "(devel)" {
			return v
		}
	}
	return "dev"
}

// VersionString formats the human-readable CLI version including build provenance.
func VersionString() string {
	info, ok := debug.ReadBuildInfo()
	return versionString(Version, BuildCommit, info, ok)
}

func versionString(version, commit string, info *debug.BuildInfo, ok bool) string {
	return fmt.Sprintf("ateam %s (%s)", releaseVersion(version, info, ok), buildLabel(commit, info, ok))
}

// ReadDiskBinaryBuild inspects ./bin/ateam in root (if present) and returns its short build revision and label.
// With no revision it labels why: "absent" when there is no binary, "unreadable" when --version
// fails or prints no "(build)" — never the running build, which would hide a stale binary (#121).
func ReadDiskBinaryBuild(ctx context.Context, root string) (shortRev, label string) {
	if strings.TrimSpace(root) == "" {
		return "", ""
	}
	binPath := filepath.Join(root, "bin", "ateam")
	if info, err := os.Stat(binPath); err != nil || info.IsDir() {
		return "", "absent"
	}
	_, label = ReadBinaryVersion(ctx, binPath)
	shortRev = strings.TrimSuffix(label, "-dirty")
	if label == "unreadable" {
		shortRev = ""
	}
	return shortRev, label
}

// ReadBinaryVersion runs `<path> --version` and returns the release version and build label it prints
// ("ateam v0.3.3 (module)" -> "v0.3.3", "module"); the label is "unreadable" when it fails or names no build.
func ReadBinaryVersion(ctx context.Context, path string) (version, label string) {
	// 10s, not 2s: --version exits at once, so this only guards a hung binary.
	// Under a full -race suite a 2s spawn timed out and the running build was
	// reported as the disk build (#116). Not on the <10ms hook path.
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, path, "--version").Output()
	if err != nil {
		return "", "unreadable"
	}
	line := strings.TrimSpace(string(out))
	openIdx := strings.LastIndex(line, "(")
	closeIdx := strings.LastIndex(line, ")")
	if openIdx < 0 || closeIdx <= openIdx+1 {
		return "", "unreadable"
	}
	label = strings.TrimSpace(line[openIdx+1 : closeIdx])
	label = strings.TrimSpace(strings.TrimPrefix(label, "build="))
	if strings.TrimSuffix(label, "-dirty") == "" {
		return "", "unreadable"
	}
	if fields := strings.Fields(line[:openIdx]); len(fields) >= 2 {
		version = fields[1]
	}
	return version, label
}

// MCPProcess describes a running `ateam mcp` server process recorded in .ateam/mcp-processes.json.
type MCPProcess struct {
	PID         int        `json:"pid"`
	PPID        int        `json:"ppid,omitempty"`
	BuildCommit string     `json:"build_commit"`
	FullCommit  string     `json:"full_commit,omitempty"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	StartToken  string     `json:"start_token,omitempty"`
	// Repo is "other" when the process serves another repository: it is not in this root's
	// registry and its working directory is outside this root and its linked worktrees (#151).
	Repo string `json:"repo,omitempty"`
}

func mcpProcessesPath(root string) string {
	return filepath.Join(root, ".ateam", "mcp-processes.json")
}

func mcpRegistryRoot(root string) string {
	root = strings.TrimSpace(root)
	if root == "" {
		return ""
	}
	if commonDir, ok := GitCommonDir(root); ok {
		if filepath.Base(commonDir) == ".git" {
			if mainRoot := filepath.Dir(commonDir); mainRoot != "" {
				return filepath.Clean(mainRoot)
			}
		}
		return filepath.Clean(commonDir)
	}
	return filepath.Clean(root)
}

func mcpCandidateRoots(root string) []string {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil
	}
	seen := make(map[string]bool)
	var roots []string
	addRoot := func(r string) {
		r = strings.TrimSpace(r)
		if r == "" {
			return
		}
		clean := filepath.Clean(r)
		if !seen[clean] {
			seen[clean] = true
			roots = append(roots, clean)
		}
	}
	addRoot(mcpRegistryRoot(root))
	addRoot(root)
	if commonDir, ok := GitCommonDir(root); ok {
		if filepath.Base(commonDir) == ".git" {
			addRoot(filepath.Dir(commonDir))
		}
		wtBase := filepath.Join(commonDir, "worktrees")
		if entries, err := os.ReadDir(wtBase); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() {
					continue
				}
				gitdirFile := filepath.Join(wtBase, ent.Name(), "gitdir")
				raw, err := os.ReadFile(gitdirFile)
				if err != nil {
					continue
				}
				gd := strings.TrimSpace(string(raw))
				if gd == "" {
					continue
				}
				if !filepath.IsAbs(gd) {
					gd = filepath.Join(wtBase, ent.Name(), filepath.FromSlash(gd))
				}
				addRoot(filepath.Dir(filepath.Clean(gd)))
			}
		}
	}
	return roots
}

// InRepository reports whether dir is root, a linked worktree of root's repository, or a
// directory inside one of them. It reads only git metadata files, no subprocess (#151).
func InRepository(root, dir string) bool {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return false
	}
	dirs := []string{filepath.Clean(dir)}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil && resolved != dirs[0] {
		dirs = append(dirs, resolved)
	}
	for _, r := range mcpCandidateRoots(root) {
		roots := []string{r}
		if resolved, err := filepath.EvalSymlinks(r); err == nil && resolved != r {
			roots = append(roots, resolved)
		}
		for _, cr := range roots {
			for _, d := range dirs {
				if d == cr || strings.HasPrefix(d, cr+string(filepath.Separator)) {
					return true
				}
			}
		}
	}
	return false
}

func readProcessStartAndArgs(pid int) (lstart, args string, ok bool) {
	if pid <= 0 {
		return "", "", false
	}
	cctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(cctx, "ps", "-p", strconv.Itoa(pid), "-o", "lstart=,args=")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return "", "", false
	}
	for _, rawLine := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		fields := strings.Fields(strings.TrimSpace(rawLine))
		if len(fields) >= 6 {
			return strings.Join(fields[:5], " "), strings.Join(fields[5:], " "), true
		}
	}
	return "", "", false
}

func isRecordedMCPProcessValid(p MCPProcess) bool {
	if p.PID <= 0 || !IsProcessAlive(p.PID) {
		return false
	}
	if p.PID == os.Getpid() {
		return true
	}
	lstart, args, ok := readProcessStartAndArgs(p.PID)
	if !ok {
		return true
	}
	if strings.TrimSpace(p.StartToken) != "" && lstart != "" && strings.TrimSpace(p.StartToken) != lstart {
		return false
	}
	cmdFields := strings.Fields(args)
	if len(cmdFields) == 0 {
		return false
	}
	base := filepath.Base(cmdFields[0])
	if (base == "ateam" || base == "ateam.exe") && len(cmdFields) >= 2 && cmdFields[1] == "mcp" {
		return true
	}
	if strings.HasSuffix(base, ".test") || strings.HasSuffix(base, ".test.exe") {
		return true
	}
	return false
}

func writeMCPProcessesAtomic(root string, procs []MCPProcess) error {
	dir := filepath.Join(root, ".ateam")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(procs, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "mcp-processes.json.*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, mcpProcessesPath(root)); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// LoadLiveMCPProcesses returns active MCPProcess entries recorded across the repository and its linked worktrees whose OS PIDs are alive and verified.
func LoadLiveMCPProcesses(root string) []MCPProcess {
	roots := mcpCandidateRoots(root)
	if len(roots) == 0 {
		return nil
	}
	seen := make(map[int]bool)
	var live []MCPProcess
	for _, r := range roots {
		data, err := os.ReadFile(mcpProcessesPath(r))
		if err != nil {
			continue
		}
		var all []MCPProcess
		if err := json.Unmarshal(data, &all); err != nil {
			continue
		}
		for _, p := range all {
			if !seen[p.PID] && isRecordedMCPProcessValid(p) {
				seen[p.PID] = true
				live = append(live, p)
			}
		}
	}
	return live
}

// RegisterMCPProcess records the current process in the repository-wide .ateam/mcp-processes.json and returns an unregister cleanup function.
func RegisterMCPProcess(root, buildLabel, fullCommit string) func() {
	regRoot := mcpRegistryRoot(root)
	if regRoot == "" {
		return func() {}
	}
	pid := os.Getpid()
	now := time.Now().UTC()
	lstart, _, _ := readProcessStartAndArgs(pid)
	_ = WithLock(regRoot, func() error {
		live := LoadLiveMCPProcesses(root)
		filtered := make([]MCPProcess, 0, len(live)+1)
		for _, p := range live {
			if p.PID != pid {
				filtered = append(filtered, p)
			}
		}
		filtered = append(filtered, MCPProcess{
			PID:         pid,
			BuildCommit: strings.TrimSpace(buildLabel),
			FullCommit:  strings.TrimSpace(fullCommit),
			StartedAt:   &now,
			StartToken:  lstart,
		})
		return writeMCPProcessesAtomic(regRoot, filtered)
	})
	return func() {
		_ = WithLock(regRoot, func() error {
			live := LoadLiveMCPProcesses(root)
			var kept []MCPProcess
			for _, p := range live {
				if p.PID != pid {
					kept = append(kept, p)
				}
			}
			for _, cand := range mcpCandidateRoots(root) {
				// A stale worktree registration can name a path now holding another repository; never
				// delete that repository's registry (#534 R1).
				if cand != regRoot && SameRepository(root, cand) {
					_ = os.Remove(mcpProcessesPath(cand))
				}
			}
			if len(kept) == 0 {
				_ = os.Remove(mcpProcessesPath(regRoot))
				return nil
			}
			return writeMCPProcessesAtomic(regRoot, kept)
		})
	}
}

// DisciplineMode represents whether the Ponytail decision-ladder reminder is on or off.
type DisciplineMode string

// Supported Ponytail discipline modes.
const (
	ModeOn  DisciplineMode = "on"
	ModeOff DisciplineMode = "off"
)

// NormalizeMode validates and normalizes a discipline mode string.
func NormalizeMode(raw string) (DisciplineMode, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "on", "":
		return ModeOn, true
	case "off", "stop", "normal":
		return ModeOff, true
	default:
		return ModeOn, false
	}
}

// Handoff holds the 5-field SemEngine pickup prompt plus deterministic git metadata.
type Handoff struct {
	Goal          string    `json:"goal"`
	Addresses     string    `json:"addresses"`
	Constraints   string    `json:"constraints"`
	DoneWhen      string    `json:"done_when"`
	ChecksToRun   string    `json:"checks_to_run"`
	Agent         string    `json:"agent,omitempty"`
	SessionID     string    `json:"session_id,omitempty"`
	Branch        string    `json:"branch"`
	CheckpointSHA string    `json:"checkpoint_sha"`
	Dirty         bool      `json:"dirty"`
	AutoCompacted bool      `json:"auto_compacted,omitempty"`
	Stale         bool      `json:"stale,omitempty"`
	StaleReason   string    `json:"stale_reason,omitempty"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// SameCommitSHA reports whether two commit SHA prefixes refer to the same commit.
func SameCommitSHA(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	if a == "" || b == "" || a == "uncommitted" || b == "uncommitted" {
		return a == b
	}
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

var (
	handoffGoalSubjectPRRe = regexp.MustCompile(`(?i)^\s*(?:(?:review(?:\s+and\s+merge)?|merge|land|fix|finish|close)\s+)?(?:\bpr\s*#|\bpull[s]?/)([1-9][0-9]*)\b`)
	handoffPRRefRe         = regexp.MustCompile(`(?i)\b(?:pr\s*#|pull[s]?/)([1-9][0-9]*)\b`)
)

func isPRCard(c BoardCard) bool {
	return c.Type == "pr" || strings.Contains(c.ID, "-PR-") || strings.HasPrefix(c.ID, "PR-")
}

func cardPRNumber(c BoardCard) int {
	if c.Number > 0 {
		return c.Number
	}
	for _, prefix := range []string{"GH-PR-", "GT-PR-", "PR-"} {
		if raw, ok := strings.CutPrefix(c.ID, prefix); ok {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

// FormatFiveFieldPrompt formats the canonical 5-field SemEngine pickup block.
func FormatFiveFieldPrompt(h Handoff) string {
	valOrNone := func(s string) string {
		s = strings.TrimSpace(s)
		if s == "" {
			return "none"
		}
		return s
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Goal: %s\n", valOrNone(h.Goal))
	fmt.Fprintf(&b, "Addresses: %s\n", valOrNone(h.Addresses))
	fmt.Fprintf(&b, "Constraints: %s\n", valOrNone(h.Constraints))
	fmt.Fprintf(&b, "Done when: %s\n", valOrNone(h.DoneWhen))
	fmt.Fprintf(&b, "Checks to run: %s\n", valOrNone(h.ChecksToRun))
	return b.String()
}

// Worktree describes an active git worktree.
type Worktree struct {
	Path            string    `json:"path"`
	Head            string    `json:"head"`
	Branch          string    `json:"branch"`
	Agent           string    `json:"agent,omitempty"`
	Subject         string    `json:"subject,omitempty"`
	HeadCommittedAt time.Time `json:"head_committed_at,omitzero"`
	Dirty           *bool     `json:"dirty,omitempty"`
	AheadCount      int       `json:"ahead_count,omitempty"`
	BehindCount     int       `json:"behind_count,omitempty"`
	MergedIntoMain  bool      `json:"merged_into_main,omitempty"`
}

// GitStatus captures the deterministic git and worktree state of a repository.
type GitStatus struct {
	Branch     string     `json:"branch"`
	HeadSHA    string     `json:"head_sha"`
	Dirty      bool       `json:"dirty"`
	DirtyFiles []string   `json:"dirty_files,omitempty"`
	RemoteURL  string     `json:"remote_url,omitempty"`
	UserName   string     `json:"user_name,omitempty"`
	UserEmail  string     `json:"user_email,omitempty"`
	Worktrees  []Worktree `json:"worktrees,omitempty"`
	// DefaultRemoteRef ("origin/main" or "origin/master", or origin/<DefaultBranch>) and DefaultRemoteHead are the
	// default branch's remote-tracking ref and tip already on disk; DefaultAheadOfRemote
	// counts local commits on that branch not on the remote (#210), DefaultBehindRemote
	// remote commits not yet on the local branch (#251).
	DefaultRemoteRef     string `json:"default_remote_ref,omitempty"`
	DefaultRemoteHead    string `json:"default_remote_head,omitempty"`
	DefaultAheadOfRemote int    `json:"default_ahead_of_remote,omitempty"`
	DefaultBehindRemote  int    `json:"default_behind_remote,omitempty"`
	// WholeReview is what landed on DefaultRemoteRef since the newest review/whole/ tag (#399); nil when
	// there is no remote default branch to count against.
	WholeReview *WholeReview `json:"whole_review,omitempty"`
	// DefaultBranch is default_branch from .agents/ateam.json; empty keeps main and master both default (#333).
	DefaultBranch string `json:"default_branch,omitempty"`
}

// BoardCard represents an issue, PR claim, or OpenSpec item on the PM board.
type BoardCard struct {
	ID        string   `json:"id"`
	Number    int      `json:"number,omitempty"`
	Title     string   `json:"title"`
	Column    string   `json:"column"` // needs-decision, backlog, in-progress, in-review, blocked, done
	Type      string   `json:"type"`   // issue, epic, pr, spec
	Merged    bool     `json:"merged,omitempty"`
	HeadSHA   string   `json:"head_sha,omitempty"`
	Labels    []string `json:"labels,omitempty"`
	Agent     string   `json:"agent,omitempty"`
	Branch    string   `json:"branch,omitempty"`
	Spec      string   `json:"spec,omitempty"`
	Milestone string   `json:"milestone,omitempty"`
	// MilestoneDescription carries the milestone's Order: and After: lines; DependsOn is an open issue's
	// Depends on: issues and Claims the issues an open PR closes or addresses; CommentsUnread means the sync did not
	// read the item's comments in full, so an issue's DependsOn may be short (#418) and a PR keeps its cached review
	// fields (#611).
	MilestoneDescription string `json:"milestone_description,omitempty"`
	DependsOn            []int  `json:"depends_on,omitempty"`
	Claims               []int  `json:"claims,omitempty"`
	CommentsUnread       bool   `json:"comments_unread,omitempty"`
	HoldReason           string `json:"hold_reason,omitempty"`
	Decision             string `json:"decision,omitempty"`
	// Review is the newest review record comment on an open PR whose branch has
	// a local worktree, as the last sync read it (#295).
	Review *review.RecordComment `json:"review,omitempty"`
	// Rejections are the REQUEST CHANGES records the last sync read on such a PR, oldest first, and RoundsContinue
	// the count its newest review-rounds-continue: line names; ateam review request reads both (#411).
	Rejections     []ReviewRound `json:"rejections,omitempty"`
	RoundsContinue int           `json:"rounds_continue,omitempty"`
	// ReviewURL and HandoffURL link the newest record and handoff-block comments the last sync read; they feed
	// commit status target URLs only and are never cached (#302).
	ReviewURL  string    `json:"-"`
	HandoffURL string    `json:"-"`
	Forge      string    `json:"forge,omitempty"` // github, gitea, local
	URL        string    `json:"url,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// ReviewRound is one review record a sync read, with its comment's link (#411).
type ReviewRound struct {
	review.RecordComment
	URL string `json:"url,omitempty"`
}

// WriterLease tracks the most recent active agent writer in .ateam/writer.json.
type WriterLease struct {
	Agent     string    `json:"agent"`
	SessionID string    `json:"session_id,omitempty"`
	PID       int       `json:"pid"`
	LastSeen  time.Time `json:"last_seen"`
	// HcTerminalID is recorded only inside a herdr app terminal (HC_TERMINAL_ID); it
	// names a live terminal, unlike the short-lived hook PID (#537).
	HcTerminalID string `json:"hc_terminal_id,omitempty"`
	// HerdrPaneID is recorded only inside a herdr CLI pane (HERDR_ENV=1 with
	// HERDR_PANE_ID); a pane inside an hc terminal records both ids (#558).
	HerdrPaneID string `json:"herdr_pane_id,omitempty"`
	// Host and PIDNamespace say where PID means anything; a PID check from anywhere else proves nothing (#284).
	Host         string `json:"host,omitempty"`
	PIDNamespace string `json:"pid_ns,omitempty"`
}

// State is the cached local state stored in gitignored .ateam/state.json.
type State struct {
	Mode DisciplineMode `json:"mode"`
	// MetricsOff is the documented off switch for the local engagement cost accounting: when true, no metrics
	// event appends. It rides in existing state (set "metrics_off": true in .ateam/state.json), so no new config
	// surface is added (engagement-cost-accounting design D2).
	MetricsOff       bool          `json:"metrics_off,omitempty"`
	Forge            ForgeConfig   `json:"forge"`
	Forges           []ForgeConfig `json:"forges,omitempty"`
	ForgesConfigured bool          `json:"forges_configured,omitempty"`
	// ForgesFromSettings marks Forge/Forges as copied from .agents/ateam.json, so a refresh after the list
	// is removed (or the file is deleted or invalid) drops them; BoardForges holds the board-edited
	// configuration that list shadowed, restored then (#333).
	ForgesFromSettings bool                        `json:"forges_from_settings,omitempty"`
	BoardForges        *ForgeSnapshot              `json:"board_forges,omitempty"`
	LastHandoff        *Handoff                    `json:"last_handoff,omitempty"`
	Handoffs           map[string]*Handoff         `json:"handoffs,omitempty"`
	Writer             *WriterLease                `json:"writer,omitempty"`
	TaskLease          *TaskLease                  `json:"-"`
	TaskLeaseError     string                      `json:"-"`
	WriterLeaseError   string                      `json:"-"`
	CurrentAgent       string                      `json:"-"`
	CurrentSessionID   string                      `json:"-"`
	MCPBuild           string                      `json:"-"`
	DiskBuild          string                      `json:"-"`
	MCPStaleTarget     string                      `json:"-"`
	Git                GitStatus                   `json:"git"`
	Cards              []BoardCard                 `json:"cards"`
	BoardSyncedAt      time.Time                   `json:"board_synced_at,omitzero"`
	ForgeSyncedAt      map[ForgeProvider]time.Time `json:"forge_synced_at,omitempty"`
	ForgeSyncTarget    map[ForgeProvider]string    `json:"forge_sync_target,omitempty"`
	BoardSyncError     string                      `json:"board_sync_error,omitempty"`
	// ForgeMilestones is each forge's last open-milestones read, for the queue checks (#416).
	ForgeMilestones map[ForgeProvider]*MilestoneSnapshot `json:"forge_milestones,omitempty"`
	// QueueMaxMilestoneIssues is queue.max_milestone_issues from .agents/ateam.json as the last refresh read it, so
	// the session-start hook applies it without reading the file; zero is the default.
	QueueMaxMilestoneIssues int `json:"queue_max_milestone_issues,omitempty"`
	// StatusWriteError is the last commit status error in this checkout, cleared by a clean publication; it names
	// the context, sha and HTTP or gh exit code only, never a body or token (#302).
	StatusWriteError  string            `json:"status_write_error,omitempty"`
	Shortcuts         []ShortcutItem    `json:"shortcuts,omitempty"`
	Holds             []HoldItem        `json:"holds,omitempty"`
	HoldScanError     string            `json:"hold_scan_error,omitempty"`
	OpenSpecQueue     []OpenSpecChange  `json:"openspec_queue,omitempty"`
	OpenSpecSpecs     []OpenSpecSpec    `json:"openspec_specs,omitempty"`
	UpdatedAt         time.Time         `json:"updated_at"`
	worktreeCacheMemo map[string]*State `json:"-"`
}

func normalizeAgentKey(raw string) string {
	a := strings.ToLower(strings.TrimSpace(raw))
	if a == "antigravity" {
		return "agy"
	}
	return a
}

func resolveAgentFromEnv() string {
	if a := normalizeAgentKey(os.Getenv("ATEAM_AGENT")); a != "" {
		return a
	}
	if strings.TrimSpace(os.Getenv("CLAUDE_SESSION_ID")) != "" || strings.TrimSpace(os.Getenv("CLAUDECODE")) != "" {
		return "claude"
	}
	if strings.TrimSpace(os.Getenv("CODEX_SESSION_ID")) != "" {
		return "codex"
	}
	if strings.TrimSpace(os.Getenv("GEMINI_SESSION_ID")) != "" {
		return "gemini"
	}
	// Antigravity exports ANTIGRAVITY_AGENT=1 to its tool shells, matching ateam hook --agent agy (#540).
	if strings.TrimSpace(os.Getenv("ANTIGRAVITY_AGENT")) != "" {
		return "agy"
	}
	return ""
}

// HandoffSlotKey formats the canonical per-agent, per-branch handoff map key ("<agent>@<branch>").
func HandoffSlotKey(agent, branch string) string {
	a := normalizeAgentKey(agent)
	if a == "" {
		a = inferAgentFromBranch(branch)
	}
	if a == "" {
		a = "agent"
	}
	b := strings.TrimSpace(branch)
	if b == "" {
		b = defaultBranchLabel("")
	}
	return a + "@" + b
}

// writerLeaseTTL is how long a writer lease counts as active after its last_seen.
const writerLeaseTTL = 10 * time.Minute

func isCallerActiveWriterLease(lease *WriterLease, callerSessionID string) bool {
	if lease == nil || strings.TrimSpace(lease.Agent) == "" {
		return false
	}
	if lease.PID > 0 && !IsProcessAlive(lease.PID) {
		return false
	}
	if !lease.LastSeen.IsZero() && time.Since(lease.LastSeen) >= writerLeaseTTL {
		return false
	}
	callerSession := strings.TrimSpace(callerSessionID)
	if callerSession == "" {
		callerSession = ResolveEnvSessionID()
	}
	leaseSession := strings.TrimSpace(lease.SessionID)
	if callerSession != "" {
		if leaseSession == "" || leaseSession != callerSession {
			return false
		}
		return true
	}
	if isCallerTerminal(lease) {
		return true
	}
	if lease.PID > 0 {
		// A PID names the caller only in the host and PID namespace that recorded it (#470), as classifyWriterLease reads it.
		return leaseElsewhere(lease) == "" && (lease.PID == ResolveClientPID() || lease.PID == os.Getpid())
	}
	return leaseSession == ""
}

// ownsWriterLease reports whether a handoff by callerSessionID may release lease (#265). The lease must be the
// caller's live lease and name the caller positively: an equal non-empty session, or, without a caller session,
// the caller's terminal (isCallerTerminal) or the client/own PID recorded here (leaseElsewhere). A lease carrying no identity is never the caller's to release.
func ownsWriterLease(lease *WriterLease, callerSessionID string) bool {
	if !isCallerActiveWriterLease(lease, callerSessionID) {
		return false
	}
	callerSession := strings.TrimSpace(callerSessionID)
	if callerSession == "" {
		callerSession = ResolveEnvSessionID()
	}
	if callerSession != "" {
		// isCallerActiveWriterLease already required the lease session to equal it.
		return true
	}
	if isCallerTerminal(lease) {
		return true
	}
	return lease.PID > 0 && (lease.PID == ResolveClientPID() || lease.PID == os.Getpid())
}

// isCallerTerminal reports whether a lease names the caller's innermost terminal (#558). herdr's panes inherit
// the outer HC_TERMINAL_ID, so sibling panes in one hc terminal share it: inside a herdr pane only the pane
// counts, and outside one the hc terminal counts only for a lease no pane recorded. Anything else falls
// through to the caller's PID check.
func isCallerTerminal(lease *WriterLease) bool {
	if pane := callerHerdrPane(); pane != "" {
		return lease.HerdrPaneID == pane
	}
	if lease.HerdrPaneID != "" {
		return false
	}
	terminal := strings.TrimSpace(os.Getenv("HC_TERMINAL_ID"))
	return terminal != "" && lease.HcTerminalID == terminal
}

// callerHerdrPane is the caller's herdr CLI pane, or "" outside one; HERDR_ENV=1 guards a pane id leaked
// into a process herdr did not start.
func callerHerdrPane() string {
	if os.Getenv("HERDR_ENV") != "1" {
		return ""
	}
	return strings.TrimSpace(os.Getenv("HERDR_PANE_ID"))
}

// ResolveActiveAgentForSession resolves the active agent name from an explicit flag/parameter, ATEAM_AGENT,
// an active writer lease owned by the caller (callerSessionID validates ownership), the branch prefix
// (claude/*, codex/*, gemini/*, agy/*), or "agent".
func ResolveActiveAgentForSession(root, explicit, callerSessionID, branch string, lease *WriterLease) string {
	if a := normalizeAgentKey(explicit); a != "" {
		return a
	}
	if a := resolveAgentFromEnv(); a != "" {
		return a
	}
	if lease == nil && strings.TrimSpace(root) != "" {
		if wl, err := ReadWriterLease(root); err == nil {
			lease = wl
		}
	}
	callerLease := isCallerActiveWriterLease(lease, callerSessionID)
	if callerLease && normalizeAgentKey(lease.Agent) != "agent" {
		return normalizeAgentKey(lease.Agent)
	}
	if strings.TrimSpace(branch) == "" && strings.TrimSpace(root) != "" {
		branch, _ = ReadFastGitHead(root)
	}
	if a := inferAgentFromBranch(branch); a != "" {
		return a
	}
	if callerLease {
		return normalizeAgentKey(lease.Agent)
	}
	return "agent"
}

// EffectiveAgent returns the resolved agent identity for st.
func (st *State) EffectiveAgent() string {
	if st == nil {
		return "agent"
	}
	return ResolveActiveAgentForSession("", st.CurrentAgent, st.CurrentSessionID, st.Git.Branch, st.Writer)
}

func (st *State) migrateLegacyLastHandoff() {
	if st == nil || st.Handoffs != nil || st.LastHandoff == nil {
		return
	}
	if st.LastHandoff.Stale && st.LastHandoff.CheckpointSHA == "" && st.LastHandoff.Branch == "" {
		return
	}
	prev := *st.LastHandoff
	prevBranch := strings.TrimSpace(prev.Branch)
	if prevBranch == "" {
		prevBranch = strings.TrimSpace(st.Git.Branch)
	}
	if prevBranch == "" {
		prevBranch = defaultBranchLabel(st.Git.DefaultBranch)
	}
	prev.Branch = prevBranch
	prevAgent := normalizeAgentKey(prev.Agent)
	if prevAgent == "" {
		prevAgent = inferAgentFromBranch(prevBranch)
	}
	if prevAgent == "" {
		prevAgent = "agent"
	}
	prev.Agent = prevAgent
	prev.Stale = false
	prev.StaleReason = ""
	slotKey := HandoffSlotKey(prevAgent, prevBranch)
	if len(st.HandoffStaleReasonsFor(slotKey, &prev)) > 0 {
		return
	}
	st.Handoffs = map[string]*Handoff{
		slotKey: &prev,
	}
}

// CurrentHandoffKey returns the "<agent>@<branch>" slot key for the current session on st.
func (st *State) CurrentHandoffKey() string {
	if st == nil {
		return HandoffSlotKey("agent", "")
	}
	return HandoffSlotKey(st.EffectiveAgent(), st.Git.Branch)
}

// SyncBranchHead updates Git.Branch, Git.HeadSHA, and any matching Worktree.Head entry for branch,
// reporting whether a cached worktree Head SHA changed.
func (st *State) SyncBranchHead(branch, sha string) bool {
	if st == nil {
		return false
	}
	branch = strings.TrimSpace(branch)
	sha = strings.TrimSpace(sha)
	if branch != "" {
		st.Git.Branch = branch
	}
	if sha != "" {
		st.Git.HeadSHA = sha
	}
	return st.syncWorktreeHead(st.Git.Branch, st.Git.HeadSHA)
}

func (st *State) syncWorktreeHead(branch, sha string) bool {
	branch = strings.TrimSpace(branch)
	sha = strings.TrimSpace(sha)
	if st == nil || branch == "" || sha == "" || sha == "uncommitted" {
		return false
	}
	changed := false
	for i := range st.Git.Worktrees {
		if strings.TrimSpace(st.Git.Worktrees[i].Branch) == branch {
			if st.Git.Worktrees[i].Head != sha {
				st.Git.Worktrees[i].Head = sha
				changed = true
			}
		}
	}
	return changed
}

// SetHandoff records h in st.Handoffs under its "<agent>@<branch>" slot and aliases st.LastHandoff to that slot.
func (st *State) SetHandoff(h Handoff) {
	if st == nil {
		return
	}
	if st.Handoffs == nil && st.LastHandoff != nil {
		st.migrateLegacyLastHandoff()
	}
	key := st.normalizeHandoffSlot(&h)
	st.syncWorktreeHead(h.Branch, h.CheckpointSHA)
	if st.Handoffs == nil {
		st.Handoffs = make(map[string]*Handoff)
	}
	cp := h
	st.Handoffs[key] = &cp
	st.LastHandoff = &cp
}

// normalizeHandoffSlot fills h's branch and agent the way SetHandoff stores them and returns its slot key.
func (st *State) normalizeHandoffSlot(h *Handoff) string {
	branch := strings.TrimSpace(h.Branch)
	if branch == "" {
		branch = strings.TrimSpace(st.Git.Branch)
	}
	if branch == "" {
		branch = defaultBranchLabel(st.Git.DefaultBranch)
	}
	h.Branch = branch
	agent := normalizeAgentKey(h.Agent)
	if agent == "" {
		agent = st.EffectiveAgent()
	}
	h.Agent = agent
	return HandoffSlotKey(agent, branch)
}

// AutoSaveGoal begins the goal of every pre-compact fallback handoff.
const AutoSaveGoal = "UNKNOWN — Auto-saved before context compaction"

// HoldsSlotAgainst reports whether h is a fresh deliberate handoff that a write from
// sessionID must not replace: not stale, not a pre-compact auto-save, and from a
// different or unknown session (#124, #135).
func (h *Handoff) HoldsSlotAgainst(sessionID string) bool {
	if h == nil || h.Stale || strings.HasPrefix(h.Goal, AutoSaveGoal) {
		return false
	}
	return h.SessionID == "" || sessionID == "" || h.SessionID != sessionID
}

// HandoffSlotHeldError is SetHandoffGuarded's refusal: Slot holds Holder, another session's fresh handoff.
type HandoffSlotHeldError struct {
	Slot   string
	Holder Handoff
	// HolderLease is the holder's writer-lease state ("live (pid N)" or "exited"), or "" when unknown (#210).
	HolderLease string
}

func (e *HandoffSlotHeldError) Error() string {
	holder := "an unknown session"
	if e.Holder.SessionID != "" {
		holder = "session " + e.Holder.SessionID
	}
	lease := ""
	if e.HolderLease != "" {
		lease = "; holder's writer lease: " + e.HolderLease
	}
	return fmt.Sprintf("handoff slot %s is held by %s (goal: %q, %s%s); force replaces it, or hand off from a dedicated worktree",
		e.Slot, holder, e.Holder.Goal, formatHandoffRelativeAge(e.Holder.UpdatedAt), lease)
}

// holderLeaseState reports the writer lease's state for a handoff from sessionID, or "" when
// the lease belongs to another or unknown session.
func (st *State) holderLeaseState(sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	if st.Writer == nil || sessionID == "" || strings.TrimSpace(st.Writer.SessionID) != sessionID || st.Writer.PID <= 0 {
		return ""
	}
	if !IsProcessAlive(st.Writer.PID) {
		return "exited"
	}
	return fmt.Sprintf("live (pid %d)", st.Writer.PID)
}

// HandoffNoSessionWarning is the warning for a deliberate handoff written with no session id (#210).
func HandoffNoSessionWarning(h Handoff) string {
	return fmt.Sprintf("handoff written without a session id; it will hold slot %s against every session", HandoffSlotKey(h.Agent, h.Branch))
}

// SetHandoffGuarded records a deliberate handoff like SetHandoff, but unless force it
// refuses a slot that HoldsSlotAgainst h's session and returns *HandoffSlotHeldError (#135).
func (st *State) SetHandoffGuarded(h Handoff, force bool) error {
	if st == nil {
		return nil
	}
	if !force {
		if st.Handoffs == nil && st.LastHandoff != nil {
			st.migrateLegacyLastHandoff()
		}
		// Judge staleness as the writer sees it: the remote-tip rule exempts only the holder's own session (#210).
		prevSession := st.CurrentSessionID
		if s := strings.TrimSpace(h.SessionID); s != "" {
			st.CurrentSessionID = s
		}
		st.RefreshHandoffStaleness()
		st.CurrentSessionID = prevSession
		probe := h
		key := st.normalizeHandoffSlot(&probe)
		if cur := st.Handoffs[key]; cur.HoldsSlotAgainst(h.SessionID) {
			return &HandoffSlotHeldError{Slot: key, Holder: *cur, HolderLease: st.holderLeaseState(cur.SessionID)}
		}
	}
	st.SetHandoff(h)
	return nil
}

func (st *State) effectiveSessionID() string {
	if st == nil {
		return ResolveEnvSessionID()
	}
	if s := strings.TrimSpace(st.CurrentSessionID); s != "" {
		return s
	}
	if s := ResolveEnvSessionID(); s != "" {
		return s
	}
	if isCallerActiveWriterLease(st.Writer, "") && strings.TrimSpace(st.Writer.SessionID) != "" {
		return strings.TrimSpace(st.Writer.SessionID)
	}
	return ""
}

func splitHandoffSlotKey(key string) (agent, branch string) {
	if a, b, ok := strings.Cut(strings.TrimSpace(key), "@"); ok {
		return normalizeAgentKey(a), strings.TrimSpace(b)
	}
	return "", strings.TrimSpace(key)
}

func (st *State) headSHAForBranch(branch string) string {
	if st == nil {
		return ""
	}
	branch = strings.TrimSpace(branch)
	if branch == "" || branch == strings.TrimSpace(st.Git.Branch) {
		return strings.TrimSpace(st.Git.HeadSHA)
	}
	for _, wt := range st.Git.Worktrees {
		if strings.TrimSpace(wt.Branch) == branch && strings.TrimSpace(wt.Head) != "" {
			return strings.TrimSpace(wt.Head)
		}
	}
	return ""
}

// HandoffStaleReasonsFor returns human-readable reasons why handoff h in slotKey ("<agent>@<branch>", or "" for current branch) is stale, or nil if fresh.
func (st *State) HandoffStaleReasonsFor(slotKey string, h *Handoff) []string {
	if st == nil || h == nil {
		return nil
	}
	_, slotBranch := splitHandoffSlotKey(slotKey)
	expectedBranch := slotBranch
	if expectedBranch == "" {
		expectedBranch = strings.TrimSpace(st.Git.Branch)
	}
	return st.handoffStaleReasonsAt(h, expectedBranch, st.headSHAForBranch(expectedBranch))
}

// handoffStaleReasonsAt applies the staleness rules to h for a checkout of expectedBranch at headSHA.
func (st *State) handoffStaleReasonsAt(h *Handoff, expectedBranch, headSHA string) []string {
	var reasons []string
	headDrifted := h.CheckpointSHA != "" && headSHA != "" && !SameCommitSHA(h.CheckpointSHA, headSHA)
	if headDrifted {
		reasons = append(reasons, fmt.Sprintf("HEAD drifted from %s -> %s", h.CheckpointSHA, headSHA))
	}
	branchChanged := h.Branch != "" && expectedBranch != "" && h.Branch != expectedBranch
	if branchChanged {
		reasons = append(reasons, fmt.Sprintf("branch changed from %s -> %s", h.Branch, expectedBranch))
	}
	curSession := st.effectiveSessionID()
	// #210: agents rarely pull the shared default-branch checkout, so another session judges its
	// handoff against the remote tip too; unpushed local commits keep a checkpoint at the local HEAD
	// fresh. The holder's own session is exempt: it cannot carry its checkpoint forward to a tip it
	// has not pulled, and pre-compact recovery would otherwise discard its five fields.
	remote, remoteHead := st.Git.DefaultRemoteRef, st.Git.DefaultRemoteHead
	ownSession := curSession != "" && strings.TrimSpace(h.SessionID) == curSession
	if remoteBranch, ok := strings.CutPrefix(remote, "origin/"); ok && remoteBranch == expectedBranch && remoteHead != "" && h.CheckpointSHA != "" && !ownSession &&
		!SameCommitSHA(h.CheckpointSHA, remoteHead) &&
		!(st.Git.DefaultAheadOfRemote > 0 && headSHA != "" && SameCommitSHA(h.CheckpointSHA, headSHA)) {
		reasons = append(reasons, fmt.Sprintf("%s moved from %s -> %s", remote, h.CheckpointSHA, remoteHead))
	}
	sameSessionAtHead := !headDrifted && !branchChanged && h.CheckpointSHA != "" && headSHA != "" && h.Branch != "" && expectedBranch != "" && curSession != "" && strings.TrimSpace(h.SessionID) == curSession
	if !sameSessionAtHead {
		subjectPRs := make(map[int]bool)
		if m := handoffGoalSubjectPRRe.FindStringSubmatch(h.Goal); len(m) >= 2 {
			if prNum, err := strconv.Atoi(m[1]); err == nil && prNum > 0 {
				subjectPRs[prNum] = true
			}
		}
		if h.Branch != "" && !st.isDefaultBranch(h.Branch) {
			hasOpenBranchPR := false
			for _, c := range st.Cards {
				if st.isActiveForgePRCard(c) && c.Branch == h.Branch && c.Column != "done" {
					hasOpenBranchPR = true
					break
				}
			}
			if !hasOpenBranchPR {
				for _, c := range st.Cards {
					if st.isActiveForgePRCard(c) && c.Branch == h.Branch && c.Column == "done" {
						if prNum := cardPRNumber(c); prNum > 0 {
							subjectPRs[prNum] = true
						}
					}
				}
			}
		}
		for _, c := range st.Cards {
			prNum := cardPRNumber(c)
			if st.isActiveForgePRCard(c) && prNum > 0 && subjectPRs[prNum] && c.Column == "done" {
				reasons = append(reasons, fmt.Sprintf("PR #%d is closed/merged", prNum))
				delete(subjectPRs, prNum)
			}
		}
	}
	if len(reasons) == 0 && h.Stale {
		if strings.TrimSpace(h.StaleReason) != "" {
			reasons = append(reasons, strings.TrimSpace(h.StaleReason))
		} else {
			reasons = append(reasons, "marked stale")
		}
	}
	return reasons
}

// HandoffStaleReasons returns human-readable reasons why st.LastHandoff is stale, or nil if fresh.
func (st *State) HandoffStaleReasons() []string {
	if st == nil || st.LastHandoff == nil {
		return nil
	}
	return st.HandoffStaleReasonsFor("", st.LastHandoff)
}

// HasNonHeadDriftHandoffStalenessFor reports whether h in slotKey is stale for any reason other than HEAD SHA drift.
func (st *State) HasNonHeadDriftHandoffStalenessFor(slotKey string, h *Handoff) bool {
	if st == nil || h == nil {
		return false
	}
	if h.Stale && h.CheckpointSHA == "" && h.Branch == "" {
		if strings.TrimSpace(h.StaleReason) == "" {
			return true
		}
		for _, part := range strings.Split(h.StaleReason, ";") {
			r := strings.TrimSpace(part)
			if r != "" && !strings.HasPrefix(r, "HEAD drifted from ") {
				return true
			}
		}
	}
	savedStale, savedReason := h.Stale, h.StaleReason
	if h.CheckpointSHA != "" || h.Branch != "" {
		h.Stale = false
		h.StaleReason = ""
	}
	reasons := st.HandoffStaleReasonsFor(slotKey, h)
	h.Stale, h.StaleReason = savedStale, savedReason
	for _, r := range reasons {
		if !strings.HasPrefix(strings.TrimSpace(r), "HEAD drifted from ") {
			return true
		}
	}
	return false
}

func (st *State) hasExplicitOrInferredAgent() bool {
	if st == nil {
		return false
	}
	if a := normalizeAgentKey(st.CurrentAgent); a != "" && a != "agent" {
		return true
	}
	if resolveAgentFromEnv() != "" {
		return true
	}
	if isCallerActiveWriterLease(st.Writer, st.CurrentSessionID) && normalizeAgentKey(st.Writer.Agent) != "agent" {
		return true
	}
	if inferAgentFromBranch(st.Git.Branch) != "" {
		return true
	}
	return false
}

func (st *State) syncLastHandoffFromSlots() {
	if st == nil || st.Handoffs == nil {
		return
	}
	curKey := st.CurrentHandoffKey()
	if cur, ok := st.Handoffs[curKey]; ok && cur != nil {
		cp := *cur
		st.LastHandoff = &cp
		return
	}
	if !st.hasExplicitOrInferredAgent() && st.LastHandoff != nil {
		lastBranch := strings.TrimSpace(st.LastHandoff.Branch)
		curBranch := strings.TrimSpace(st.Git.Branch)
		if curBranch == "" || lastBranch == "" || lastBranch == curBranch {
			lastKey := HandoffSlotKey(st.LastHandoff.Agent, lastBranch)
			if cur, ok := st.Handoffs[lastKey]; ok && cur != nil {
				cp := *cur
				st.LastHandoff = &cp
				return
			}
		}
	}
	st.LastHandoff = nil
}

func (st *State) refreshHandoffStaleness(prune bool, dropAllStale bool) {
	if st == nil {
		return
	}
	if st.Handoffs == nil && st.LastHandoff != nil {
		lastBr := strings.TrimSpace(st.LastHandoff.Branch)
		curBr := strings.TrimSpace(st.Git.Branch)
		if normalizeAgentKey(st.LastHandoff.Agent) != "" || inferAgentFromBranch(lastBr) != "" || (lastBr != "" && curBr != "" && lastBr != curBr) {
			st.migrateLegacyLastHandoff()
		}
	}
	if st.Handoffs != nil {
		curSession := st.effectiveSessionID()
		for key, h := range st.Handoffs {
			if h == nil {
				delete(st.Handoffs, key)
				continue
			}
			wasExplicitlyStale := h.Stale && h.CheckpointSHA == "" && h.Branch == ""
			prevReason := h.StaleReason
			h.Stale = false
			h.StaleReason = ""
			reasons := st.HandoffStaleReasonsFor(key, h)
			if len(reasons) > 0 {
				h.Stale = true
				h.StaleReason = strings.Join(reasons, "; ")
				keepForSameSessionPreCompact := !dropAllStale &&
					!st.HasNonHeadDriftHandoffStalenessFor(key, h) &&
					strings.TrimSpace(h.SessionID) != "" &&
					(curSession == "" || strings.TrimSpace(h.SessionID) == curSession)
				if prune && !keepForSameSessionPreCompact {
					delete(st.Handoffs, key)
				}
			} else if wasExplicitlyStale {
				h.Stale = true
				h.StaleReason = prevReason
				if prune {
					delete(st.Handoffs, key)
				}
			}
		}
		st.syncLastHandoffFromSlots()
		return
	}
	if st.LastHandoff == nil {
		return
	}
	h := st.LastHandoff
	wasExplicitlyStale := h.Stale && h.CheckpointSHA == "" && h.Branch == ""
	prevReason := h.StaleReason
	h.Stale = false
	h.StaleReason = ""
	reasons := st.HandoffStaleReasons()
	if len(reasons) > 0 {
		h.Stale = true
		h.StaleReason = strings.Join(reasons, "; ")
	} else if wasExplicitlyStale {
		h.Stale = true
		h.StaleReason = prevReason
	}
}

// RefreshHandoffStaleness updates Stale and StaleReason on st.LastHandoff and drops stale entries from st.Handoffs
// while retaining same-session HEAD-only-drifted entries for #50 pre-compact recovery.
func (st *State) RefreshHandoffStaleness() {
	st.refreshHandoffStaleness(true, false)
}

// PruneStaleHandoffs drops all stale entries from st.Handoffs on pickup and syncs st.LastHandoff.
func (st *State) PruneStaleHandoffs() {
	st.refreshHandoffStaleness(true, true)
}

func (st *State) reconcileLiveBranchHeads(root string) bool {
	if st == nil || strings.TrimSpace(root) == "" {
		return false
	}
	updated := false
	if br, sha := ReadFastGitHead(root); br != "" && sha != "" {
		st.SyncBranchHead(br, sha)
		updated = true
	}
	for i := range st.Git.Worktrees {
		wtPath := strings.TrimSpace(st.Git.Worktrees[i].Path)
		if wtPath == "" {
			continue
		}
		if wtBr, wtSHA := ReadFastGitHead(wtPath); wtBr != "" && wtSHA != "" {
			// ReadFastGitHead names a detached checkout "HEAD"; worktree entries store it as "", as git worktree list does.
			if wtBr == "HEAD" {
				wtBr = ""
			}
			st.Git.Worktrees[i].Branch = wtBr
			st.Git.Worktrees[i].Head = wtSHA
		}
	}
	return updated
}

// ReconcilePickup resolves session and agent identity on st, prunes stale entries from st.Handoffs,
// updates the LastHandoff alias, and persists handoff changes to .ateam/state.json.
func ReconcilePickup(root string, st *State, explicitAgent, explicitSessionID string) {
	if st == nil {
		return
	}
	st.CurrentSessionID = ResolveActiveSessionID(root, explicitSessionID)
	st.CurrentAgent = ResolveActiveAgentForSession(root, explicitAgent, st.CurrentSessionID, st.Git.Branch, st.Writer)
	if st.Handoffs == nil && st.LastHandoff != nil && (normalizeAgentKey(st.LastHandoff.Agent) != "" || inferAgentFromBranch(st.LastHandoff.Branch) != "" || (strings.TrimSpace(st.LastHandoff.Branch) != "" && strings.TrimSpace(st.LastHandoff.Branch) != strings.TrimSpace(st.Git.Branch)) || st.hasExplicitOrInferredAgent()) {
		st.migrateLegacyLastHandoff()
	}
	st.PruneStaleHandoffs()
	if strings.TrimSpace(root) == "" {
		return
	}
	if _, err := os.Stat(CacheFilePath(root)); err != nil {
		return
	}
	if updated, err := Update(root, func(cur *State) error {
		if !cur.reconcileLiveBranchHeads(root) && st.Git.HeadSHA != "" && !cur.UpdatedAt.After(st.UpdatedAt) {
			cur.SyncBranchHead(st.Git.Branch, st.Git.HeadSHA)
		}
		cur.CurrentSessionID = st.CurrentSessionID
		cur.CurrentAgent = ResolveActiveAgentForSession(root, explicitAgent, cur.CurrentSessionID, cur.Git.Branch, cur.Writer)
		if cur.Handoffs == nil && cur.LastHandoff != nil && (normalizeAgentKey(cur.LastHandoff.Agent) != "" || inferAgentFromBranch(cur.LastHandoff.Branch) != "" || (strings.TrimSpace(cur.LastHandoff.Branch) != "" && strings.TrimSpace(cur.LastHandoff.Branch) != strings.TrimSpace(cur.Git.Branch)) || cur.hasExplicitOrInferredAgent()) {
			cur.migrateLegacyLastHandoff()
		}
		cur.PruneStaleHandoffs()
		return nil
	}); err == nil && updated != nil {
		st.Git = updated.Git
		st.Handoffs = updated.Handoffs
		st.LastHandoff = updated.LastHandoff
		st.CurrentAgent = updated.CurrentAgent
	}
}

// ResolveClientPID returns a long-lived client process PID that outlives ephemeral hook subprocesses.
func ResolveClientPID() int {
	if raw := strings.TrimSpace(os.Getenv("ATEAM_CLIENT_PID")); raw != "" {
		if pid, err := strconv.Atoi(raw); err == nil && pid > 0 {
			return pid
		}
	}
	if ppid := os.Getppid(); ppid > 1 {
		return ppid
	}
	return os.Getpid()
}

// ResolveEnvSessionID returns the first non-empty session identifier configured in process environment variables.
// Claude Code exports CLAUDE_CODE_SESSION_ID to its tools' shells, the same id it gives hooks on stdin (#293);
// Antigravity exports ANTIGRAVITY_CONVERSATION_ID (#540).
func ResolveEnvSessionID() string {
	for _, k := range []string{"ATEAM_SESSION_ID", "CLAUDE_SESSION_ID", "CLAUDE_CODE_SESSION_ID", "CODEX_SESSION_ID", "GEMINI_SESSION_ID", "ANTIGRAVITY_CONVERSATION_ID"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

// ResolveActiveSessionID resolves a caller's session identity from an explicit value, environment variables,
// or an active writer lease owned by the same client PID.
func ResolveActiveSessionID(root, explicit string) string {
	if s := strings.TrimSpace(explicit); s != "" {
		return s
	}
	if s := ResolveEnvSessionID(); s != "" {
		return s
	}
	if root != "" {
		if wl, err := ReadWriterLease(root); err == nil && isCallerActiveWriterLease(wl, "") && wl.SessionID != "" {
			return strings.TrimSpace(wl.SessionID)
		}
	}
	return ""
}

// IsProcessAlive reports whether pid refers to a currently running OS process.
func IsProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// CacheFilePath returns the path to .ateam/state.json under root.
func CacheFilePath(root string) string {
	return filepath.Join(root, ".ateam", "state.json")
}

// WriterLeasePath returns the path to .ateam/writer.json under root.
func WriterLeasePath(root string) string {
	return filepath.Join(root, ".ateam", "writer.json")
}

// ReadWriterLease reads .ateam/writer.json if present.
func ReadWriterLease(root string) (*WriterLease, error) {
	data, err := os.ReadFile(WriterLeasePath(root))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var wl WriterLease
	if err := json.Unmarshal(data, &wl); err != nil {
		return nil, err
	}
	return &wl, nil
}

// AfterLeaseDecision is a test seam, nil in production: SaveHandoffReleasingLease calls it while holding the
// state lock, after deciding lease ownership and before removing the lease.
var AfterLeaseDecision func()

// LeaseReleaseError reports a handoff that was saved while its writer lease could not be removed (#265).
type LeaseReleaseError struct {
	Err error
}

func (e *LeaseReleaseError) Error() string {
	return "handoff saved; writer lease not released: " + e.Err.Error()
}

func (e *LeaseReleaseError) Unwrap() error { return e.Err }

// SaveHandoffReleasingLease saves h through SetHandoffGuarded, applies mutate, and removes .ateam/writer.json only
// when the caller owns it (#265), all under the state lock that WriteWriterLease also takes. It returns the lease
// left in place (nil when there was none or it was released). A refused handoff saves and releases nothing; a
// failed removal after the save returns *LeaseReleaseError.
func SaveHandoffReleasingLease(root string, h Handoff, force bool, callerSessionID string, mutate func(*State)) (*WriterLease, error) {
	var kept *WriterLease
	var metricsOn bool
	var metricsMode DisciplineMode
	var leaseErr *LeaseReleaseError
	err := WithLock(root, func() error {
		st, err := Load(root)
		if err != nil {
			return err
		}
		if err := st.SetHandoffGuarded(h, force); err != nil {
			return err
		}
		if mutate != nil {
			mutate(st)
		}
		owned := ownsWriterLease(st.Writer, callerSessionID)
		if owned {
			st.Writer = nil
		}
		kept = st.Writer
		if AfterLeaseDecision != nil {
			AfterLeaseDecision()
		}
		if err := Save(root, st); err != nil {
			return err
		}
		metricsOn, metricsMode = !st.MetricsOff, st.Mode
		if owned {
			if err := os.Remove(WriterLeasePath(root)); err != nil && !os.IsNotExist(err) {
				return &LeaseReleaseError{Err: err}
			}
		}
		return nil
	})
	if metricsOn && (err == nil || errors.As(err, &leaseErr)) {
		// One saved handoff appends one cost-accounting event, outside the lock; a failed lease removal saved the
		// handoff too, and the event append never fails the caller's handoff.
		_ = AppendEvent(root, MetricsEvent{Event: MetricsHandoff, Session: h.SessionID, Agent: h.Agent,
			Branch: h.Branch, SHA: h.CheckpointSHA, Mode: string(metricsMode)})
	}
	return kept, err
}

// WriteWriterLease atomically writes the active writer lease to .ateam/writer.json.
func WriteWriterLease(root, agent, sessionID string) (*WriterLease, error) {
	dir := filepath.Join(root, ".ateam")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	agent = strings.TrimSpace(agent)
	if agent == "" {
		agent = strings.TrimSpace(os.Getenv("ATEAM_AGENT"))
	}
	if agent == "" {
		br, _ := ReadFastGitHead(root)
		agent = inferAgentFromBranch(br)
	}
	if agent == "" {
		agent = "agent"
	}
	wl := &WriterLease{
		Agent:     agent,
		SessionID: strings.TrimSpace(sessionID),
		PID:       ResolveClientPID(),
		LastSeen:  time.Now().UTC(),
	}
	wl.Host, wl.PIDNamespace = processPlace()
	wl.HcTerminalID = strings.TrimSpace(os.Getenv("HC_TERMINAL_ID"))
	wl.HerdrPaneID = callerHerdrPane()
	// The handoff decides ownership and removes the lease under this lock, so a lease written here cannot be
	// deleted by a handoff that judged the previous one (#265).
	var out *WriterLease
	err := WithLock(root, func() error {
		var err error
		out, err = writeWriterLeaseStruct(dir, root, wl)
		return err
	})
	return out, err
}

func mcpCheckedSessionsPath(root string) string {
	return filepath.Join(root, ".ateam", "mcp-checked-sessions.json")
}

// HasMCPCheckedSession reports whether sessionID has already completed its once-per-session MCP staleness check.
func HasMCPCheckedSession(root, sessionID string) bool {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return false
	}
	data, err := os.ReadFile(mcpCheckedSessionsPath(root))
	if err != nil {
		return false
	}
	var sessions []string
	if err := json.Unmarshal(data, &sessions); err != nil {
		return false
	}
	for _, s := range sessions {
		if strings.TrimSpace(s) == sessionID {
			return true
		}
	}
	return false
}

// RecordMCPCheckedSession records that sessionID has completed its once-per-session MCP staleness check, independent of writer lease ownership.
func RecordMCPCheckedSession(root, sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil
	}
	return WithLock(root, func() error {
		dir := filepath.Join(root, ".ateam")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		var existing []string
		if data, err := os.ReadFile(mcpCheckedSessionsPath(root)); err == nil {
			_ = json.Unmarshal(data, &existing)
		}
		var updated []string
		for _, s := range existing {
			s = strings.TrimSpace(s)
			if s != "" && s != sessionID {
				updated = append(updated, s)
			}
		}
		updated = append(updated, sessionID)
		if len(updated) > 128 {
			updated = updated[len(updated)-128:]
		}
		raw, err := json.Marshal(updated)
		if err != nil {
			return err
		}
		tmp, err := os.CreateTemp(dir, "mcp-checked-sessions.json.*.tmp")
		if err != nil {
			return err
		}
		tmpPath := tmp.Name()
		if _, err := tmp.Write(append(raw, '\n')); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
			return err
		}
		if err := tmp.Close(); err != nil {
			_ = os.Remove(tmpPath)
			return err
		}
		if err := os.Rename(tmpPath, mcpCheckedSessionsPath(root)); err != nil {
			_ = os.Remove(tmpPath)
			return err
		}
		return nil
	})
}

func writeWriterLeaseStruct(dir, root string, wl *WriterLease) (*WriterLease, error) {
	data, err := json.MarshalIndent(wl, "", "  ")
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(dir, "writer.json.*.tmp")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, err
	}
	if err := os.Rename(tmpPath, WriterLeasePath(root)); err != nil {
		_ = os.Remove(tmpPath)
		return nil, err
	}
	return wl, nil
}

// Load reads .ateam/state.json or returns an initialized default State.
func Load(root string) (*State, error) {
	p := CacheFilePath(root)
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return missingCacheState(root), nil
		}
		return nil, fmt.Errorf("read state cache: %w", err)
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		// A corrupt cache used to fail every hook and command until deleted by hand (#621). Its bytes are kept
		// first; only then does the load recover, and a failed copy fails the load with the file unchanged.
		copyPath, copyErr := preserveCorruptCache(root, data)
		if copyErr != nil {
			return nil, fmt.Errorf("parse state cache: %w; preserving it failed: %w", err, copyErr)
		}
		fmt.Fprintf(os.Stderr, "ateam: %s did not parse (%v); its bytes are kept at %s and ateam continues from an empty state\n", p, err, copyPath)
		return missingCacheState(root), nil
	}
	if mode, ok := NormalizeMode(string(st.Mode)); ok {
		st.Mode = mode
	} else {
		st.Mode = ModeOn
	}
	if st.Cards == nil {
		st.Cards = []BoardCard{}
	} else {
		filtered := make([]BoardCard, 0, len(st.Cards))
		for _, c := range st.Cards {
			if !isLegacyDemoCard(c) {
				filtered = append(filtered, c)
			}
		}
		st.Cards = filtered
	}
	st.loadWriterLease(root)
	st.loadTaskLease(root)
	if st.Handoffs == nil && st.LastHandoff != nil {
		lastBr := strings.TrimSpace(st.LastHandoff.Branch)
		curBr := strings.TrimSpace(st.Git.Branch)
		if normalizeAgentKey(st.LastHandoff.Agent) != "" || inferAgentFromBranch(lastBr) != "" || (lastBr != "" && curBr != "" && lastBr != curBr) {
			st.migrateLegacyLastHandoff()
		}
	}
	return &st, nil
}

// missingCacheState is the state of a repository with no cache: defaults plus the writer and task leases, which
// live in their own files.
func missingCacheState(root string) *State {
	st := defaultState()
	st.loadWriterLease(root)
	st.loadTaskLease(root)
	return st
}

// preserveCorruptCache keeps data at .ateam/state.json.corrupt-<first 12 hex of its SHA-256>. An existing file there
// is reused only when it holds exactly data; otherwise a fresh copy is written to a temp file, synced and renamed
// onto it, so a partial copy is replaced and concurrent recoveries of the same bytes agree.
func preserveCorruptCache(root string, data []byte) (string, error) {
	sum := sha256.Sum256(data)
	dest := CacheFilePath(root) + ".corrupt-" + hex.EncodeToString(sum[:])[:12]
	if existing, err := os.ReadFile(dest); err == nil && bytes.Equal(existing, data) {
		return dest, nil
	}
	tmp, err := corruptCopyTemp(filepath.Dir(dest))
	if err != nil {
		return "", err
	}
	// Any failure before the rename leaves no copy and fails the load, so the original is never replaced
	// without a complete, synced copy beside it (#621 review P1).
	if err := writeSyncClose(tmp, data); err != nil {
		_ = os.Remove(tmp.Name())
		return "", err
	}
	if err := os.Rename(tmp.Name(), dest); err != nil {
		_ = os.Remove(tmp.Name())
		return "", err
	}
	return dest, nil
}

// corruptCopyFile is the part of *os.File preserveCorruptCache uses.
type corruptCopyFile interface {
	Write([]byte) (int, error)
	Sync() error
	Close() error
	Name() string
}

// corruptCopyTemp creates the temp file a corrupt cache is copied into; tests replace it to fail a write or sync.
var corruptCopyTemp = func(dir string) (corruptCopyFile, error) {
	return os.CreateTemp(dir, "state.json.corrupt.*.tmp")
}

// writeSyncClose writes all of data, syncs and closes f, returning the first failure; a short write with no
// error is io.ErrShortWrite. f is closed in every case.
func writeSyncClose(f corruptCopyFile, data []byte) error {
	n, err := f.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// loadWriterLease fills Writer from the lease file. A bad file is a pickup warning, never a load failure, and reads as
// no lease, so session-start still replaces it (#623 D5, design.md): the warning is a diagnostic, not a guard.
func (st *State) loadWriterLease(root string) {
	st.Writer, st.WriterLeaseError = nil, ""
	wl, err := ReadWriterLease(root)
	if err != nil {
		st.WriterLeaseError = err.Error()
		return
	}
	st.Writer = wl
}

// Save writes st atomically to .ateam/state.json using a unique temporary file.
func Save(root string, st *State) error {
	dir := filepath.Join(root, ".ateam")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create .ateam dir: %w", err)
	}
	st.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	tmpFile, err := os.CreateTemp(dir, "state.json.*.tmp")
	if err != nil {
		return fmt.Errorf("create temp state: %w", err)
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(append(data, '\n')); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write temp state: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp state: %w", err)
	}
	if err := os.Rename(tmpPath, CacheFilePath(root)); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("commit state cache: %w", err)
	}
	return nil
}

// beforeFlock is a test seam, nil in production: WithLock calls it just before blocking on the lock.
var beforeFlock func()

// WithLock executes fn while holding an exclusive advisory file lock on .ateam/state.lock.
func WithLock(root string, fn func() error) error {
	dir := filepath.Join(root, ".ateam")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create .ateam dir: %w", err)
	}
	lockPath := filepath.Join(dir, "state.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open state lock: %w", err)
	}
	defer func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}()
	if beforeFlock != nil {
		beforeFlock()
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("acquire state lock: %w", err)
	}
	return fn()
}

// Update atomically loads, mutates, and saves .ateam/state.json under an exclusive file lock.
func Update(root string, fn func(st *State) error) (*State, error) {
	var out *State
	err := WithLock(root, func() error {
		st, err := Load(root)
		if err != nil {
			return err
		}
		if err := fn(st); err != nil {
			return err
		}
		if err := Save(root, st); err != nil {
			return err
		}
		out = st
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func defaultState() *State {
	return &State{
		Mode:      ModeOn,
		Cards:     []BoardCard{},
		UpdatedAt: time.Now().UTC(),
	}
}

// UpsertCard inserts or updates a card on the PM board.
func (st *State) UpsertCard(card BoardCard) (BoardCard, error) {
	card.Title = strings.TrimSpace(card.Title)
	if card.Title == "" {
		return BoardCard{}, fmt.Errorf("card title is required")
	}
	if strings.TrimSpace(card.ID) == "" {
		next := len(st.Cards) + 1
		for {
			candidate := fmt.Sprintf("ATEAM-%d", next)
			conflict := false
			for _, c := range st.Cards {
				if c.ID == candidate {
					conflict = true
					break
				}
			}
			if !conflict {
				card.ID = candidate
				break
			}
			next++
		}
	}
	if strings.TrimSpace(card.Column) == "" {
		card.Column = "backlog"
	}
	if strings.TrimSpace(card.Type) == "" {
		card.Type = "issue"
	}
	if strings.TrimSpace(card.Forge) == "" {
		card.Forge = "local"
	}
	if err := checkCardURL(card.URL); err != nil {
		return BoardCard{}, err
	}
	card.UpdatedAt = time.Now().UTC()
	for i := range st.Cards {
		if st.Cards[i].ID == card.ID {
			st.Cards[i] = card
			return card, nil
		}
	}
	st.Cards = append(st.Cards, card)
	return card, nil
}

type legacyDemoSpec struct {
	id        string
	number    int
	title     string
	cardType  string
	agent     string
	branch    string
	milestone string
	forge     string
}

var legacyDemoCards = []legacyDemoSpec{
	{
		id:        "ATEAM-1",
		number:    1,
		title:     "Universal CLI lifecycle hooks (Claude, Codex, Gemini) <5ms",
		cardType:  "epic",
		agent:     "gemini",
		branch:    "gemini/universal-hooks",
		milestone: "v0.1 Foundation",
		forge:     "github",
	},
	{
		id:        "ATEAM-2",
		number:    2,
		title:     "2-Tool multiplexed MCP server (ateam_state, ateam_task) <300 tokens",
		cardType:  "issue",
		agent:     "gemini",
		branch:    "gemini/mcp-server",
		milestone: "v0.1 Foundation",
		forge:     "github",
	},
	{
		id:        "ATEAM-3",
		number:    3,
		title:     "OpenSpec spec:queue / spec:check & Dual-Forge (GitHub + Gitea) sync",
		cardType:  "issue",
		agent:     "gemini",
		branch:    "gemini/openspec-gitea",
		milestone: "v0.1 Foundation",
		forge:     "github",
	},
	{
		id:        "ATEAM-4",
		number:    4,
		title:     "Agentic benchmark suite (Coding Discipline + Handoff Continuity tiers)",
		cardType:  "issue",
		agent:     "claude",
		branch:    "claude/bench-suite",
		milestone: "v0.1 Foundation",
		forge:     "github",
	},
	{
		id:        "ATEAM-5",
		number:    5,
		title:     "Cross-repo automatic PR merge-check & dual-forge webhook enforcement",
		cardType:  "issue",
		agent:     "gemini",
		branch:    "gemini/dual-forge-webhooks",
		milestone: "v0.2 Rollout",
		forge:     "gitea",
	},
}

func isLegacyDemoCard(c BoardCard) bool {
	if c.HoldReason != "" || c.Decision != "" || c.URL != "" || c.Spec != "" {
		return false
	}
	for _, d := range legacyDemoCards {
		if c.ID == d.id &&
			c.Number == d.number &&
			c.Title == d.title &&
			c.Type == d.cardType &&
			c.Agent == d.agent &&
			c.Branch == d.branch &&
			c.Milestone == d.milestone &&
			c.Forge == d.forge {
			return true
		}
	}
	return false
}

func forgeTargetKey(cfg ForgeConfig) string {
	p := ForgeProvider(strings.ToLower(strings.TrimSpace(string(cfg.Provider))))
	if p != ForgeGitHub && p != ForgeGitea {
		return ""
	}
	base := strings.TrimRight(strings.ToLower(strings.TrimSpace(cfg.BaseURL)), "/")
	owner := strings.ToLower(strings.TrimSpace(cfg.Owner))
	repo := strings.ToLower(strings.TrimSpace(cfg.Repo))
	if base == "" && owner == "" && repo == "" {
		return ""
	}
	return fmt.Sprintf("%s|%s|%s|%s", p, base, owner, repo)
}

func (st *State) preserveActiveForgeSync() {
	if st == nil || st.BoardSyncedAt.IsZero() {
		return
	}
	p := st.Forge.Provider
	if p != ForgeGitHub && p != ForgeGitea {
		return
	}
	if st.ForgeSyncedAt == nil {
		st.ForgeSyncedAt = make(map[ForgeProvider]time.Time)
	}
	if _, ok := st.ForgeSyncedAt[p]; !ok {
		st.ForgeSyncedAt[p] = st.BoardSyncedAt.UTC()
	}
	if key := forgeTargetKey(st.Forge); key != "" {
		if st.ForgeSyncTarget == nil {
			st.ForgeSyncTarget = make(map[ForgeProvider]string)
		}
		if st.ForgeSyncTarget[p] == "" {
			st.ForgeSyncTarget[p] = key
		}
	}
}

// SyncedAtFor returns the last successful remote sync timestamp for cfg's provider and target.
func (st *State) SyncedAtFor(cfg ForgeConfig) time.Time {
	if st == nil {
		return time.Time{}
	}
	p := cfg.Provider
	if p != ForgeGitHub && p != ForgeGitea {
		return st.BoardSyncedAt
	}
	if len(st.ForgeSyncTarget) > 0 {
		if recorded := st.ForgeSyncTarget[p]; recorded != "" {
			if cur := forgeTargetKey(cfg); cur != "" && cur != recorded {
				return time.Time{}
			}
		}
	}
	if len(st.ForgeSyncedAt) > 0 {
		if ts, ok := st.ForgeSyncedAt[p]; ok {
			return ts
		}
		return time.Time{}
	}
	if st.Forge.Provider == p {
		return st.BoardSyncedAt
	}
	return time.Time{}
}

// resolvedMarkerPrefix starts the synthetic decision reconciliation writes when a card leaves needs-decision.
const resolvedMarkerPrefix = "resolved -> "

// mergedDecision returns the decision summary a returned card keeps (#479). A decision the sync read wins. The resolved
// marker is written when a card leaves needs-decision and kept until it returns there, so re-asking the owner clears
// Q3. Any other cached decision is kept only when the sync could not have seen its source: an open issue whose
// comments it did not fully read, or a closed issue, which is listed without comments. A PR's decision comes from its
// body, which every sync reads, so a PR never keeps one.
func mergedDecision(existing, updated BoardCard) string {
	if updated.Decision != "" {
		return updated.Decision
	}
	marker := strings.HasPrefix(existing.Decision, resolvedMarkerPrefix)
	switch {
	case updated.Column == "needs-decision" && marker:
		return ""
	case updated.Column != "needs-decision" && existing.Column == "needs-decision":
		return resolvedMarkerPrefix + updated.Column
	case marker:
		return existing.Decision
	}
	if existing.Decision == "" || isPRCard(updated) {
		return ""
	}
	if updated.CommentsUnread || updated.Column == "done" {
		return existing.Decision
	}
	return ""
}

// branchReferenced reports whether branch is checked out in a listed worktree or names a handoff slot.
func (st *State) branchReferenced(branch string) bool {
	if branch == "" {
		return false
	}
	for _, wt := range st.Git.Worktrees {
		if wt.Branch == branch {
			return true
		}
	}
	for _, h := range st.Handoffs {
		if h != nil && h.Branch == branch {
			return true
		}
	}
	return false
}

// MergeForgeCards reconciles newly fetched remote cards for provider into the board,
// pruning legacy demo cards and stale remote cards belonging to provider while preserving
// legitimate local dashboard cards, cards from the other forge, and local hold/decision fields.
func (st *State) MergeForgeCards(synced []BoardCard, provider ForgeProvider) {
	syncedByID := make(map[string]BoardCard, len(synced))
	for _, c := range synced {
		syncedByID[c.ID] = c
	}
	merged := make([]BoardCard, 0, len(st.Cards)+len(synced))
	seen := make(map[string]bool, len(st.Cards)+len(synced))
	for _, existing := range st.Cards {
		if isLegacyDemoCard(existing) {
			continue
		}
		if updated, ok := syncedByID[existing.ID]; ok {
			if updated.HoldReason == "" && existing.HoldReason != "" {
				updated.HoldReason = existing.HoldReason
			}
			updated.Decision = mergedDecision(existing, updated)
			// A failed or short comments read would drop REQUEST CHANGES records and let the three-round stop pass,
			// so the last full read's review fields stand together until a full read replaces them (#611).
			if updated.CommentsUnread {
				updated.Review, updated.ReviewURL, updated.HandoffURL = existing.Review, existing.ReviewURL, existing.HandoffURL
				updated.Rejections, updated.RoundsContinue = existing.Rejections, existing.RoundsContinue
			}
			merged = append(merged, updated)
			seen[existing.ID] = true
			continue
		}
		isLocalTask := strings.HasPrefix(existing.ID, "ATEAM-") || existing.Forge == "" || existing.Forge == string(ForgeLocal)
		isOtherForge := provider != "" && existing.Forge != string(provider)
		// A merged or closed PR leaves the sync once 50 newer items close; its worktree would then read "no PR",
		// prune could not remove it and a handoff about it would read fresh again, so keep it while referenced (#612).
		keepDonePR := isPRCard(existing) && existing.Column == "done" && st.branchReferenced(existing.Branch)
		if isLocalTask || isOtherForge || keepDonePR {
			merged = append(merged, existing)
			seen[existing.ID] = true
		}
	}
	for _, updated := range synced {
		if seen[updated.ID] || isLegacyDemoCard(updated) {
			continue
		}
		merged = append(merged, updated)
		seen[updated.ID] = true
	}
	st.Cards = merged
	st.preserveActiveForgeSync()
	now := time.Now().UTC()
	if provider == ForgeGitHub || provider == ForgeGitea {
		if st.ForgeSyncedAt == nil {
			st.ForgeSyncedAt = make(map[ForgeProvider]time.Time)
		}
		st.ForgeSyncedAt[provider] = now
		if key := forgeTargetKey(st.ResolveForge(provider)); key != "" {
			if st.ForgeSyncTarget == nil {
				st.ForgeSyncTarget = make(map[ForgeProvider]string)
			}
			st.ForgeSyncTarget[provider] = key
		}
	}
	if st.Forge.Provider == "" || st.Forge.Provider == ForgeLocal || st.Forge.Provider == provider {
		st.BoardSyncedAt = now
		st.BoardSyncError = ""
	} else {
		st.BoardSyncedAt = st.SyncedAtFor(st.Forge)
	}
	st.ReconcileWorktrees()
	st.refreshHandoffStaleness(false, false)
}

func selectDoneBranchPR(branchPRs []BoardCard, wtHead string, wantMerged bool) *BoardCard {
	wtHead = strings.TrimSpace(wtHead)
	betterPR := func(cand, cur *BoardCard) bool {
		if cur == nil {
			return true
		}
		candNum, curNum := cardPRNumber(*cand), cardPRNumber(*cur)
		if candNum != curNum {
			return candNum > curNum
		}
		if !cand.UpdatedAt.Equal(cur.UpdatedAt) {
			return cand.UpdatedAt.After(cur.UpdatedAt)
		}
		return true
	}
	var headMatched, fallback *BoardCard
	for i := range branchPRs {
		c := &branchPRs[i]
		if c.Column != "done" || c.Merged != wantMerged {
			continue
		}
		if wtHead != "" && c.HeadSHA != "" && SameCommitSHA(wtHead, c.HeadSHA) {
			if betterPR(c, headMatched) {
				headMatched = c
			}
		} else if betterPR(c, fallback) {
			fallback = c
		}
	}
	if headMatched != nil {
		return headMatched
	}
	return fallback
}

// ReconcileWorktrees updates each Worktree.MergedIntoMain using synced PR cards (matching UI's rule) with branch ancestry (ahead == 0) as fallback.
func (st *State) ReconcileWorktrees() {
	if st == nil {
		return
	}
	for i := range st.Git.Worktrees {
		wt := &st.Git.Worktrees[i]
		branch := strings.TrimSpace(wt.Branch)
		if branch == "" || st.isDefaultBranch(branch) || branch == "detached" || branch == "HEAD" {
			continue
		}
		branchPRs, _ := st.branchPRCardsForWorktree(*wt)
		hasOpenPR := false
		for _, c := range branchPRs {
			if c.Column != "done" {
				hasOpenPR = true
				break
			}
		}
		if hasOpenPR {
			wt.MergedIntoMain = false
			continue
		}
		mergedPR := selectDoneBranchPR(branchPRs, wt.Head, true)
		if mergedPR != nil {
			if mergedPR.HeadSHA != "" && wt.Head != "" {
				if SameCommitSHA(wt.Head, mergedPR.HeadSHA) {
					wt.MergedIntoMain = true
				} else if wt.AheadCount > 0 {
					wt.MergedIntoMain = false
				}
			} else if wt.AheadCount > 0 {
				wt.MergedIntoMain = false
			} else if wt.Head != "" {
				wt.MergedIntoMain = true
			}
			continue
		}
		if wt.AheadCount > 0 {
			wt.MergedIntoMain = false
		}
	}
}

// ForgeCacheStaleThreshold is the age beyond which cached forge PR labels carry a cache-age caveat.
const ForgeCacheStaleThreshold = 10 * time.Minute

func cardForgeProvider(c BoardCard) ForgeProvider {
	p := ForgeProvider(strings.ToLower(strings.TrimSpace(c.Forge)))
	if p == ForgeGitHub || p == ForgeGitea {
		return p
	}
	id := strings.ToUpper(strings.TrimSpace(c.ID))
	if strings.HasPrefix(id, "GH-") {
		return ForgeGitHub
	}
	if strings.HasPrefix(id, "GT-") {
		return ForgeGitea
	}
	return ""
}

func (st *State) forgeConfigForProvider(p ForgeProvider) ForgeConfig {
	if st == nil {
		return ForgeConfig{}
	}
	if p != ForgeGitHub && p != ForgeGitea {
		return st.Forge
	}
	cfg := st.ResolveForge(p)
	if cfg.Provider == p {
		return cfg
	}
	return ForgeConfig{Provider: p}
}

func staleForgeCacheAgeAt(syncedAt time.Time) string {
	if syncedAt.IsZero() {
		return ""
	}
	d := time.Since(syncedAt)
	if d < ForgeCacheStaleThreshold {
		return ""
	}
	return formatCompactAge(d)
}

func withForgeCacheAge(status, age string) string {
	if age != "" {
		return fmt.Sprintf("%s (cache %s)", status, age)
	}
	return status
}

// readWorktreeCacheFile is a package-level seam so tests can count linked worktree cache reads (#381).
var readWorktreeCacheFile = os.ReadFile

// worktreeCacheEnvelope decodes only the forge sync timestamps and board cards from a linked worktree's
// .ateam/state.json, avoiding the cost of unmarshalling git status, handoffs, holds, shortcuts, and OpenSpec trees (#381).
type worktreeCacheEnvelope struct {
	Forge           ForgeConfig                 `json:"forge"`
	Forges          []ForgeConfig               `json:"forges"`
	BoardSyncedAt   time.Time                   `json:"board_synced_at"`
	ForgeSyncedAt   map[ForgeProvider]time.Time `json:"forge_synced_at"`
	ForgeSyncTarget map[ForgeProvider]string    `json:"forge_sync_target"`
	Cards           []BoardCard                 `json:"cards"`
}

// cachedWorktreeState loads and memoizes a linked worktree's .ateam/state.json at most once per State,
// skipping the read entirely when the cache file's mtime is not newer than st's oldest configured forge sync (#381).
func (st *State) cachedWorktreeState(path string, minSync time.Time) *State {
	path = filepath.Clean(strings.TrimSpace(path))
	if st == nil || path == "" {
		return nil
	}
	if st.worktreeCacheMemo != nil {
		if cached, ok := st.worktreeCacheMemo[path]; ok {
			return cached
		}
	} else {
		st.worktreeCacheMemo = make(map[string]*State)
	}
	cachePath := CacheFilePath(path)
	if !minSync.IsZero() {
		if info, err := os.Stat(cachePath); err != nil || !info.ModTime().After(minSync) {
			st.worktreeCacheMemo[path] = nil
			return nil
		}
	}
	var wtState *State
	if data, err := readWorktreeCacheFile(cachePath); err == nil {
		var env worktreeCacheEnvelope
		if json.Unmarshal(data, &env) == nil {
			wtState = &State{
				Forge:           env.Forge,
				Forges:          env.Forges,
				BoardSyncedAt:   env.BoardSyncedAt,
				ForgeSyncedAt:   env.ForgeSyncedAt,
				ForgeSyncTarget: env.ForgeSyncTarget,
				Cards:           env.Cards,
			}
		}
	}
	st.worktreeCacheMemo[path] = wtState
	return wtState
}

// branchPRCardsForWorktree returns the PR cards for wt.Branch and a per-provider syncedAt lookup,
// preferring wt's own .ateam/state.json for any provider whose sync timestamp there is newer than st's (#381).
func (st *State) branchPRCardsForWorktree(wt Worktree) ([]BoardCard, func(ForgeProvider) time.Time) {
	baseSyncedAt := func(p ForgeProvider) time.Time {
		if st == nil {
			return time.Time{}
		}
		return st.SyncedAtFor(st.forgeConfigForProvider(p))
	}
	branch := strings.TrimSpace(wt.Branch)
	if st == nil || branch == "" {
		return nil, baseSyncedAt
	}
	var wtState *State
	if path := strings.TrimSpace(wt.Path); path != "" && branch != strings.TrimSpace(st.Git.Branch) {
		var minSync time.Time
		for i, cfg := range MergeConfiguredForges(st.Forge, st.Forges) {
			ts := st.SyncedAtFor(cfg)
			if i == 0 || ts.Before(minSync) {
				minSync = ts
			}
		}
		wtState = st.cachedWorktreeState(path, minSync)
	}
	newerProvider := map[ForgeProvider]time.Time{}
	if wtState != nil {
		for _, p := range []ForgeProvider{ForgeGitHub, ForgeGitea} {
			wtSync := wtState.SyncedAtFor(wtState.forgeConfigForProvider(p))
			if !wtSync.IsZero() && wtSync.After(baseSyncedAt(p)) {
				newerProvider[p] = wtSync
			}
		}
	}
	syncedAtFor := func(p ForgeProvider) time.Time {
		if p != ForgeGitHub && p != ForgeGitea {
			p = st.Forge.Provider
		}
		if ts, ok := newerProvider[p]; ok {
			return ts
		}
		return baseSyncedAt(p)
	}
	var branchPRs []BoardCard
	for _, c := range st.Cards {
		if !isPRCard(c) || c.Branch != branch {
			continue
		}
		if _, replaced := newerProvider[cardForgeProvider(c)]; replaced {
			continue
		}
		branchPRs = append(branchPRs, c)
	}
	if wtState != nil && len(newerProvider) > 0 {
		for _, c := range wtState.Cards {
			if !isPRCard(c) || c.Branch != branch {
				continue
			}
			if _, ok := newerProvider[cardForgeProvider(c)]; ok {
				branchPRs = append(branchPRs, c)
			}
		}
	}
	return branchPRs, syncedAtFor
}

func (st *State) worktreePRStatusAndAge(wt Worktree) (string, string) {
	branch := strings.TrimSpace(wt.Branch)
	// "HEAD" is how caches written before #96 recorded a detached checkout.
	if branch == "" || branch == "detached" || branch == "HEAD" {
		return "detached", ""
	}
	if st.isDefaultBranch(branch) {
		return "default branch", ""
	}
	branchPRs, syncedAtFor := st.branchPRCardsForWorktree(wt)
	for _, c := range branchPRs {
		if c.Column != "done" {
			age := staleForgeCacheAgeAt(syncedAtFor(cardForgeProvider(c)))
			if num := cardPRNumber(c); num > 0 {
				return withForgeCacheAge(fmt.Sprintf("open PR #%d", num), age), age
			}
			return withForgeCacheAge("open PR "+c.ID, age), age
		}
	}
	if c := selectDoneBranchPR(branchPRs, wt.Head, true); c != nil {
		age := staleForgeCacheAgeAt(syncedAtFor(cardForgeProvider(*c)))
		num := cardPRNumber(*c)
		prRef := c.ID
		if num > 0 {
			prRef = fmt.Sprintf("#%d", num)
		}
		if c.HeadSHA != "" && wt.Head != "" && !SameCommitSHA(wt.Head, c.HeadSHA) {
			if !wt.MergedIntoMain || wt.AheadCount > 0 {
				return withForgeCacheAge(fmt.Sprintf("ahead of merged %s", prRef), age), age
			}
		} else if c.HeadSHA == "" && wt.AheadCount > 0 && !wt.MergedIntoMain {
			return withForgeCacheAge("unmerged commits ahead of main", age), age
		}
		return withForgeCacheAge(fmt.Sprintf("merged via %s", prRef), age), age
	}
	if c := selectDoneBranchPR(branchPRs, wt.Head, false); c != nil {
		age := staleForgeCacheAgeAt(syncedAtFor(cardForgeProvider(*c)))
		if num := cardPRNumber(*c); num > 0 {
			return withForgeCacheAge(fmt.Sprintf("closed without merge (#%d)", num), age), age
		}
		return withForgeCacheAge(fmt.Sprintf("closed without merge (%s)", c.ID), age), age
	}
	if wt.MergedIntoMain && wt.AheadCount == 0 {
		// shortcut: a branch at main's head reads as not started (a fast-forward merge reads "no commits yet" until main moves; a branch started from an older main still reads merged), upgrade when the branch's fork point is recorded.
		if head := st.defaultBranchHead(); head != "" && wt.Head != "" && SameCommitSHA(wt.Head, head) {
			return "no commits yet", ""
		}
		return "merged (ancestor of main)", ""
	}
	syncedAt := syncedAtFor("")
	age := staleForgeCacheAgeAt(syncedAt)
	if !syncedAt.IsZero() && !wt.HeadCommittedAt.IsZero() && wt.HeadCommittedAt.After(syncedAt) {
		return withForgeCacheAge("PR unknown (cache predates branch)", age), age
	}
	return withForgeCacheAge("no PR", age), age
}

// defaultBranchHead returns the head of the default-branch worktree, else of the current checkout when it is on the default branch.
func (st *State) defaultBranchHead() string {
	if st == nil {
		return ""
	}
	for _, wt := range st.Git.Worktrees {
		if st.isDefaultBranch(wt.Branch) {
			return wt.Head
		}
	}
	if st.isDefaultBranch(st.Git.Branch) {
		return st.Git.HeadSHA
	}
	return ""
}

// WorktreePRStatus returns a concise PR/merge status for wt (e.g. "merged via #57", "open PR #58", "ahead of merged #57", "closed without merge (#25)", "merged (ancestor of main)", "no commits yet", "default branch", or "no PR"), appending "(cache <age>)" to forge-derived labels when the supplying forge cache is older than ForgeCacheStaleThreshold.
func (st *State) WorktreePRStatus(wt Worktree) string {
	status, _ := st.worktreePRStatusAndAge(wt)
	return status
}

// ateamModule is the module path whose checkout the binary's build commit can be compared against.
// Go module paths are case-sensitive, so the match is exact.
const ateamModule = "github.com/c360studio/ateam"

// IsAteamCheckout reports whether root's go.mod declares the ateam module. It line-scans the file
// without spawning a subprocess, so the session-start hook stays inside its latency budget (#150).
func IsAteamCheckout(root string) bool {
	f, err := os.Open(filepath.Join(root, "go.mod"))
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		rest, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "module")
		if !ok || rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
			continue
		}
		return strings.Trim(strings.TrimSpace(rest), `"`) == ateamModule
	}
	return false
}

// PopulateMCPProvenance records the running MCP server's build revision alongside the on-disk ./bin/ateam revision and computes any staleness target SHA.
func (st *State) PopulateMCPProvenance(ctx context.Context, root, mcpLabel string) {
	if st == nil {
		return
	}
	mcpLabel = strings.TrimSpace(mcpLabel)
	if mcpLabel == "" {
		mcpLabel = BuildLabel()
	}
	st.MCPBuild = mcpLabel
	diskShort, diskLabel := ReadDiskBinaryBuild(ctx, root)
	if diskLabel != "" {
		st.DiskBuild = diskLabel
	} else {
		st.DiskBuild = mcpLabel
	}
	mcpShort := strings.TrimSuffix(mcpLabel, "-dirty")
	st.MCPStaleTarget = ""
	if diskShort != "" && diskShort != "unknown" && diskShort != "dev" && !SameCommitSHA(mcpShort, diskShort) {
		st.MCPStaleTarget = diskShort
		return
	}
	headSHA := strings.TrimSpace(st.Git.HeadSHA)
	// Outside the ateam checkout HEAD is the adopter's commit, which no ateam build is made from (#150, #535).
	if headSHA != "" && headSHA != "uncommitted" && IsAteamCheckout(root) {
		if mcpShort == "" || mcpShort == "unknown" || mcpShort == "dev" {
			if diskShort != "" && diskShort != "unknown" && diskShort != "dev" {
				st.MCPStaleTarget = diskShort
			} else {
				st.MCPStaleTarget = headSHA
			}
			return
		}
		if !SameCommitSHA(mcpShort, headSHA) {
			if diskShort != "" && diskShort != "unknown" && diskShort != "dev" && !SameCommitSHA(diskShort, mcpShort) {
				st.MCPStaleTarget = diskShort
			} else {
				st.MCPStaleTarget = headSHA
			}
		}
	}
}

// BoardSnapshot wraps the board cards with their last remote sync timestamp and any stale-cache fallback notice.
type BoardSnapshot struct {
	Forge          ForgeProvider `json:"forge"`
	SyncedAt       string        `json:"synced_at"`
	BoardSyncedAt  *time.Time    `json:"board_synced_at,omitempty"`
	CachedFallback bool          `json:"cached_fallback,omitempty"`
	SyncError      string        `json:"sync_error,omitempty"`
	Notice         string        `json:"notice,omitempty"`
	// Scope is the effective filter; Counts covers every card before filtering, so omitted history stays visible (#199).
	Scope     string         `json:"scope"`
	Counts    map[string]int `json:"counts"`
	Total     int            `json:"total"`
	NextAfter string         `json:"next_after,omitempty"`
	Complete  bool           `json:"complete"`
	Cards     []BoardCard    `json:"cards"`
}

// Board scopes: open is every column except done.
const (
	BoardScopeOpen = "open"
	BoardScopeDone = "done"
	BoardScopeAll  = "all"
)

// BoardQuery bounds a board read. An empty Scope means all, Limit 0 means no limit, and After is the
// next_after cursor of a previous page.
type BoardQuery struct {
	Scope string
	Limit int
	After string
}

// boardKey orders cards by number descending, then ID ascending. Both are immutable per card, so a keyset
// cursor neither loses nor repeats a card that changes column between pages (#199).
type boardKey struct {
	number int
	id     string
}

func (k boardKey) before(o boardKey) bool {
	if k.number != o.number {
		return k.number > o.number
	}
	return k.id < o.id
}

func (k boardKey) cursor() string { return strconv.Itoa(k.number) + ":" + k.id }

func parseBoardCursor(s string) (boardKey, error) {
	num, id, ok := strings.Cut(s, ":")
	n, err := strconv.Atoi(num)
	if !ok || err != nil || id == "" {
		return boardKey{}, fmt.Errorf("after: %q is not a board cursor; pass next_after from a previous page", s)
	}
	return boardKey{number: n, id: id}, nil
}

func boardScopeMatches(scope, column string) bool {
	switch scope {
	case BoardScopeOpen:
		return column != "done"
	case BoardScopeDone:
		return column == "done"
	}
	return true
}

// BoardView returns a BoardSnapshot including sync metadata and fallback status for CLI/MCP board responses,
// filtered by q.Scope and paged by q.Limit and q.After. Invalid query fields return an error naming the field.
func (st *State) BoardView(q BoardQuery) (BoardSnapshot, error) {
	scope := q.Scope
	if scope == "" {
		scope = BoardScopeAll
	}
	if scope != BoardScopeOpen && scope != BoardScopeDone && scope != BoardScopeAll {
		return BoardSnapshot{}, fmt.Errorf("scope: %q is not one of open, done, all", q.Scope)
	}
	if q.Limit < 0 {
		return BoardSnapshot{}, fmt.Errorf("limit: %d is negative", q.Limit)
	}
	var after *boardKey
	if q.After != "" {
		k, err := parseBoardCursor(q.After)
		if err != nil {
			return BoardSnapshot{}, err
		}
		after = &k
	}

	counts := map[string]int{}
	matched := make([]BoardCard, 0, len(st.Cards))
	for _, c := range st.Cards {
		counts[c.Column]++
		if boardScopeMatches(scope, c.Column) {
			matched = append(matched, c)
		}
	}
	sort.Slice(matched, func(i, j int) bool {
		return boardKey{matched[i].Number, matched[i].ID}.before(boardKey{matched[j].Number, matched[j].ID})
	})
	start := 0
	if after != nil {
		start = sort.Search(len(matched), func(i int) bool {
			return after.before(boardKey{matched[i].Number, matched[i].ID})
		})
	}
	cards := matched[start:]
	nextAfter := ""
	if q.Limit > 0 && len(cards) > q.Limit {
		cards = cards[:q.Limit]
		last := cards[len(cards)-1]
		nextAfter = boardKey{last.Number, last.ID}.cursor()
	}

	syncedAt := "never"
	var tsPtr *time.Time
	activeSync := st.SyncedAtFor(st.Forge)
	if !activeSync.IsZero() {
		utc := activeSync.UTC()
		syncedAt = utc.Format(time.RFC3339)
		tsPtr = &utc
	}
	snap := BoardSnapshot{
		Forge:         st.Forge.Provider,
		SyncedAt:      syncedAt,
		BoardSyncedAt: tsPtr,
		Scope:         scope,
		Counts:        counts,
		Total:         len(matched),
		NextAfter:     nextAfter,
		Complete:      nextAfter == "",
		Cards:         cards,
	}
	if strings.TrimSpace(st.BoardSyncError) != "" {
		snap.CachedFallback = true
		snap.SyncError = strings.TrimSpace(st.BoardSyncError)
		snap.Notice = fmt.Sprintf("WARNING: forge sync failed (%s); serving cached board (synced=%s)", snap.SyncError, syncedAt)
	}
	return snap, nil
}

// checkCardURL refuses a non-empty card URL that is not http(s) with a host, so a javascript: or data: link
// sent to the board API or a webhook is never stored and served as a clickable href (#473).
func checkCardURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("card url must be an http or https URL with a host: %q", raw)
	}
	return nil
}

// MoveCard moves an existing card by ID to a new column. A nil agent keeps the assignee, an empty one clears it
// and any other value sets it (#473: the board's Unassigned option sends "").
func (st *State) MoveCard(id, column string, agent *string) (BoardCard, error) {
	id = strings.TrimSpace(id)
	column = strings.TrimSpace(column)
	if id == "" || column == "" {
		return BoardCard{}, fmt.Errorf("id and column are required")
	}
	for i := range st.Cards {
		if st.Cards[i].ID == id {
			// A forge card's done is the forge's closed state, which next reads; a local move would fake it (#623 D8).
			c := st.Cards[i]
			if (c.Forge == "github" || c.Forge == "gitea") && (c.Column == "done") != (column == "done") {
				verb := "close"
				if c.Column == "done" {
					verb = "reopen"
				}
				return BoardCard{}, fmt.Errorf("card %s is on %s: %s #%d on the forge, then sync", id, c.Forge, verb, c.Number)
			}
			st.Cards[i].Column = column
			if agent != nil {
				st.Cards[i].Agent = strings.TrimSpace(*agent)
			}
			st.Cards[i].UpdatedAt = time.Now().UTC()
			return st.Cards[i], nil
		}
	}
	return BoardCard{}, fmt.Errorf("card %q not found", id)
}

// Refresh inspects live git worktrees, shortcuts, OpenSpec queue, and optional forge state.
func Refresh(ctx context.Context, root string, syncRemote bool) (*State, error) {
	cached, err := Load(root)
	if err != nil {
		return nil, err
	}
	gs := SnapshotGit(ctx, root)
	detectedForge := DetectForge(ctx, root, gs.RemoteURL)
	settings := settingsOrDefault(root)
	committedForges := settings.Forges
	cached.refreshForgeConfig(detectedForge, committedForges)
	forgeCfg := cached.Forge
	shortcuts, err := ScanShortcuts(root)
	if err != nil {
		return nil, err
	}
	// #460: a Hold or queue scan error is recorded, not returned, so handoff, pickup, prune and the board
	// still write; spec-check and state holds stay fail-closed.
	var scanErrs []string
	holds, holdErr := ScanHolds(root)
	if holdErr != nil {
		scanErrs = append(scanErrs, holdErr.Error())
	}
	queue, queueErr := ScanOpenSpecQueue(root)
	if queueErr != nil {
		scanErrs = append(scanErrs, queueErr.Error())
	}
	specs, err := ScanOpenSpecSpecs(root)
	if err != nil {
		return nil, err
	}
	var syncedCards []BoardCard
	var milestones []MilestoneCount
	var milestonesErr error
	if syncRemote {
		cards, err := SyncForgeBoard(ctx, root, forgeCfg)
		if err != nil {
			return nil, err
		}
		syncedCards = cards
		milestones, milestonesErr = SyncForgeMilestones(ctx, root, forgeCfg)
	}
	return Update(root, func(st *State) error {
		st.Git = gs
		st.refreshForgeConfig(detectedForge, committedForges)
		st.Shortcuts = shortcuts
		if holdErr == nil {
			st.Holds = holds
		}
		if queueErr == nil {
			st.OpenSpecQueue = queue
		}
		st.HoldScanError = strings.Join(scanErrs, "; ")
		st.OpenSpecSpecs = specs
		st.QueueMaxMilestoneIssues = settings.queueMaxMilestoneIssues()
		if syncRemote {
			st.MergeForgeCards(syncedCards, forgeCfg.Provider)
			st.SetForgeMilestones(forgeCfg.Provider, milestones, milestonesErr)
		}
		st.ReconcileWorktrees()
		st.refreshHandoffStaleness(false, false)
		return nil
	})
}

func (st *State) hasCardsForProvider(p ForgeProvider) bool {
	if st == nil || (p != ForgeGitHub && p != ForgeGitea) {
		return false
	}
	for _, c := range st.Cards {
		if cardForgeProvider(c) == p {
			return true
		}
	}
	return false
}

// RefreshWithBestEffortSync refreshes local state and attempts a bounded remote forge sync when a remote forge is configured and the board cache is older than maxAge (falling back to cached cards on sync failure).
func RefreshWithBestEffortSync(ctx context.Context, root string, maxAge time.Duration) (*State, error) {
	st, err := Refresh(ctx, root, false)
	if err != nil {
		return nil, err
	}
	if st.Forge.Provider != ForgeGitHub && st.Forge.Provider != ForgeGitea {
		return st, nil
	}
	var toSync []ForgeConfig
	for _, cfg := range MergeConfiguredForges(st.Forge, st.Forges) {
		syncedAt := st.SyncedAtFor(cfg)
		if cfg.Provider != st.Forge.Provider && syncedAt.IsZero() && !st.hasCardsForProvider(cfg.Provider) {
			continue
		}
		if maxAge > 0 && !syncedAt.IsZero() && time.Since(syncedAt) < maxAge {
			continue
		}
		toSync = append(toSync, cfg)
	}
	if len(toSync) == 0 {
		return st, nil
	}
	type syncedForge struct {
		provider      ForgeProvider
		cards         []BoardCard
		milestones    []MilestoneCount
		milestonesErr error
	}
	var (
		syncedResults []syncedForge
		syncErrors    []string
	)
	for _, cfg := range toSync {
		sctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		cards, syncErr := SyncForgeBoard(sctx, root, cfg)
		if syncErr != nil {
			cancel()
			syncErrors = append(syncErrors, syncErr.Error())
			continue
		}
		milestones, milestonesErr := SyncForgeMilestones(sctx, root, cfg)
		cancel()
		syncedResults = append(syncedResults, syncedForge{provider: cfg.Provider, cards: cards, milestones: milestones, milestonesErr: milestonesErr})
	}
	updated, err := Update(root, func(cur *State) error {
		for _, res := range syncedResults {
			cur.MergeForgeCards(res.cards, res.provider)
			cur.SetForgeMilestones(res.provider, res.milestones, res.milestonesErr)
		}
		cur.BoardSyncError = strings.Join(syncErrors, "; ")
		return nil
	})
	if err != nil {
		st.BoardSyncError = err.Error()
		return st, nil
	}
	updated.CurrentAgent = st.CurrentAgent
	updated.CurrentSessionID = st.CurrentSessionID
	return updated, nil
}

// dropSettingsForges forgets a forge list copied from a committed list that is gone: it restores the
// board edit that list shadowed, else leaves the cache unconfigured. Refresh and every board edit run it
// first, so an edit accepted after the list was removed is not discarded by the next refresh.
func (st *State) dropSettingsForges() {
	if !st.ForgesFromSettings {
		return
	}
	st.preserveActiveForgeSync()
	st.ForgesFromSettings = false
	if board := st.BoardForges; board != nil {
		st.Forge, st.Forges, st.ForgesConfigured, st.BoardForges = board.Forge, board.Forges, true, nil
	} else {
		st.Forge, st.Forges, st.ForgesConfigured = ForgeConfig{Provider: ForgeLocal}, nil, false
	}
	st.BoardSyncedAt = st.SyncedAtFor(st.Forge)
}

// refreshForgeConfig seeds automatic detection until the user explicitly edits settings. A forges list
// committed in .agents/ateam.json is authoritative over both: detection then only picks which of its
// entries is active (#333 D4 A).
func (st *State) refreshForgeConfig(detected ForgeConfig, committed []ForgeConfig) {
	if len(committed) > 0 {
		st.preserveActiveForgeSync()
		if !st.ForgesFromSettings && st.ForgesConfigured {
			st.BoardForges = &ForgeSnapshot{Forge: st.Forge, Forges: append([]ForgeConfig(nil), st.Forges...)}
		}
		st.ForgesFromSettings = true
		st.Forges = append([]ForgeConfig(nil), committed...)
		st.ForgesConfigured = true
		st.Forge = committed[0]
		for _, cfg := range committed {
			if cfg.Provider == detected.Provider {
				st.Forge = cfg
				break
			}
		}
		st.BoardSyncedAt = st.SyncedAtFor(st.Forge)
		return
	}
	st.dropSettingsForges()
	if st.ForgesConfigured {
		return
	}
	st.preserveActiveForgeSync()
	// In automatic mode, the current origin replaces its previously detected target.
	st.Forges = MergeConfiguredForges(ForgeConfig{}, append(st.Forges, detected))
	st.Forge = ForgeConfig{Provider: ForgeLocal}
	for _, cfg := range st.Forges {
		if cfg.Provider == detected.Provider {
			st.Forge = cfg
			break
		}
	}
	st.BoardSyncedAt = st.SyncedAtFor(st.Forge)
}

// UpsertForge adds or updates a configured forge provider on the state.
func (st *State) UpsertForge(cfg ForgeConfig) error {
	var err error
	cfg, err = normalizeForgeConfig(cfg)
	if err != nil {
		return err
	}
	st.dropSettingsForges()
	st.preserveActiveForgeSync()
	st.Forges = MergeConfiguredForges(st.Forge, st.Forges)
	st.ForgesConfigured = true
	updated := false
	for i := range st.Forges {
		if st.Forges[i].Provider == cfg.Provider {
			st.Forges[i] = cfg
			updated = true
			break
		}
	}
	if !updated {
		st.Forges = append(st.Forges, cfg)
	}
	if st.Forge.Provider == "" || st.Forge.Provider == ForgeLocal || st.Forge.Provider == cfg.Provider {
		st.Forge = cfg
	}
	st.BoardSyncedAt = st.SyncedAtFor(st.Forge)
	return nil
}

// RemoveForge removes a configured forge provider from the state.
func (st *State) RemoveForge(provider ForgeProvider) {
	p := ForgeProvider(strings.ToLower(strings.TrimSpace(string(provider))))
	if p != ForgeGitHub && p != ForgeGitea {
		return
	}
	st.dropSettingsForges()
	st.preserveActiveForgeSync()
	st.ForgesConfigured = true
	var kept []ForgeConfig
	for _, f := range MergeConfiguredForges(st.Forge, st.Forges) {
		if f.Provider != p {
			kept = append(kept, f)
		}
	}
	st.Forges = kept
	if st.Forge.Provider == p {
		if len(st.Forges) > 0 {
			st.Forge = st.Forges[0]
		} else {
			st.Forge = ForgeConfig{Provider: ForgeLocal}
		}
	}
	st.BoardSyncedAt = st.SyncedAtFor(st.Forge)
}

// ResolveForge returns the ForgeConfig for provider from st.Forges, or falls back to st.Forge.
func (st *State) ResolveForge(provider ForgeProvider) ForgeConfig {
	p := ForgeProvider(strings.ToLower(strings.TrimSpace(string(provider))))
	for _, f := range st.Forges {
		if f.Provider == p {
			return f
		}
	}
	if p == "" || p == st.Forge.Provider {
		return st.Forge
	}
	return ForgeConfig{}
}

// SnapshotGit collects current branch, HEAD SHA, dirty files, remote URL, and worktree list.
func SnapshotGit(ctx context.Context, root string) GitStatus {
	var gs GitStatus
	gs.DefaultBranch = settingsOrDefault(root).DefaultBranch
	gs.Branch = runGitLine(ctx, root, "branch", "--show-current")
	if gs.Branch == "" {
		gs.Branch = defaultBranchLabel(gs.DefaultBranch)
	}
	gs.HeadSHA = runGitLine(ctx, root, "rev-parse", "--short", "HEAD")
	if gs.HeadSHA == "" {
		gs.HeadSHA = "uncommitted"
	}
	gs.RemoteURL = runGitLine(ctx, root, "remote", "get-url", "origin")
	gs.UserName, gs.UserEmail = resolveGitUser(
		runGitLine(ctx, root, "config", "user.name"),
		runGitLine(ctx, root, "config", "user.email"),
		currentOSUser(),
	)

	porcelain, statusErr := gitStatusPorcelain(ctx, root)
	if statusErr != nil {
		// An unreadable index or the 2 s timeout must not read as clean: the handoff and its commit status would
		// then call the checkout clean (#461). Dirty is a plain bool here, so unknown counts as dirty.
		gs.Dirty = true
		gs.DirtyFiles = []string{"git status failed: " + statusErr.Error()}
	} else if strings.TrimSpace(porcelain) != "" {
		gs.Dirty = true
		for _, line := range strings.Split(strings.TrimSpace(porcelain), "\n") {
			if strings.TrimSpace(line) != "" {
				gs.DirtyFiles = append(gs.DirtyFiles, strings.TrimSpace(line))
			}
		}
	}
	candidates := fallbackDefaultBranches[:]
	if gs.DefaultBranch != "" {
		candidates = []string{gs.DefaultBranch}
	}
	for _, b := range candidates {
		if sha := runGitLine(ctx, root, "rev-parse", "--short", "--verify", "--quiet", "refs/remotes/origin/"+b); sha != "" {
			gs.DefaultRemoteRef, gs.DefaultRemoteHead = "origin/"+b, sha
			// Left counts local-only commits (ahead), right counts remote-only commits (behind), in one call (#251).
			counts := strings.Fields(runGitLine(ctx, root, "rev-list", "--left-right", "--count", "refs/heads/"+b+"...refs/remotes/origin/"+b))
			if len(counts) == 2 {
				gs.DefaultAheadOfRemote, _ = strconv.Atoi(counts[0])
				gs.DefaultBehindRemote, _ = strconv.Atoi(counts[1])
			}
			wr := snapshotWholeReview(ctx, root, "refs/remotes/origin/"+b)
			gs.WholeReview = &wr
			break
		}
	}
	// With default_branch unset, main or master is the default branch, so ahead/behind counts against whichever
	// exists locally, main first (#461).
	aheadBase := gs.DefaultBranch
	if aheadBase == "" {
		for _, b := range fallbackDefaultBranches {
			if runGitLine(ctx, root, "rev-parse", "--verify", "--quiet", "refs/heads/"+b) != "" {
				aheadBase = b
				break
			}
		}
	}
	gs.Worktrees = parseWorktrees(runGitOutput(ctx, root, "worktree", "list", "--porcelain"))
	for i := range gs.Worktrees {
		wt := &gs.Worktrees[i]
		if wt.Head != "" {
			rawTs, subj, ok := strings.Cut(runGitLine(ctx, root, "log", "-1", "--format=%ct\t%s", wt.Head), "\t")
			if ok {
				wt.Subject = subj
				if sec, err := strconv.ParseInt(strings.TrimSpace(rawTs), 10, 64); err == nil && sec > 0 {
					wt.HeadCommittedAt = time.Unix(sec, 0).UTC()
				}
			} else {
				wt.Subject = rawTs
			}
		}
		if wt.Path != "" {
			if info, err := os.Stat(wt.Path); err == nil && info.IsDir() {
				// A failed status leaves Dirty nil (unknown), which prune keeps (#461).
				if out, err := gitStatusPorcelain(ctx, wt.Path); err == nil {
					wtDirty := strings.TrimSpace(out) != ""
					wt.Dirty = &wtDirty
				}
			}
		}
		if wt.Head != "" && aheadBase != "" && !isDefaultBranchName(gs.DefaultBranch, wt.Branch) {
			if counts := strings.Fields(runGitLine(ctx, root, "rev-list", "--left-right", "--count", aheadBase+"..."+wt.Head)); len(counts) == 2 {
				behind, errB := strconv.Atoi(counts[0])
				ahead, errA := strconv.Atoi(counts[1])
				if errB == nil && errA == nil {
					wt.BehindCount = behind
					wt.AheadCount = ahead
					wt.MergedIntoMain = ahead == 0
				}
			}
		}
	}
	return gs
}

func currentOSUser() string {
	if u := strings.TrimSpace(os.Getenv("USER")); u != "" {
		return u
	}
	return strings.TrimSpace(os.Getenv("USERNAME"))
}

func resolveGitUser(gitName, gitEmail, osUser string) (name, email string) {
	name = strings.TrimSpace(gitName)
	email = strings.TrimSpace(gitEmail)
	if name == "" && email != "" {
		if prefix, _, ok := strings.Cut(email, "@"); ok && strings.TrimSpace(prefix) != "" {
			name = strings.TrimSpace(prefix)
		}
	}
	if name == "" {
		name = strings.TrimSpace(osUser)
	}
	if name == "" {
		name = "Local User"
	}
	return name, email
}

func parseWorktrees(porcelain string) []Worktree {
	var out []Worktree
	var cur Worktree
	flush := func() {
		if cur.Path != "" {
			cur.Agent = inferAgentFromBranch(cur.Branch)
			out = append(out, cur)
			cur = Worktree{}
		}
	}
	for _, line := range strings.Split(porcelain, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			flush()
			continue
		}
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			flush()
			cur.Path = strings.TrimSpace(p)
		} else if h, ok := strings.CutPrefix(line, "HEAD "); ok {
			cur.Head = strings.TrimSpace(h)
			if len(cur.Head) > 8 {
				cur.Head = cur.Head[:8]
			}
		} else if b, ok := strings.CutPrefix(line, "branch "); ok {
			cur.Branch = strings.TrimPrefix(strings.TrimSpace(b), "refs/heads/")
		}
	}
	flush()
	return out
}

func inferAgentFromBranch(branch string) string {
	for _, a := range []string{"claude", "codex", "gemini", "agy"} {
		if strings.HasPrefix(strings.ToLower(branch), a+"/") {
			return a
		}
	}
	return ""
}

func runGitLine(ctx context.Context, root string, args ...string) string {
	return strings.TrimSpace(runGitOutput(ctx, root, args...))
}

func runGitOutput(ctx context.Context, root string, args ...string) string {
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// gitStatusPorcelain runs git status --porcelain in dir under runGitOutput's 2 s timeout. Unlike runGitOutput it
// returns the failure, with git's stderr, so a caller can tell an unreadable tree from a clean one (#461).
func gitStatusPorcelain(ctx context.Context, dir string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", "status", "--porcelain")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && strings.TrimSpace(string(exitErr.Stderr)) != "" {
			return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", err
	}
	return string(out), nil
}

// ReadFastGitHead reads .git/HEAD (including linked worktree .git files and commondir refs) directly from disk without spawning git, keeping hook latency <10ms.
func ReadFastGitHead(root string) (branch, shortSHA string) {
	gitDir, commonDir, ok := resolveGitDirs(root)
	if !ok {
		return "", ""
	}
	headBytes, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return "", ""
	}
	headStr := strings.TrimSpace(string(headBytes))
	if ref, ok := strings.CutPrefix(headStr, "ref:"); ok {
		ref = strings.TrimSpace(ref)
		branch = strings.TrimPrefix(ref, "refs/heads/")
		for _, dir := range []string{gitDir, commonDir} {
			if refBytes, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ref))); err == nil {
				sha := strings.TrimSpace(string(refBytes))
				if len(sha) >= 7 {
					return branch, sha[:7]
				}
			}
		}
		for _, dir := range []string{gitDir, commonDir} {
			if packed, err := os.ReadFile(filepath.Join(dir, "packed-refs")); err == nil {
				for _, line := range strings.Split(string(packed), "\n") {
					line = strings.TrimSpace(line)
					if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "^") {
						continue
					}
					fields := strings.Fields(line)
					if len(fields) == 2 && fields[1] == ref && len(fields[0]) >= 7 {
						return branch, fields[0][:7]
					}
				}
			}
		}
		return branch, ""
	}
	if len(headStr) >= 7 {
		return "HEAD", headStr[:7]
	}
	return "", ""
}

// GitCommonDir returns the git common dir shared by root and all its linked worktrees,
// reading .git, gitdir:, and commondir files only (no git subprocess).
func GitCommonDir(root string) (string, bool) {
	_, commonDir, ok := resolveGitDirs(root)
	return commonDir, ok
}

func resolveGitDirs(root string) (gitDir, commonDir string, ok bool) {
	dotGit := filepath.Join(root, ".git")
	info, err := os.Stat(dotGit)
	if err != nil {
		return "", "", false
	}
	if info.IsDir() {
		return dotGit, dotGit, true
	}
	data, err := os.ReadFile(dotGit)
	if err != nil {
		return "", "", false
	}
	line := strings.TrimSpace(string(data))
	rawGitDir, found := strings.CutPrefix(line, "gitdir:")
	if !found {
		return "", "", false
	}
	rawGitDir = strings.TrimSpace(rawGitDir)
	if !filepath.IsAbs(rawGitDir) {
		rawGitDir = filepath.Join(root, filepath.FromSlash(rawGitDir))
	}
	gitDir = filepath.Clean(rawGitDir)
	commonDir = gitDir
	if commonBytes, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil {
		cd := strings.TrimSpace(string(commonBytes))
		if cd != "" {
			if !filepath.IsAbs(cd) {
				cd = filepath.Join(gitDir, filepath.FromSlash(cd))
			}
			commonDir = filepath.Clean(cd)
		}
	}
	return gitDir, commonDir, true
}

// summaryDirtyField renders the [ateam] dirty value; on the default branch it names uncommitted changes and
// appends "| behind=N" when the local branch trails its remote (#251).
func summaryDirtyField(gs GitStatus) string {
	field := fmt.Sprintf("%v", gs.Dirty)
	if gs.Branch == "" || gs.Branch != strings.TrimPrefix(gs.DefaultRemoteRef, "origin/") {
		return field
	}
	if gs.Dirty {
		field += " (uncommitted changes)"
	}
	if gs.DefaultBehindRemote > 0 {
		field += fmt.Sprintf(" | behind=%d", gs.DefaultBehindRemote)
	}
	return field
}

// BuildPickupSummary creates a concise reconciliation report for SessionStart or pickup.
func BuildPickupSummary(st *State) string {
	st.ReconcileWorktrees()
	if st.Handoffs != nil {
		st.PruneStaleHandoffs()
	}
	var b strings.Builder
	holdsDisplay := fmt.Sprintf("%d", len(st.Holds))
	if st.HoldScanError != "" {
		holdsDisplay = "unavailable"
	}
	syncedDisplay := "never"
	if activeSync := st.SyncedAtFor(st.Forge); !activeSync.IsZero() {
		syncedDisplay = activeSync.UTC().Format(time.RFC3339)
	}
	buildField := fmt.Sprintf("build=%s", BuildLabel())
	if strings.TrimSpace(st.MCPBuild) != "" {
		diskBuild := strings.TrimSpace(st.DiskBuild)
		if diskBuild == "" {
			diskBuild = BuildLabel()
		}
		buildField = fmt.Sprintf("build=%s mcp=%s", diskBuild, strings.TrimSpace(st.MCPBuild))
	}
	if st.Git.WholeReview != nil {
		holdsDisplay += " | since-review=" + st.Git.WholeReview.String()
	}
	holdsDisplay += " | next=" + st.ComputeNext().Field()
	holdsDisplay += " | queue=" + st.ComputeQueue().Field()
	fmt.Fprintf(&b, "[ateam] mode=%s | forge=%s | branch=%s | head=%s | dirty=%s | shortcuts=%d | holds=%s | %s | synced=%s (closed capped at %d)\n",
		st.Mode, st.Forge.Provider, st.Git.Branch, st.Git.HeadSHA, summaryDirtyField(st.Git), len(st.Shortcuts), holdsDisplay, buildField, syncedDisplay, closedItemCap)
	if strings.TrimSpace(st.MCPStaleTarget) != "" {
		fmt.Fprintf(&b, "WARNING: MCP server binary is stale; restart the client to pick up %s\n", strings.TrimSpace(st.MCPStaleTarget))
	}
	if st.HoldScanError != "" {
		fmt.Fprintf(&b, "WARNING: Hold/OpenSpec scan failed (%s) — hold status unavailable\n", st.HoldScanError)
	}
	if strings.TrimSpace(st.BoardSyncError) != "" {
		fmt.Fprintf(&b, "WARNING: Forge board sync failed (serving cached board, synced=%s): %s\n", syncedDisplay, strings.TrimSpace(st.BoardSyncError))
	}
	if st.Writer != nil && !st.Writer.LastSeen.IsZero() {
		age := time.Since(st.Writer.LastSeen).Round(time.Second)
		if age < 0 {
			age = 0
		}
		pane := ""
		// The pane is the innermost terminal, so it wins when both are recorded (#558).
		if st.Writer.HerdrPaneID != "" {
			pane = fmt.Sprintf(" (herdr pane %s)", st.Writer.HerdrPaneID)
		} else if st.Writer.HcTerminalID != "" {
			pane = fmt.Sprintf(" (hc terminal %s)", st.Writer.HcTerminalID)
		}
		pidSuffix := ""
		if elsewhere := leaseElsewhere(st.Writer); elsewhere != "" {
			pidSuffix = " (" + elsewhere + ")"
		} else if st.Writer.PID > 0 && !IsProcessAlive(st.Writer.PID) {
			pidSuffix = " (exited)"
		}
		fmt.Fprintf(&b, "Writer lease: agent=%s session=%s pid=%d%s last_seen=%s ago%s\n",
			st.Writer.Agent, st.Writer.SessionID, st.Writer.PID, pidSuffix, age, pane)
		if CompetingWriter(st) != nil {
			fmt.Fprintf(&b, "WARNING: another writer may be active (agent=%s, session=%s, pid=%d, last_seen=%s ago)%s\n",
				st.Writer.Agent, st.Writer.SessionID, st.Writer.PID, age, pane)
		}
	}
	if st.WriterLeaseError != "" {
		fmt.Fprintf(&b, "WARNING: writer lease unreadable: %s\n", st.WriterLeaseError)
	}
	writePickupTaskLease(&b, st)
	writePickupWorktrees(&b, st)
	var inFlightChanges, completedChanges []OpenSpecChange
	for _, ch := range st.OpenSpecQueue {
		if ch.IsCompletedUnarchived() {
			completedChanges = append(completedChanges, ch)
		} else {
			inFlightChanges = append(inFlightChanges, ch)
		}
	}
	if len(inFlightChanges) > 0 {
		fmt.Fprintf(&b, "OpenSpec in-flight changes: %d\n", len(inFlightChanges))
		for _, ch := range inFlightChanges {
			fmt.Fprintf(&b, "  - %s (%d/%d tasks, %d caveats)\n", ch.Name, ch.CompletedTasks, ch.TotalTasks, len(ch.Caveats))
		}
	}
	if len(completedChanges) > 0 {
		fmt.Fprintf(&b, "OpenSpec completed changes (done, not archived): %d\n", len(completedChanges))
		for _, ch := range completedChanges {
			fmt.Fprintf(&b, "  - %s (%d/%d tasks, done, not archived)\n", ch.Name, ch.CompletedTasks, ch.TotalTasks)
		}
	}
	if len(st.Holds) > 0 {
		fmt.Fprintf(&b, "Active Hold items:\n")
		for _, h := range st.Holds {
			fmt.Fprintf(&b, "  - %s:%d %s\n", h.File, h.Line, cleanTaskText(normalizeHoldPrefix(h.Text)))
		}
	}
	var decisions []BoardCard
	for _, c := range st.Cards {
		if strings.TrimSpace(c.Decision) != "" {
			decisions = append(decisions, c)
			if len(decisions) >= 5 {
				break
			}
		}
	}
	if len(decisions) > 0 {
		fmt.Fprintf(&b, "Recent decisions:\n")
		for _, c := range decisions {
			fmt.Fprintf(&b, "  - %s (%s): %s\n", c.ID, c.Title, displayDecision(c.Decision, c.Milestone))
		}
	}
	writePickupHandoffs(&b, st)
	return strings.TrimSpace(b.String())
}

func writePickupHandoffs(b *strings.Builder, st *State) {
	curKey := st.CurrentHandoffKey()
	if st.Handoffs != nil {
		if cur := st.Handoffs[curKey]; cur != nil {
			fmt.Fprintf(b, "Last Handoff:\n%s", FormatFiveFieldPrompt(*cur))
		} else {
			fmt.Fprintf(b, "Last Handoff: none for %s\n", curKey)
		}
		var otherKeys []string
		for k, h := range st.Handoffs {
			if k != curKey && h != nil {
				otherKeys = append(otherKeys, k)
			}
		}
		sort.Strings(otherKeys)
		for _, k := range otherKeys {
			fmt.Fprintf(b, "%s\n", st.formatOtherHandoffLine(k, st.Handoffs[k]))
		}
		return
	}
	if st.LastHandoff != nil {
		reasons := st.HandoffStaleReasons()
		if len(reasons) > 0 {
			fmt.Fprintf(b, "Last Handoff (%s): STALE — handoff omitted (%s)\n", reasons[0], strings.Join(reasons, "; "))
		} else {
			legacyBranch := strings.TrimSpace(st.LastHandoff.Branch)
			if legacyBranch == "" {
				legacyBranch = strings.TrimSpace(st.Git.Branch)
			}
			legacyKey := HandoffSlotKey(st.LastHandoff.Agent, legacyBranch)
			if legacyKey == curKey || (normalizeAgentKey(st.LastHandoff.Agent) == "" && !st.hasExplicitOrInferredAgent()) {
				fmt.Fprintf(b, "Last Handoff:\n%s", FormatFiveFieldPrompt(*st.LastHandoff))
			} else {
				fmt.Fprintf(b, "Last Handoff: none for %s\n", curKey)
				fmt.Fprintf(b, "%s\n", st.formatOtherHandoffLine(legacyKey, st.LastHandoff))
			}
		}
		return
	}
	fmt.Fprintf(b, "Last Handoff: none for %s\n", curKey)
}

func formatCompactAge(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Round(time.Second)/time.Second))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Round(time.Minute)/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Round(time.Hour)/time.Hour))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func formatHandoffRelativeAge(t time.Time) string {
	if t.IsZero() {
		return "just now"
	}
	return formatCompactAge(time.Since(t)) + " ago"
}

// isActiveForgePRCard reports whether c is a PR card of the active forge. With GitHub and Gitea both
// configured, PR numbers and branch names repeat across forges, so a merged Gitea PR #42 must not mark
// a handoff about GitHub PR #42 stale (#459); HandoffCommitStatuses scopes the same way.
func (st *State) isActiveForgePRCard(c BoardCard) bool {
	return isPRCard(c) && cardForgeProvider(c) == st.Forge.Provider
}

func (st *State) isPRClosedOnBoard(prNum int) bool {
	if st == nil || prNum <= 0 {
		return false
	}
	for _, c := range st.Cards {
		if st.isActiveForgePRCard(c) && cardPRNumber(c) == prNum && c.Column == "done" {
			return true
		}
	}
	return false
}

func (st *State) handoffPRLabel(h *Handoff) string {
	if h == nil {
		return ""
	}
	if st != nil && strings.TrimSpace(h.Branch) != "" && !st.isDefaultBranch(h.Branch) {
		for _, c := range st.Cards {
			if st.isActiveForgePRCard(c) && c.Branch == h.Branch && c.Column != "done" {
				if num := cardPRNumber(c); num > 0 {
					return fmt.Sprintf("PR #%d", num)
				}
			}
		}
	}
	if m := handoffGoalSubjectPRRe.FindStringSubmatch(h.Goal); len(m) >= 2 {
		if prNum, err := strconv.Atoi(m[1]); err == nil && prNum > 0 && !st.isPRClosedOnBoard(prNum) {
			return fmt.Sprintf("PR #%d", prNum)
		}
	}
	for _, s := range []string{h.Addresses, h.Goal} {
		for _, m := range handoffPRRefRe.FindAllStringSubmatch(s, -1) {
			if len(m) >= 2 {
				if prNum, err := strconv.Atoi(m[1]); err == nil && prNum > 0 && !st.isPRClosedOnBoard(prNum) {
					return fmt.Sprintf("PR #%d", prNum)
				}
			}
		}
	}
	return ""
}

// handoffAttribution names a slot as "<key> (<age>[, PR #n])".
func (st *State) handoffAttribution(key string, h *Handoff) string {
	age := formatHandoffRelativeAge(h.UpdatedAt)
	if pr := st.handoffPRLabel(h); pr != "" {
		return fmt.Sprintf("%s (%s, %s)", key, age, pr)
	}
	return fmt.Sprintf("%s (%s)", key, age)
}

// formatOtherHandoffLine previews another slot's goal after its attribution, so the
// goal is never read as the caller's own (#196).
func (st *State) formatOtherHandoffLine(key string, h *Handoff) string {
	line := "other handoffs: " + st.handoffAttribution(key, h)
	if goal := cleanTaskText(h.Goal); goal != "" {
		line += ": " + goal
	}
	return line
}

func writePickupWorktrees(b *strings.Builder, st *State) {
	if st == nil || len(st.Git.Worktrees) == 0 {
		return
	}
	fmt.Fprintf(b, "Worktrees: %d\n", len(st.Git.Worktrees))
	statuses := make([]string, len(st.Git.Worktrees))
	var staleAges []string
	seenAges := make(map[string]bool)
	for i, wt := range st.Git.Worktrees {
		status, age := st.worktreePRStatusAndAge(wt)
		statuses[i] = status
		if age != "" && !seenAges[age] {
			seenAges[age] = true
			staleAges = append(staleAges, age)
		}
	}
	if len(staleAges) > 0 {
		fmt.Fprintf(b, "  labels from forge cache synced %s ago; run ateam state pickup\n", strings.Join(staleAges, " / "))
	}
	for i, wt := range st.Git.Worktrees {
		branch := strings.TrimSpace(wt.Branch)
		if branch == "" || branch == "HEAD" {
			branch = "detached"
		}
		dirtyStr := "unknown"
		if wt.Dirty != nil {
			dirtyStr = fmt.Sprintf("%v", *wt.Dirty)
		} else if wt.Branch != "" && wt.Branch == st.Git.Branch && wt.Head != "" && SameCommitSHA(wt.Head, st.Git.HeadSHA) {
			dirtyStr = fmt.Sprintf("%v", st.Git.Dirty)
		}
		if remove, _ := st.PruneVerdict(wt, st.CurrentAgent, "", false); remove {
			statuses[i] += ", prune candidate"
		}
		if owner := worktreeHostOwner(st, wt); owner != "" {
			statuses[i] += ", " + owner
		}
		aheadStr := fmt.Sprintf("ahead=%d", wt.AheadCount)
		if n := st.Git.DefaultBehindRemote; n > 0 && wt.Branch != "" && wt.Branch == strings.TrimPrefix(st.Git.DefaultRemoteRef, "origin/") {
			aheadStr += fmt.Sprintf(", behind=%d", n)
		}
		fmt.Fprintf(b, "  - %s (head=%s, dirty=%s, %s, %s)%s\n", branch, wt.Head, dirtyStr, aheadStr, statuses[i], st.worktreeReviewSuffix(wt))
		for _, line := range worktreeHandoffLines(st, wt) {
			fmt.Fprintf(b, "    handoff: %s\n", line)
		}
	}
}

// worktreeReviewSuffix is "; review record at <sha>, <verdict>, <agent> (<model>, <effort>)" for the cached record
// on the worktree's open PR, with ", stale" when the worktree head is not the reviewed commit, or "" (#295). It
// reads the cache only, so session-start stays inside the hook budget.
func (st *State) worktreeReviewSuffix(wt Worktree) string {
	branch := strings.TrimSpace(wt.Branch)
	if st == nil || branch == "" {
		return ""
	}
	branchPRs, _ := st.branchPRCardsForWorktree(wt)
	for _, c := range branchPRs {
		if c.Column == "done" || c.Review == nil {
			continue
		}
		r := c.Review
		verdict := r.Verdict
		if verdict == "" {
			verdict = "no verdict"
		}
		who := r.Agent
		if who == "" {
			who = "unnamed agent"
		}
		if r.Model != "" {
			who += " (" + r.Model
			if r.Effort != "" {
				who += ", " + r.Effort
			}
			who += ")"
		}
		line := fmt.Sprintf("; review record at %s, %s, %s", r.SHA, verdict, who)
		if !SameCommitSHA(wt.Head, r.SHA) {
			line += ", stale"
		}
		return line
	}
	return ""
}

// worktreeHostOwner names who works in a worktree whose branch carries no agent prefix, as on a
// branch a host created (T3 Code's t3/<topic>, #296): the newest handoff for the branch, else the
// worktree's writer lease, else "owner unknown". It returns "" for a prefixed, default, or detached branch.
func worktreeHostOwner(st *State, wt Worktree) string {
	branch := strings.TrimSpace(wt.Branch)
	if branch == "" || branch == "HEAD" || branch == "detached" || st.isDefaultBranch(branch) ||
		branch == strings.TrimPrefix(st.Git.DefaultRemoteRef, "origin/") || inferAgentFromBranch(branch) != "" {
		return ""
	}
	var newest *Handoff
	consider := func(h *Handoff) {
		if h != nil && normalizeAgentKey(h.Agent) != "" && strings.TrimSpace(h.Branch) == branch &&
			(newest == nil || h.UpdatedAt.After(newest.UpdatedAt)) {
			newest = h
		}
	}
	for _, h := range st.Handoffs {
		consider(h)
	}
	// Read every slot the worktree holds, not the display set that drops slots st also holds:
	// the worktree's copy of a shared slot may be the newer one (PR #297 review).
	slots, _ := readWorktreeHandoffSlots(&State{Git: st.Git}, wt)
	for _, h := range slots {
		consider(h)
	}
	if newest != nil {
		return "owner " + normalizeAgentKey(newest.Agent)
	}
	if lease, _ := ReadWriterLease(wt.Path); lease != nil && normalizeAgentKey(lease.Agent) != "" {
		return "owner " + normalizeAgentKey(lease.Agent)
	}
	return "owner unknown"
}

// worktreeHandoffLines reads the handoffs a linked worktree recorded in its own
// .ateam/state.json, which pickup from another checkout cannot otherwise see (#136).
// Slots already in st are skipped, so the current checkout is not listed twice.
// A missing or unreadable worktree state is silent.
func worktreeHandoffLines(st *State, wt Worktree) []string {
	slots := worktreeHandoffSlots(st, wt)
	keys := make([]string, 0, len(slots))
	for key := range slots {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		h := slots[key]
		// Judge staleness with this state's PR cards and session at this worktree's own branch
		// and head, not the worktree's saved flag alone: its cache may predate its PR closing.
		// A detached worktree's head is not findable by branch name, so pass it directly.
		suffix := ""
		if len(st.handoffStaleReasonsAt(h, strings.TrimSpace(h.Branch), strings.TrimSpace(wt.Head))) > 0 {
			suffix = ", stale"
		}
		lines = append(lines, fmt.Sprintf("%s (%s, %s%s)", cleanTaskText(h.Goal), key, formatHandoffRelativeAge(h.UpdatedAt), suffix))
	}
	return lines
}

// worktreeHandoffSlots returns the slots a linked worktree recorded for its own branch
// that st does not already hold. A missing or unreadable worktree state yields none.
func worktreeHandoffSlots(st *State, wt Worktree) map[string]*Handoff {
	slots, _ := readWorktreeHandoffSlots(st, wt)
	return slots
}

// readWorktreeHandoffSlots is worktreeHandoffSlots for a deletion guard: a missing cache
// yields none, but an unreadable or malformed one is an error, so prune keeps the worktree (#263).
func readWorktreeHandoffSlots(st *State, wt Worktree) (map[string]*Handoff, error) {
	path := strings.TrimSpace(wt.Path)
	// A branch is checked out in at most one worktree, so this one is the current checkout.
	if path == "" || (wt.Branch != "" && wt.Branch == st.Git.Branch) {
		return nil, nil
	}
	data, err := os.ReadFile(CacheFilePath(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var wtState struct {
		Handoffs    map[string]*Handoff `json:"handoffs"`
		LastHandoff *Handoff            `json:"last_handoff"`
	}
	if err := json.Unmarshal(data, &wtState); err != nil {
		return nil, err
	}
	slots := wtState.Handoffs
	if len(slots) == 0 && wtState.LastHandoff != nil {
		slots = map[string]*Handoff{HandoffSlotKey(wtState.LastHandoff.Agent, wtState.LastHandoff.Branch): wtState.LastHandoff}
	}
	// A detached worktree is listed with branch "" but its handoffs are recorded on "HEAD".
	wtBranch := strings.TrimSpace(wt.Branch)
	detached := wtBranch == "" || wtBranch == "HEAD"
	own := make(map[string]*Handoff, len(slots))
	for key, h := range slots {
		if h == nil || st.Handoffs[key] != nil {
			continue
		}
		hBranch := strings.TrimSpace(h.Branch)
		if (detached && hBranch != "" && hBranch != "HEAD") || (!detached && hBranch != wtBranch) {
			continue
		}
		own[key] = h
	}
	return own, nil
}

// ReadHandoff returns one slot's five fields without writing the state cache, touching the writer
// lease, changing the persisted agent or session, or calling a forge (#196). It reads this
// checkout's cache, then each linked worktree's cache; this checkout wins a duplicate slot.
// A stale slot prints under a STALE banner; a missing slot is an error listing the slots that exist.
func ReadHandoff(root, slot string) (string, error) {
	agent, branch := splitHandoffSlotKey(slot)
	if agent == "" || branch == "" {
		return "", fmt.Errorf("slot %q: want <agent>@<branch>", slot)
	}
	key := agent + "@" + branch
	st, err := Load(root)
	if err != nil {
		return "", err
	}
	// Find linked worktrees with git rather than the cached list, which misses any worktree created since this
	// checkout's last refresh, or all of them when it has no cache (#196). `git worktree list` only reads.
	if live := parseWorktrees(runGitOutput(context.Background(), root, "worktree", "list", "--porcelain")); len(live) > 0 {
		st.Git.Worktrees = live
	}
	// Judge staleness at live heads, in memory only. The caller's session falls back to env and lease in
	// effectiveSessionID, so a reader shares the same-session exemption only with its own slots.
	st.reconcileLiveBranchHeads(root)

	slots := make(map[string]*Handoff, len(st.Handoffs))
	for k, h := range st.Handoffs {
		if h != nil {
			slots[k] = h
		}
	}
	if len(slots) == 0 && st.LastHandoff != nil {
		slots[HandoffSlotKey(st.LastHandoff.Agent, st.LastHandoff.Branch)] = st.LastHandoff
	}
	wtHeads := make(map[string]string)
	for _, wt := range st.Git.Worktrees {
		for k, h := range worktreeHandoffSlots(st, wt) {
			if slots[k] == nil {
				slots[k] = h
				wtHeads[k] = strings.TrimSpace(wt.Head)
			}
		}
	}

	h := slots[key]
	if h == nil {
		keys := make([]string, 0, len(slots))
		for k := range slots {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		existing := "none"
		if len(keys) > 0 {
			existing = strings.Join(keys, ", ")
		}
		return "", fmt.Errorf("no handoff for %s (pickup prunes stale slots); existing slots: %s", key, existing)
	}
	var reasons []string
	if head, ok := wtHeads[key]; ok {
		reasons = st.handoffStaleReasonsAt(h, strings.TrimSpace(h.Branch), head)
	} else {
		reasons = st.HandoffStaleReasonsFor(key, h)
	}
	var b strings.Builder
	if len(reasons) > 0 {
		fmt.Fprintf(&b, "STALE — %s\n", strings.Join(reasons, "; "))
	}
	fmt.Fprintf(&b, "Handoff %s:\n%s", st.handoffAttribution(key, h), FormatFiveFieldPrompt(*h))
	return b.String(), nil
}
