package hook

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
func TestProbeAppendsNothing(t *testing.T) {
	dir := t.TempDir()
	if _, err := Probe(dir, "session-start"); err != nil {
		t.Fatal(err)
	}
	if _, err := Probe(dir, "turn-end"); err != nil {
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
