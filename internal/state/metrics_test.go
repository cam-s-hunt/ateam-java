package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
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
		// The first prompt comes 10 minutes after session-start: that idle gap anchors no turn.
		{Ts: base.Add(10 * time.Minute), Event: MetricsTurnStart, Session: "s-1"},
		{Ts: base.Add(11*time.Minute + 30*time.Second), Event: MetricsTurnEnd, Session: "s-1", Agent: "claude", Branch: "claude/alpha", SHA: "abc"},
		// A second turn 30 minutes later: the inter-turn gap belongs to no turn either.
		{Ts: base.Add(41 * time.Minute), Event: MetricsTurnStart, Session: "s-1"},
		{Ts: base.Add(42 * time.Minute), Event: MetricsTurnEnd, Session: "s-1"},
		// An interrupted turn: a start with no end adds no duration and counts no turn.
		{Ts: base.Add(60 * time.Minute), Event: MetricsTurnStart, Session: "s-1"},
		{Ts: base, Event: MetricsHandoff, Session: "s-1", Agent: "claude"},
		{Ts: base, Event: MetricsTurnEnd, Session: "s-2"},                          // no paired start: counted, no duration
		{Ts: base, Event: MetricsApproval, Change: "alpha", Approver: "Ann Owner"}, // board: no session key
	}
	rollup := RollupMetrics(events)
	if len(rollup.Sessions) != 2 {
		t.Fatalf("sessions = %+v, want s-1 then s-2 in first-seen order", rollup.Sessions)
	}
	// Timing oracle, computed independently of the rollup: 90 s + 60 s of turn time.
	wantDuration := int64(90000 + 60000)
	if s := rollup.Sessions[0]; s.Session != "s-1" || s.Turns != 2 || s.DurationMS != wantDuration || s.Handoffs != 1 ||
		s.Agent != "claude" || s.Branch != "claude/alpha" || s.SHA != "abc" {
		t.Errorf("s-1 rollup = %+v, want 2 turns of %d ms total, 1 handoff, and the session identities", s, wantDuration)
	}
	if s := rollup.Sessions[1]; s.Session != "s-2" || s.Turns != 1 || s.DurationMS != 0 {
		t.Errorf("s-2 rollup = %+v, want one turn and no duration without a paired start", s)
	}
	if tot := rollup.Totals; tot.Sessions != 2 || tot.Turns != 3 || tot.Approvals != 1 || tot.Handoffs != 1 || tot.DurationMS != wantDuration {
		t.Errorf("totals = %+v, want %d ms across 3 turns", tot, wantDuration)
	}
}

// spec: harness / Stats rollup command
func TestRollupMetricsNewerStartSupersedesInterruptedTurn(t *testing.T) {
	// Hooks run serially per session: a start that never sees its end is an abandoned turn a new
	// start supersedes, so only the paired end bounds the completed turn — 3 s, not the 22 s a FIFO
	// pairing would charge against the interrupted start.
	base := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	events := []MetricsEvent{
		{Ts: base.Add(time.Second), Event: MetricsTurnStart, Session: "s-1"}, // interrupted: hook died mid-turn
		{Ts: base.Add(20 * time.Second), Event: MetricsTurnStart, Session: "s-1"},
		{Ts: base.Add(23 * time.Second), Event: MetricsTurnEnd, Session: "s-1"}, // pairs with the newest start: 3 s
		{Ts: base.Add(30 * time.Second), Event: MetricsTurnStart, Session: "s-1"},
		{Ts: base.Add(45 * time.Second), Event: MetricsTurnEnd, Session: "s-1"}, // 15 s
	}
	rollup := RollupMetrics(events)
	if s := rollup.Sessions[0]; s.Turns != 2 || s.DurationMS != 18000 {
		t.Errorf("s-1 rollup = %+v, want 2 completed turns of 18000 ms total (3 s + 15 s); the interrupted start contributes nothing", s)
	}
	if tot := rollup.Totals; tot.Turns != 2 || tot.DurationMS != 18000 {
		t.Errorf("totals = %+v, want 2 turns of 18000 ms", tot)
	}
}

// spec: harness / Stats rollup command
func TestRollupMetricsSessionStartAnchorsNoDuration(t *testing.T) {
	base := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	rollup := RollupMetrics([]MetricsEvent{
		{Ts: base, Event: MetricsSessionStart, Session: "s-1"},
		{Ts: base.Add(time.Hour), Event: MetricsTurnEnd, Session: "s-1"},
	})
	if s := rollup.Sessions[0]; s.Turns != 1 || s.DurationMS != 0 {
		t.Errorf("rollup = %+v, want the hour after session-start excluded: only turn-start pairs a duration", s)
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

// spec: harness / Local engagement cost-accounting events
func TestMetricsSessionPathContainsUnsafeSessionIDs(t *testing.T) {
	root := t.TempDir()
	unsafe := []string{
		"../../escape",
		"a/b",
		"./x/../y",
		"..",
		".",
		"unkeyed-somehost",
		strings.Repeat("s", metricsNameLimit+1),
		"evil\x00name",
	}
	for _, sess := range unsafe {
		path := MetricsSessionPath(root, sess)
		rel, err := filepath.Rel(MetricsDir(root), path)
		if err != nil || rel != filepath.Base(rel) || rel == "" {
			t.Fatalf("session %q maps to %q, which is not one contained component under metrics/", sess, path)
		}
		if err := AppendEvent(root, MetricsEvent{Event: MetricsTurnEnd, Session: sess}); err != nil {
			t.Fatalf("append for session %q = %v, want it contained and written", sess, err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("mapped log for session %q missing: %v", sess, err)
		}
	}
	events, err := ReadEvents(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != len(unsafe) {
		t.Fatalf("events = %d, want %d: an unsafe session id lost or merged an event", len(events), len(unsafe))
	}
	got := map[string]bool{}
	for _, ev := range events {
		got[ev.Session] = true
	}
	for _, sess := range unsafe {
		if !got[sess] {
			t.Errorf("the original session id %q did not survive into the event log", sess)
		}
	}
}

// spec: harness / Local engagement cost-accounting events
func TestAppendEventRefusesNonRegularLogFile(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.jsonl")
	if err := os.WriteFile(outside, []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(MetricsDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, MetricsSessionPath(root, "s-1")); err != nil {
		t.Fatal(err)
	}
	if err := AppendEvent(root, MetricsEvent{Event: MetricsTurnEnd, Session: "s-1"}); err == nil {
		t.Error("append through a symlinked metrics log succeeded; want refusal")
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "keep me\n" {
		t.Errorf("outside file = %q, %v; want it untouched", data, err)
	}
	if err := os.MkdirAll(MetricsSessionPath(root, "s-2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := AppendEvent(root, MetricsEvent{Event: MetricsTurnEnd, Session: "s-2"}); err == nil {
		t.Error("append onto a directory metrics log succeeded; want refusal")
	}
}

// spec: harness / Local engagement cost-accounting events
func TestAppendEventRefusesInCheckoutLeafSymlink(t *testing.T) {
	// The same rule from both sides: the reader skips a symlink leaf, so the append must refuse it too.
	// An in-checkout link to a real file would otherwise take events where stats never looks, and a
	// dangling link would create its target.
	cases := []struct {
		name     string
		dangling bool
	}{
		{name: "link to a file in the checkout"},
		{name: "dangling link", dangling: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			sink := filepath.Join(root, "sink.jsonl")
			if !tc.dangling {
				if err := os.WriteFile(sink, []byte("keep me\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.MkdirAll(MetricsDir(root), 0o755); err != nil {
				t.Fatal(err)
			}
			rel, err := filepath.Rel(MetricsDir(root), sink)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(rel, MetricsSessionPath(root, "s-1")); err != nil {
				t.Fatal(err)
			}
			if err := AppendEvent(root, MetricsEvent{Event: MetricsTurnEnd, Session: "s-1"}); err == nil {
				t.Error("append through an in-checkout leaf symlink succeeded; want refusal")
			}
			if !tc.dangling {
				if data, err := os.ReadFile(sink); err != nil || string(data) != "keep me\n" {
					t.Errorf("sink = %q, %v; want it untouched", data, err)
				}
			} else if _, err := os.Lstat(sink); !os.IsNotExist(err) {
				t.Errorf("lstat of the dangling target: %v; want it never created", err)
			}
			events, err := ReadEvents(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(events) != 0 {
				t.Errorf("events = %+v, want none: the linked leaf is invisible to both sides", events)
			}
		})
	}
}

// spec: harness / Local engagement cost-accounting events
func TestMetricsDirectorySymlinkedOutOfTheCheckoutIsRefused(t *testing.T) {
	ghost := `{"ts":"2026-01-01T00:00:00Z","event":"session-start","session":"s-ghost"}` + "\n"
	cases := []struct {
		name string
		// plant symlinks <root>/metrics to a metrics directory outside the checkout and returns that
		// directory, so the test can confirm nothing on either side of the link ever reaches it.
		plant func(t *testing.T, root string) string
	}{
		{
			name: "absolute symlink",
			plant: func(t *testing.T, root string) string {
				out := filepath.Join(t.TempDir(), "metrics")
				if err := os.MkdirAll(out, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(out, filepath.Join(root, "metrics")); err != nil {
					t.Fatal(err)
				}
				return out
			},
		},
		{
			name: "relative symlink walking out",
			plant: func(t *testing.T, root string) string {
				out := filepath.Join(filepath.Dir(root), "outside-metrics")
				if err := os.MkdirAll(out, 0o755); err != nil {
					t.Fatal(err)
				}
				rel, err := filepath.Rel(root, out)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(rel, filepath.Join(root, "metrics")); err != nil {
					t.Fatal(err)
				}
				return out
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			out := tc.plant(t, root)
			if err := os.WriteFile(filepath.Join(out, "s-ghost.jsonl"), []byte(ghost), 0o644); err != nil {
				t.Fatal(err)
			}
			// The writer refuses the link instead of writing through it into the outside directory.
			if err := AppendEvent(root, MetricsEvent{Event: MetricsTurnEnd, Session: "s-1"}); err == nil {
				t.Error("append succeeded through a symlinked metrics directory; want refusal")
			}
			if data, err := os.ReadFile(filepath.Join(out, "s-1.jsonl")); err == nil {
				t.Errorf("the linked-outside metrics directory received a log: %s", data)
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}
			// The reader refuses the link instead of reading the ghost log that lives outside.
			events, err := ReadEvents(root)
			if err == nil {
				t.Errorf("ReadEvents followed a symlinked metrics directory and returned %+v; want refusal", events)
			}
			if events != nil {
				t.Errorf("events = %+v, want none from outside the checkout", events)
			}
		})
	}
}

// spec: harness / Local engagement cost-accounting events
func TestAppendEventDelimitsTornTailSoNextEventSurvives(t *testing.T) {
	root := t.TempDir()
	if err := AppendEvent(root, MetricsEvent{Event: MetricsSessionStart, Session: "s-1"}); err != nil {
		t.Fatal(err)
	}
	// A crash mid-write leaves a fragment with no trailing newline.
	f, err := os.OpenFile(MetricsSessionPath(root, "s-1"), os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"event": "turn-e`); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := AppendEvent(root, MetricsEvent{Event: MetricsTurnEnd, Session: "s-1"}); err != nil {
		t.Fatal(err)
	}
	events, err := ReadEvents(root)
	if err != nil {
		t.Fatalf("ReadEvents over a delimited torn tail = %v, want no error", err)
	}
	if len(events) != 2 || events[0].Event != MetricsSessionStart || events[1].Event != MetricsTurnEnd {
		t.Fatalf("events = %+v, want the session-start and the event appended after the torn fragment", events)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestAppendEventSkipsWhenStateLockHeldPastBudget(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".ateam"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(root, ".ateam", "state.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	done := make(chan struct{})
	// The holder releases on an independent watchdog: 300ms after the hold it unlocks even if the append
	// never returned, so a regression back to a blocking lock fails the timing assertion below instead of
	// hanging the test until the package timeout. The close after the append returns ends the hold
	// promptly on the healthy path, exactly when it should.
	go func() {
		defer close(done)
		select {
		case <-release:
		case <-time.After(300 * time.Millisecond):
		}
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}()
	start := time.Now()
	err = appendEventBounded(root, MetricsEvent{Event: MetricsTurnEnd, Session: "s-1"}, 20*time.Millisecond)
	elapsed := time.Since(start)
	close(release)
	<-done // the holder's unlock has landed before the retry loop starts
	if !errors.Is(err, ErrMetricsLockBusy) {
		t.Fatalf("append while the state lock is held = %v, want ErrMetricsLockBusy", err)
	}
	if elapsed > 250*time.Millisecond {
		t.Errorf("bounded append waited %v; want it to return well before the 300ms watchdog would release the holder", elapsed)
	}
	var appended error
	deadline := time.Now().Add(2 * time.Second)
	for {
		appended = AppendEvent(root, MetricsEvent{Event: MetricsTurnEnd, Session: "s-1"})
		if appended == nil || !errors.Is(appended, ErrMetricsLockBusy) || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if appended != nil {
		t.Fatalf("append after the lock was released = %v", appended)
	}
	if events, err := ReadEvents(root); err != nil || len(events) != 1 {
		t.Fatalf("events = %+v, %v; want the one appended after release", events, err)
	}
}

// spec: harness / Stats rollup command
func TestReadEventsEnumeratesLiteralDirectoryAndSkipsNonLogs(t *testing.T) {
	// A checkout path carrying glob metacharacters: Glob here matches nothing, literal enumeration finds the log.
	root := filepath.Join(t.TempDir(), "client[west]")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := AppendEvent(root, MetricsEvent{Event: MetricsTurnEnd, Session: "s-1"}); err != nil {
		t.Fatal(err)
	}
	// Decoys that must never be read: a non-log file, a directory, and a symlink whose target holds an event.
	if err := os.WriteFile(filepath.Join(MetricsDir(root), "notes.txt"), []byte("not a log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(MetricsDir(root), "inner.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	ghost := filepath.Join(t.TempDir(), "ghost.jsonl")
	if err := os.WriteFile(ghost, []byte(`{"ts":"2026-01-01T00:00:00Z","event":"ghost"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(ghost, filepath.Join(MetricsDir(root), "link.jsonl")); err != nil {
		t.Fatal(err)
	}
	events, err := ReadEvents(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Session != "s-1" || events[0].Event != MetricsTurnEnd {
		t.Fatalf("events = %+v, want only the real log under the bracketed checkout path", events)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestAppendEventRefusesLeafSwappedToSymlinkBetweenClassificationAndOpen(t *testing.T) {
	root := t.TempDir()
	sink := filepath.Join(root, "sink.jsonl")
	if err := os.WriteFile(sink, []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(MetricsDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	leaf := MetricsSessionPath(root, "s-x")
	if err := os.WriteFile(leaf, []byte(`{"ts":"2026-01-01T00:00:00Z","event":"turn-end","session":"s-x"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Interleave the swap into the append's own open: the leaf is a regular file when the directory is
	// opened and a symlink to a real file by the time the leaf is opened, the window a static fixture misses.
	restore := metricsLeafOpen
	metricsLeafOpen = func(dirfd int, name string, flags int, perm uint32) (int, error) {
		if err := os.Remove(leaf); err != nil {
			t.Error(err)
		}
		if err := os.Symlink(sink, leaf); err != nil {
			t.Error(err)
		}
		return restore(dirfd, name, flags, perm)
	}
	defer func() { metricsLeafOpen = restore }()

	if err := AppendEvent(root, MetricsEvent{Event: MetricsTurnEnd, Session: "s-x"}); err == nil {
		t.Error("append to a leaf swapped to a symlink before open succeeded; want refusal")
	}
	if data, err := os.ReadFile(sink); err != nil || string(data) != "keep me\n" {
		t.Errorf("sink = %q, %v; want it untouched — the event must not ride the leaf's link", data, err)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestAppendEventDoesNotCreateThroughDanglingLeafSwappedInBeforeOpen(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(MetricsDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	leaf := MetricsSessionPath(root, "s-x")
	if err := os.WriteFile(leaf, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "never-created.jsonl")

	restore := metricsLeafOpen
	metricsLeafOpen = func(dirfd int, name string, flags int, perm uint32) (int, error) {
		if err := os.Remove(leaf); err != nil {
			t.Error(err)
		}
		if err := os.Symlink("../never-created.jsonl", leaf); err != nil {
			t.Error(err)
		}
		return restore(dirfd, name, flags, perm)
	}
	defer func() { metricsLeafOpen = restore }()

	if err := AppendEvent(root, MetricsEvent{Event: MetricsTurnEnd, Session: "s-x"}); err == nil {
		t.Error("append to a leaf dangling before open succeeded; want refusal")
	}
	if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("lstat of the dangling link target: %v; want it never created through the link", err)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestReadEventsSkipsLeafSwappedToSymlinkBetweenEnumerationAndOpen(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(MetricsDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	leafA := MetricsSessionPath(root, "s-1")
	leafB := MetricsSessionPath(root, "s-2")
	if err := os.WriteFile(leafA, []byte(`{"ts":"2026-01-01T00:00:00Z","event":"turn-end","session":"s-1"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(leafB, []byte(`{"ts":"2026-01-01T00:00:01Z","event":"turn-end","session":"s-2"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rogue := filepath.Join(root, "rogue.jsonl")
	if err := os.WriteFile(rogue, []byte(`{"ts":"2026-01-02T00:00:00Z","event":"turn-end","session":"s-rogue"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Interleave the swap into the read's own open: s-2's leaf is regular at enumeration and a link to
	// the rogue file by the time it is opened, so stats must skip it rather than read the target.
	restore := metricsLeafOpen
	metricsLeafOpen = func(dirfd int, name string, flags int, perm uint32) (int, error) {
		if name == filepath.Base(leafB) {
			if err := os.Remove(leafB); err != nil {
				t.Error(err)
			}
			if err := os.Symlink(rogue, leafB); err != nil {
				t.Error(err)
			}
		}
		return restore(dirfd, name, flags, perm)
	}
	defer func() { metricsLeafOpen = restore }()

	events, err := ReadEvents(root)
	if err != nil {
		t.Fatalf("a leaf swapped to a link before open must skip, not fail, the read: %v", err)
	}
	if len(events) != 1 || events[0].Session != "s-1" {
		t.Fatalf("events = %+v; want only the untouched s-1 log — stats must never read through a symlink leaf swapped in after enumeration", events)
	}
}
