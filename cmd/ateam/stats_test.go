package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/c360studio/ateam/internal/state"
)

// spec: harness / Stats rollup command
func TestStatsHelpExitsZeroAndHasNoEffect(t *testing.T) {
	dir := t.TempDir()
	code, out := captureStdout(t, func() int { return runStats(dir, []string{"--help"}) })
	if code != 0 {
		t.Fatalf("runStats --help = %d, want 0", code)
	}
	if !strings.Contains(out, "ateam stats") {
		t.Errorf("stats --help usage does not name the command:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, ".ateam")); !os.IsNotExist(err) {
		t.Errorf("stats --help touched .ateam: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "metrics")); !os.IsNotExist(err) {
		t.Errorf("stats --help touched metrics/: %v", err)
	}
	code, _ = captureStdout(t, func() int { return runStats(dir, []string{"nope"}) })
	if code != 2 {
		t.Errorf("runStats nope = %d, want 2 for an unexpected argument", code)
	}
}

// spec: harness / Stats rollup command
func TestStatsNoLogPrintsEmptyRollup(t *testing.T) {
	dir := t.TempDir()
	code, out := captureStdout(t, func() int { return runStats(dir, nil) })
	if code != 0 {
		t.Fatalf("runStats in a repo with no log = %d, want 0", code)
	}
	if _, err := os.Stat(filepath.Join(dir, ".ateam")); !os.IsNotExist(err) {
		t.Errorf("stats wrote .ateam in a repo with no metrics: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "metrics")); !os.IsNotExist(err) {
		t.Errorf("stats wrote metrics/ in a repo with no metrics: %v", err)
	}
	var rollup struct {
		Sessions *[]any         `json:"sessions"`
		Totals   map[string]any `json:"totals"`
	}
	if err := json.Unmarshal([]byte(out), &rollup); err != nil {
		t.Fatalf("output is not one JSON object: %v\n%s", err, out)
	}
	if rollup.Sessions == nil {
		t.Error("sessions is null, want an empty non-null array")
	}
	if rollup.Totals == nil {
		t.Error("totals is null or missing")
	}
}

// spec: harness / Stats rollup command
func TestStatsRollsUpRecordedEvents(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	events := []state.MetricsEvent{
		{Ts: base, Event: state.MetricsSessionStart, Session: "s-1", Agent: "claude"},
		{Ts: base, Event: state.MetricsTurnStart, Session: "s-1", Agent: "claude"},
		{Ts: base.Add(2 * time.Minute), Event: state.MetricsTurnEnd, Session: "s-1", Agent: "claude"},
		{Ts: base, Event: state.MetricsHandoff, Session: "s-1"},
		{Ts: base, Event: state.MetricsApproval, Change: "alpha", Approver: "Ann Owner"},
	}
	for _, ev := range events {
		if err := state.AppendEvent(dir, ev); err != nil {
			t.Fatal(err)
		}
	}
	code, out := captureStdout(t, func() int { return runStats(dir, nil) })
	if code != 0 {
		t.Fatalf("runStats = %d, want 0", code)
	}
	var rollup struct {
		Sessions []struct {
			Session    string `json:"session"`
			Turns      int    `json:"turns"`
			DurationMS int64  `json:"duration_ms"`
			Handoffs   int    `json:"handoffs"`
		} `json:"sessions"`
		Totals struct {
			Sessions  int `json:"sessions"`
			Turns     int `json:"turns"`
			Approvals int `json:"approvals"`
			Handoffs  int `json:"handoffs"`
		} `json:"totals"`
	}
	if err := json.Unmarshal([]byte(out), &rollup); err != nil {
		t.Fatalf("output is not one JSON object: %v\n%s", err, out)
	}
	if len(rollup.Sessions) != 1 {
		t.Fatalf("sessions = %+v, want one s-1 rollup", rollup.Sessions)
	}
	if s := rollup.Sessions[0]; s.Session != "s-1" || s.Turns != 1 || s.DurationMS != 120000 || s.Handoffs != 1 {
		t.Errorf("s-1 rollup = %+v, want one turn of 120000 ms and one handoff", s)
	}
	if tot := rollup.Totals; tot.Sessions != 1 || tot.Turns != 1 || tot.Approvals != 1 || tot.Handoffs != 1 {
		t.Errorf("totals = %+v, want the approval counted although no session keys it", tot)
	}
}

// spec: harness / Stats rollup command
func TestTopLevelUsageNamesStats(t *testing.T) {
	_, top := captureStdout(t, func() int { printUsage(); return 0 })
	if !strings.Contains(top, "\n  stats ") {
		t.Errorf("top-level usage does not list stats:\n%s", top)
	}
}
