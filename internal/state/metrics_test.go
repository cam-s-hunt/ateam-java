package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// spec: harness / Local engagement cost-accounting events
func TestAppendEventAddsOneJSONLinePerCall(t *testing.T) {
	root := t.TempDir()
	if err := AppendEvent(root, MetricsEvent{Event: MetricsSessionStart, Session: "s-1", Agent: "claude",
		Branch: "claude/alpha", SHA: "abc123"}); err != nil {
		t.Fatal(err)
	}
	if err := AppendEvent(root, MetricsEvent{Event: MetricsTurnEnd, Session: "s-1", Issue: 42}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(MetricsSessionPath(root, "s-1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".ateam", "metrics.jsonl")); !os.IsNotExist(err) {
		t.Errorf("events went to the old ignored .ateam/metrics.jsonl instead of the tracked metrics/ directory: %v", err)
	}
	if got := strings.TrimSpace(string(data)); strings.Count(got, "\n") != 1 {
		t.Fatalf("log is not one JSON line per event: %q", data)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	var ev MetricsEvent
	if err := json.Unmarshal([]byte(lines[0]), &ev); err != nil {
		t.Fatal(err)
	}
	if ev.Event != MetricsSessionStart || ev.Session != "s-1" || ev.Agent != "claude" || ev.Issue != 0 || ev.Ts.IsZero() {
		t.Errorf("first event = %+v, want a session-start for s-1 with a timestamp", ev)
	}
	// The event carries identities only: no prompt text, token counts or currency fields.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(lines[0]), &fields); err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{"ts": true, "event": true, "session": true, "agent": true, "branch": true,
		"sha": true, "mode": true, "issue": true, "change": true, "approver": true}
	for k := range fields {
		if !allowed[k] {
			t.Errorf("event carries unexpected field %q", k)
		}
	}
}

// spec: harness / Local engagement cost-accounting events
func TestReadEventsMissingDirIsEmpty(t *testing.T) {
	root := t.TempDir()
	events, err := ReadEvents(root)
	if err != nil || events != nil {
		t.Fatalf("ReadEvents on a missing metrics directory = %v, %v; want nil, nil", events, err)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestAppendEventSessionlessGoesToUnkeyedBucket(t *testing.T) {
	root := t.TempDir()
	if err := AppendEvent(root, MetricsEvent{Event: MetricsApproval, Change: "alpha", Approver: "Ann Owner"}); err != nil {
		t.Fatal(err)
	}
	unkeyed := MetricsUnkeyedPath(root)
	host, err := os.Hostname()
	if err != nil || host == "" {
		t.Fatalf("os.Hostname() = %q, %v", host, err)
	}
	if !strings.Contains(filepath.Base(unkeyed), "unkeyed-") || !strings.HasSuffix(unkeyed, ".jsonl") {
		t.Fatalf("unkeyed bucket path = %q, want metrics/unkeyed-<hostname>.jsonl", unkeyed)
	}
	data, err := os.ReadFile(unkeyed)
	if err != nil {
		t.Fatal(err)
	}
	events, err := ReadEvents(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Session != "" || events[0].Change != "alpha" {
		t.Fatalf("events = %+v, want the one sessionless approval", events)
	}
	if strings.TrimSpace(string(data)) == "" {
		t.Error("unkeyed bucket file is empty")
	}
}

// spec: harness / Local engagement cost-accounting events
func TestReadEventsMergeSortsAcrossSessionFiles(t *testing.T) {
	root := t.TempDir()
	base := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	// Append in an order that differs from timestamp order, across two session files.
	for _, ev := range []MetricsEvent{
		{Ts: base, Event: MetricsSessionStart, Session: "s-b"},
		{Ts: base.Add(time.Hour), Event: MetricsTurnEnd, Session: "s-a"},
		{Ts: base.Add(2 * time.Hour), Event: MetricsTurnEnd, Session: "s-b"},
		{Ts: base.Add(30 * time.Minute), Event: MetricsHandoff, Session: "s-a"},
	} {
		if err := AppendEvent(root, ev); err != nil {
			t.Fatal(err)
		}
	}
	events, err := ReadEvents(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 4 {
		t.Fatalf("events = %d, want 4 across two session files", len(events))
	}
	for i := 1; i < len(events); i++ {
		if events[i-1].Ts.After(events[i].Ts) {
			t.Fatalf("events not merge-sorted by timestamp: %v then %v", events[i-1].Ts, events[i].Ts)
		}
	}
	if events[0].Session != "s-b" || events[1].Session != "s-a" || events[2].Session != "s-a" || events[3].Session != "s-b" {
		t.Errorf("sessions in timestamp order = %v, %v, %v, %v; want s-b, s-a, s-a, s-b",
			events[0].Session, events[1].Session, events[2].Session, events[3].Session)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestReadEventsSkipsCorruptLines(t *testing.T) {
	root := t.TempDir()
	if err := AppendEvent(root, MetricsEvent{Event: MetricsSessionStart, Session: "s-1"}); err != nil {
		t.Fatal(err)
	}
	// Append a torn tail line the way a crash mid-write would leave it.
	f, err := os.OpenFile(MetricsSessionPath(root, "s-1"), os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("{\"event\": \"turn-e\n\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	events, err := ReadEvents(root)
	if err != nil {
		t.Fatalf("ReadEvents with a corrupt trailing line = %v, want no error", err)
	}
	if len(events) != 1 || events[0].Event != MetricsSessionStart {
		t.Fatalf("events = %+v, want the one good line only", events)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestAppendEventSerializesConcurrentWriters(t *testing.T) {
	root := t.TempDir()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 4; j++ {
				if err := AppendEvent(root, MetricsEvent{Event: MetricsTurnEnd, Session: "s-concurrent"}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	events, err := ReadEvents(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 32 {
		t.Fatalf("events = %d, want 32: concurrent appends lost or torn a line", len(events))
	}
}

// spec: harness / Local engagement cost-accounting events
func TestMetricsOffRoundTripsThroughState(t *testing.T) {
	root := t.TempDir()
	if _, err := Update(root, func(cur *State) error {
		cur.MetricsOff = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !st.MetricsOff {
		t.Error("MetricsOff did not survive Save/Load")
	}
	if _, err := Update(root, func(cur *State) error {
		cur.MetricsOff = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st, err = Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if st.MetricsOff {
		t.Error("MetricsOff stuck on after being cleared")
	}
	// The flag lives in existing state and marshals away when off, so default state files stay unchanged.
	data, err := os.ReadFile(filepath.Join(root, ".ateam", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "metrics_off") {
		t.Errorf("state.json carries metrics_off while recording is on: %s", data)
	}
}

// spec: harness / Stats rollup command
func TestRollupMetricsGroupsPerSession(t *testing.T) {
	base := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	events := []MetricsEvent{
		{Ts: base, Event: MetricsSessionStart, Session: "s-1", Agent: "claude", Branch: "claude/alpha", SHA: "abc"},
		{Ts: base.Add(90 * time.Second), Event: MetricsTurnEnd, Session: "s-1", Agent: "claude", Branch: "claude/alpha", SHA: "abc"},
		{Ts: base, Event: MetricsHandoff, Session: "s-1", Agent: "claude"},
		{Ts: base, Event: MetricsTurnEnd, Session: "s-2"},                          // no paired start: counted, no duration
		{Ts: base, Event: MetricsApproval, Change: "alpha", Approver: "Ann Owner"}, // board: no session key
	}
	rollup := RollupMetrics(events)
	if len(rollup.Sessions) != 2 {
		t.Fatalf("sessions = %+v, want s-1 then s-2 in first-seen order", rollup.Sessions)
	}
	if s := rollup.Sessions[0]; s.Session != "s-1" || s.Turns != 1 || s.DurationMS != 90000 || s.Handoffs != 1 ||
		s.Agent != "claude" || s.Branch != "claude/alpha" || s.SHA != "abc" {
		t.Errorf("s-1 rollup = %+v", s)
	}
	if s := rollup.Sessions[1]; s.Session != "s-2" || s.Turns != 1 || s.DurationMS != 0 {
		t.Errorf("s-2 rollup = %+v, want one turn and no duration without a paired start", s)
	}
	if tot := rollup.Totals; tot.Sessions != 2 || tot.Turns != 2 || tot.Approvals != 1 || tot.Handoffs != 1 || tot.DurationMS != 90000 {
		t.Errorf("totals = %+v", tot)
	}
}

// spec: harness / Stats rollup command
func TestRollupMetricsEmptyIsNonNull(t *testing.T) {
	rollup := RollupMetrics(nil)
	if rollup.Sessions == nil || len(rollup.Sessions) != 0 {
		t.Errorf("sessions = %v, want an empty non-null array", rollup.Sessions)
	}
	if rollup.Totals != (Totals{}) {
		t.Errorf("totals = %+v, want zeros", rollup.Totals)
	}
}
