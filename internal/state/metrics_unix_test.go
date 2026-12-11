//go:build unix

package state

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// spec: harness / Local engagement cost-accounting events
func TestMetricsFifoDirIsRefusedWithoutStalling(t *testing.T) {
	// The wrong-type path at the metrics/ directory itself: a FIFO planted there must be refused by
	// both stats and append within a bound. Opening a FIFO for reading blocks until a writer shows up
	// unless the open is nonblocking, so an unbounded call would hang the test instead of failing it.
	root := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(root, "metrics"), 0o644); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}
	type results struct {
		events    []MetricsEvent
		readErr   error
		appendErr error
	}
	done := make(chan results, 1)
	go func() {
		events, readErr := ReadEvents(root)
		appendErr := AppendEvent(root, MetricsEvent{Event: MetricsTurnStart, Session: "s-1"})
		done <- results{events: events, readErr: readErr, appendErr: appendErr}
	}()
	select {
	case res := <-done:
		if res.readErr == nil {
			t.Errorf("ReadEvents = %v, nil; want a refusal of the FIFO at metrics/", res.events)
		}
		if res.events != nil {
			t.Errorf("events = %+v, want none", res.events)
		}
		if res.appendErr == nil {
			t.Error("AppendEvent with a FIFO at metrics/ succeeded; want refusal")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("metrics read/append blocked past the bound: a FIFO at metrics/ stalled instead of being refused")
	}
}
