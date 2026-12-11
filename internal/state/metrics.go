package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Event names the engagement cost-accounting log distinguishes.
const (
	MetricsSessionStart = "session-start"
	MetricsTurnEnd      = "turn-end"
	MetricsApproval     = "approval"
	MetricsHandoff      = "handoff"
)

// MetricsPath is the append-only engagement cost-accounting log under the gitignored .ateam/ directory. It stays
// on the machine and is never committed.
func MetricsPath(root string) string {
	return filepath.Join(root, ".ateam", "metrics.jsonl")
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

// AppendEvent appends one event as a single JSON line to the metrics log, creating .ateam/ when missing. The
// append runs under the same state lock every other .ateam/ writer takes, so events serialize against the state
// file's rewrite and against other appends. Callers on the hook path drop the error: a failing append never
// changes a hook's output or exit status.
func AppendEvent(root string, ev MetricsEvent) error {
	return WithLock(root, func() error {
		return appendEventUnderLock(root, ev)
	})
}

func appendEventUnderLock(root string, ev MetricsEvent) error {
	if ev.Ts.IsZero() {
		ev.Ts = time.Now().UTC()
	}
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, ".ateam")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "metrics.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// ReadEvents returns the log's events in append order. A missing log is empty, not an error: the first event
// creates it. Lines that are not valid JSON or carry no event name are skipped rather than failing the read, so
// one torn line cannot hide the rest of the history.
func ReadEvents(root string) ([]MetricsEvent, error) {
	data, err := os.ReadFile(MetricsPath(root))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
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

// SessionRollup rolls one session's events up: turn counts, the duration of its paired session-start to turn-end
// turns, approvals and handoffs keyed to it, and the last-seen agent, branch and head commit.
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
	starts := map[string][]time.Time{} // pending session-starts, paired FIFO with each session's turn-ends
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
		case MetricsSessionStart:
			starts[sess] = append(starts[sess], ev.Ts)
		case MetricsTurnEnd:
			rollup.Totals.Turns++
			if sr != nil {
				sr.Turns++
			}
			if q := starts[sess]; len(q) > 0 {
				d := ev.Ts.Sub(q[0]).Milliseconds()
				rollup.Totals.DurationMS += d
				if sr != nil {
					sr.DurationMS += d
				}
				starts[sess] = q[1:]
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
