package hook

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/c360studio/ateam/internal/state"
)

// spec: harness / Local engagement cost-accounting events
func TestHookTurnBoundariesRecorded(t *testing.T) {
	dir := t.TempDir()
	if _, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"s-1"}`)); err != nil {
		t.Fatal(err)
	}
	events, err := state.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Event != state.MetricsSessionStart || events[0].Session != "s-1" {
		t.Fatalf("events after session-start = %+v, want one session-start for s-1", events)
	}
	if _, err := Handle(dir, "turn-end", strings.NewReader(`{"session_id":"s-1"}`)); err != nil {
		t.Fatal(err)
	}
	events, err = state.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[1].Event != state.MetricsTurnEnd || events[1].Session != "s-1" {
		t.Fatalf("events after turn-end = %+v, want a second turn-end for s-1", events)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestHookRecordsEveryTurnBoundary(t *testing.T) {
	dir := t.TempDir()
	steps := []struct{ event, payload string }{
		{"session-start", `{"session_id":"s-1"}`},
		{"before-prompt", `{"session_id":"s-1","prompt":"first"}`},
		{"turn-end", `{"session_id":"s-1"}`},
		{"before-prompt", `{"session_id":"s-1","prompt":"second"}`},
		{"turn-end", `{"session_id":"s-1"}`},
	}
	for _, s := range steps {
		if _, err := Handle(dir, s.event, strings.NewReader(s.payload)); err != nil {
			t.Fatalf("Handle %s: %v", s.event, err)
		}
	}
	events, err := state.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{state.MetricsSessionStart, state.MetricsTurnStart, state.MetricsTurnEnd,
		state.MetricsTurnStart, state.MetricsTurnEnd}
	if len(events) != len(want) {
		t.Fatalf("events = %+v, want %v", events, want)
	}
	for i, name := range want {
		if events[i].Event != name {
			t.Fatalf("events = %+v, want %v", events, want)
		}
		if events[i].Session != "s-1" {
			t.Errorf("event %d = %+v, want session s-1 keyed", i, events[i])
		}
	}
	// The rollup pairs each turn-start with its turn-end; the two turns exist even though the shared
	// timestamps of this fast fixture make their durations zero.
	rollup := state.RollupMetrics(events)
	if s := rollup.Sessions[0]; s.Turns != 2 {
		t.Errorf("s-1 rollup = %+v, want two turns from two prompt boundaries", s)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestPreCompactHandoffRecordedUnkeyed(t *testing.T) {
	dir := t.TempDir()
	// A truly sessionless run has no session identity in the environment either; clear every variable
	// ResolveEnvSessionID reads, or the checkpoint would key to the ambient session.
	for _, k := range []string{"ATEAM_SESSION_ID", "CLAUDE_SESSION_ID", "CLAUDE_CODE_SESSION_ID", "CODEX_SESSION_ID", "GEMINI_SESSION_ID", "ANTIGRAVITY_CONVERSATION_ID"} {
		t.Setenv(k, "")
	}
	if _, err := Handle(dir, "pre-compact", strings.NewReader(`{}`)); err != nil {
		t.Fatal(err)
	}
	events, err := state.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Event != state.MetricsHandoff || events[0].Session != "" {
		t.Fatalf("events = %+v, want one sessionless handoff for the checkpoint a sessionless run saved", events)
	}
	if _, err := os.Stat(state.MetricsUnkeyedPath(dir)); err != nil {
		t.Errorf("unkeyed bucket missing: %v", err)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestHookSessionStartStaysResponsiveWhileStateLockHeld(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".ateam"), 0o755); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(dir, ".ateam", "state.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	go func() {
		time.Sleep(400 * time.Millisecond)
		close(release) // releases the channel; the lock itself drops just after
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		_ = lock.Close()
	}()
	// A review-role session-start writes no writer lease, so the metrics append is the only state-lock
	// acquisition this path makes: it must skip the busy lock, not wait it out.
	t.Setenv("ATEAM_ROLE", "review")
	start := time.Now()
	if _, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"s-1"}`)); err != nil {
		t.Fatalf("session-start while the state lock is held = %v", err)
	}
	if elapsed := time.Since(start); elapsed >= 300*time.Millisecond {
		t.Errorf("session-start took %v while the lock was held for ~400ms; the bounded metrics append must not block hook output", elapsed)
	}
	<-release
	time.Sleep(50 * time.Millisecond) // let the holder's unlock land
	events, err := state.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Errorf("events = %+v, want the contended append skipped rather than the hook delayed", events)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestHookMetricsDisabledAppendsNothing(t *testing.T) {
	dir := t.TempDir()
	if _, err := state.Update(dir, func(cur *state.State) error {
		cur.MetricsOff = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"s-1"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := Handle(dir, "turn-end", strings.NewReader(`{"session_id":"s-1"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(state.MetricsDir(dir)); !os.IsNotExist(err) {
		t.Errorf("metrics directory created despite the off switch: %v", err)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestHookFailingAppendKeepsOutputAndExit(t *testing.T) {
	dir := t.TempDir()
	// Make the session log path unopenable for writing: every append fails with EISDIR.
	if err := os.MkdirAll(state.MetricsSessionPath(dir, "s-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"s-1"}`))
	if err != nil {
		t.Fatalf("session-start with a failing append = %v, want the hook to succeed anyway", err)
	}
	if out.AdditionalContext == "" && out.Decision == "" {
		t.Error("session-start returned no output with a failing append")
	}
	if _, err := Handle(dir, "turn-end", strings.NewReader(`{"session_id":"s-1"}`)); err != nil {
		t.Fatalf("turn-end with a failing append = %v, want the hook to succeed anyway", err)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestHookInCheckoutLeafSymlinkInvisibleToStats(t *testing.T) {
	dir := t.TempDir()
	// The same fixture as the state-side refusal test: an in-checkout leaf symlink at the session's log
	// path. The hook's append is refused — the error is dropped, the hook still succeeds — and the link
	// never carries events to where stats looks.
	sink := filepath.Join(dir, "sink.jsonl")
	if err := os.WriteFile(sink, []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(state.MetricsDir(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(state.MetricsDir(dir), sink)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(rel, state.MetricsSessionPath(dir, "s-1")); err != nil {
		t.Fatal(err)
	}
	if _, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"s-1"}`)); err != nil {
		t.Fatalf("session-start with a symlinked leaf = %v, want the hook to succeed anyway", err)
	}
	if data, err := os.ReadFile(sink); err != nil || string(data) != "keep me\n" {
		t.Errorf("sink = %q, %v; want it untouched", data, err)
	}
	events, err := state.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Errorf("events = %+v, want none: the refused append never reached stats through the link", events)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestProbeAppendsNothing(t *testing.T) {
	dir := t.TempDir()
	if _, err := Probe(dir, "session-start"); err != nil {
		t.Fatal(err)
	}
	if _, err := Probe(dir, "turn-end"); err != nil {
		t.Fatal(err)
	}
	// The sessionless handoff a doctor probe could fire for pre-compact records nothing either.
	if _, err := Probe(dir, "pre-compact"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(state.MetricsDir(dir)); !os.IsNotExist(err) {
		t.Errorf("doctor probe appended metrics events: %v", err)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestPreCompactHandoffRecorded(t *testing.T) {
	dir := t.TempDir()
	if _, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"s-1"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := Handle(dir, "pre-compact", strings.NewReader(`{"session_id":"s-1"}`)); err != nil {
		t.Fatal(err)
	}
	events, err := state.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[1].Event != state.MetricsHandoff || events[1].Session != "s-1" {
		t.Fatalf("events after pre-compact = %+v, want a handoff for s-1 after the session-start", events)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestHookEventCarriesTaskLeaseIssue(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".ateam"), 0o755); err != nil {
		t.Fatal(err)
	}
	lease := `{"id":"lease-1","issue":42,"holder":"claude","expires_at":"2999-01-01T00:00:00Z","source":"test"}`
	if err := os.WriteFile(filepath.Join(dir, ".ateam", "task-lease.json"), []byte(lease), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"s-1"}`)); err != nil {
		t.Fatal(err)
	}
	events, err := state.ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("events = %+v, want one session-start", events)
	}
	if events[0].Issue != 42 {
		t.Errorf("event issue = %d, want 42 from the task lease", events[0].Issue)
	}
}
