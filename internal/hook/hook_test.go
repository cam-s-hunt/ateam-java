package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/c360studio/ateam/internal/state"
)

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
func TestBeforePromptInjectsLadderOnlyOnModeSwitch(t *testing.T) {
	dir := t.TempDir()

	// F-01: Ordinary prompt without a mode switch must NOT re-inject the ladder.
	normalOut, err := Handle(dir, "before-prompt", strings.NewReader(`{"hook_event_name":"UserPromptSubmit","prompt":"implement handler"}`))
	if err != nil {
		t.Fatalf("Handle normal prompt: %v", err)
	}
	if normalOut.AdditionalContext != "" {
		t.Fatalf("expected empty AdditionalContext on normal prompt, got: %q", normalOut.AdditionalContext)
	}

	// /ponytail on via a Gemini BeforeAgent payload injects the ladder.
	payload := `{"hook_event_name":"BeforeAgent","prompt":"Please run /ponytail on for this module"}`
	out, err := Handle(dir, "", strings.NewReader(payload))
	if err != nil {
		t.Fatalf("Handle BeforeAgent: %v", err)
	}
	if !strings.Contains(out.AdditionalContext, "PONYTAIL MODE [on]") {
		t.Errorf("expected on ladder in AdditionalContext, got: %q", out.AdditionalContext)
	}

	st, err := state.Load(dir)
	if err != nil {
		t.Fatalf("state.Load: %v", err)
	}
	if st.Mode != state.ModeOn {
		t.Errorf("persisted mode = %q, want %q", st.Mode, state.ModeOn)
	}

	// Subsequent ordinary prompt in on mode must also return empty output.
	nextOut, err := Handle(dir, "before-prompt", strings.NewReader(`{"hook_event_name":"BeforeAgent","prompt":"now add tests"}`))
	if err != nil {
		t.Fatalf("Handle subsequent prompt: %v", err)
	}
	if nextOut.AdditionalContext != "" {
		t.Errorf("expected empty AdditionalContext on subsequent prompt, got: %q", nextOut.AdditionalContext)
	}

	// Switch off and confirm 0 tokens injected.
	offPayload := `{"hook_event_name":"UserPromptSubmit","prompt":"/mode off"}`
	outOff, err := Handle(dir, "before-prompt", strings.NewReader(offPayload))
	if err != nil {
		t.Fatalf("Handle mode off: %v", err)
	}
	if outOff.AdditionalContext != "" {
		t.Errorf("expected empty AdditionalContext when off, got: %q", outOff.AdditionalContext)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
func TestDetectModeSwitchAndLadderPrompt(t *testing.T) {
	cases := []struct {
		prompt      string
		wantMode    state.DisciplineMode
		wantChanged bool
	}{
		{"/ponytail on", state.ModeOn, true},
		{"/mode off", state.ModeOff, true},
		{"/ponytail lite", state.ModeOn, false},
		{"/ponytail ultra", state.ModeOn, false},
		{"/mode full", state.ModeOn, false},
		{"please /PONYTAIL OFF now", state.ModeOff, true},
		{"stop ponytail", state.ModeOff, true},
		{"/ponytail banana", state.ModeOn, false},
		{"/ponytail online", state.ModeOn, false},
		{"turn the ponytail on", state.ModeOn, false},
		{"implement handler", state.ModeOn, false},
	}
	for _, tc := range cases {
		t.Run(tc.prompt, func(t *testing.T) {
			mode, changed := detectModeSwitch(tc.prompt)
			if mode != tc.wantMode || changed != tc.wantChanged {
				t.Fatalf("detectModeSwitch(%q) = (%q, %v), want (%q, %v)", tc.prompt, mode, changed, tc.wantMode, tc.wantChanged)
			}
		})
	}

	on := LadderPrompt(state.ModeOn)
	if !strings.HasPrefix(on, "PONYTAIL MODE [on] — Full discipline:") {
		t.Fatalf("LadderPrompt(on) banner = %q", on)
	}
	if off := LadderPrompt(state.ModeOff); off != "" {
		t.Fatalf("LadderPrompt(off) = %q, want empty", off)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
// spec: openspec/specs/harness/spec.md#Requirement: Durable shared state and five-field handoff
func TestPreCompactSavesAutoHandoff(t *testing.T) {
	dir := t.TempDir()
	out, err := Handle(dir, "pre-compact", strings.NewReader(`{"hook_event_name":"PreCompress"}`))
	if err != nil {
		t.Fatalf("Handle pre-compact: %v", err)
	}
	if !strings.Contains(out.AdditionalContext, "Goal: UNKNOWN — Auto-saved before context compaction") {
		t.Errorf("unexpected pre-compact output: %q", out.AdditionalContext)
	}
	st, err := state.Load(dir)
	if err != nil {
		t.Fatalf("state.Load: %v", err)
	}
	if st.LastHandoff == nil || !st.LastHandoff.AutoCompacted {
		t.Errorf("expected AutoCompacted handoff in state, got: %+v", st.LastHandoff)
	}

	// #40: Stale or foreign-session handoff must be replaced on pre-compact rather than re-emitted.
	headsDir := filepath.Join(dir, ".git", "refs", "heads")
	_ = os.MkdirAll(headsDir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644)
	_ = os.WriteFile(filepath.Join(headsDir, "main"), []byte("9f11a42000000000000000000000000000000000\n"), 0o644)

	st.Cards = []state.BoardCard{{ID: "PR-38", Title: "PR #38", Column: "done"}}
	st.SetHandoff(state.Handoff{
		Goal:          "Old merged PR #38 goal",
		Addresses:     "PR #38",
		DoneWhen:      "merged",
		Branch:        "codex/model-routing-ui",
		CheckpointSHA: "6c32197",
		SessionID:     "sess-old",
	})
	if err := state.Save(dir, st); err != nil {
		t.Fatalf("state.Save stale handoff: %v", err)
	}

	outReplaced, err := Handle(dir, "pre-compact", strings.NewReader(`{"hook_event_name":"PreCompress","session_id":"sess-new"}`))
	if err != nil {
		t.Fatalf("Handle pre-compact on stale handoff: %v", err)
	}
	if strings.Contains(outReplaced.AdditionalContext, "Old merged PR #38 goal") {
		t.Fatalf("pre-compact re-emitted stale handoff:\n%s", outReplaced.AdditionalContext)
	}
	if !strings.Contains(outReplaced.AdditionalContext, "Goal: UNKNOWN — Auto-saved before context compaction") || !strings.Contains(outReplaced.AdditionalContext, "Addresses: branch main, SHA 9f11a42") {
		t.Fatalf("expected fresh current-HEAD auto-compacted handoff, got:\n%s", outReplaced.AdditionalContext)
	}

	// Review Finding #3 and #124: a fresh same-branch/SHA handoff owned by Session A or an unknown session
	// is neither claimed by Session B's pre-compact (its goal is not emitted as B's checkpoint) nor
	// overwritten by B's auto-save; the output names the holder instead.
	for _, owner := range []string{"", "session-A"} {
		st, err = state.Load(dir)
		if err != nil {
			t.Fatalf("state.Load: %v", err)
		}
		st.SetHandoff(state.Handoff{
			Goal:          "Session A goal on same branch/HEAD",
			Addresses:     "branch main, SHA 9f11a42",
			DoneWhen:      "done",
			Branch:        "main",
			CheckpointSHA: "9f11a42",
			SessionID:     owner,
		})
		if err := state.Save(dir, st); err != nil {
			t.Fatalf("state.Save: %v", err)
		}
		outB, err := Handle(dir, "pre-compact", strings.NewReader(`{"hook_event_name":"PreCompress","session_id":"session-B"}`))
		if err != nil {
			t.Fatalf("Handle pre-compact session-B (owner=%q): %v", owner, err)
		}
		if strings.Contains(outB.AdditionalContext, "Session A goal on same branch/HEAD") {
			t.Fatalf("session-B pre-compact preserved/claimed handoff with owner=%q:\n%s", owner, outB.AdditionalContext)
		}
		wantHolder := owner
		if wantHolder == "" {
			wantHolder = "an unknown session"
		}
		if !strings.Contains(outB.AdditionalContext, "is held by "+wantHolder+" and was not overwritten") {
			t.Fatalf("session-B pre-compact output does not name holder %q:\n%s", wantHolder, outB.AdditionalContext)
		}
		stAfter, err := state.Load(dir)
		if err != nil {
			t.Fatalf("state.Load: %v", err)
		}
		if stAfter.LastHandoff == nil || stAfter.LastHandoff.Goal != "Session A goal on same branch/HEAD" || stAfter.LastHandoff.SessionID != owner || stAfter.LastHandoff.AutoCompacted {
			t.Fatalf("session-B pre-compact overwrote or touched handoff with owner=%q: %+v", owner, stAfter.LastHandoff)
		}
	}

	// #50: Same session on same branch preserves 5 semantic fields even when HEAD advances during the session,
	// including when an intermediate state.Refresh / RefreshHandoffStaleness already persisted HEAD-only staleness.
	for _, preRefresh := range []bool{false, true} {
		st, _ = state.Load(dir)
		st.Git.Branch = "main"
		st.Git.HeadSHA = "9f11a42"
		st.CurrentSessionID = "session-A"
		st.SetHandoff(state.Handoff{
			Goal:          "Session A active goal",
			Addresses:     "PR #50 on branch main",
			Constraints:   "zero external dependencies",
			DoneWhen:      "task verify green",
			ChecksToRun:   "task test:unit",
			Branch:        "main",
			CheckpointSHA: "1111111",
			SessionID:     "session-A",
		})
		if preRefresh {
			st.RefreshHandoffStaleness()
			if st.LastHandoff == nil || !st.LastHandoff.Stale {
				t.Fatalf("expected intermediate RefreshHandoffStaleness to mark HEAD-drifted handoff stale before pre-compact")
			}
		}
		_ = state.Save(dir, st)
		outSame, err := Handle(dir, "pre-compact", strings.NewReader(`{"hook_event_name":"PreCompress","session_id":"session-A"}`))
		if err != nil {
			t.Fatalf("Handle pre-compact session-A (preRefresh=%v): %v", preRefresh, err)
		}
		for _, want := range []string{
			"Goal: Session A active goal",
			"Addresses: PR #50 on branch main",
			"Constraints: zero external dependencies",
			"Done when: task verify green",
			"Checks to run: task test:unit",
		} {
			if !strings.Contains(outSame.AdditionalContext, want) {
				t.Fatalf("expected session-A pre-compact (preRefresh=%v) to preserve %q across SHA advance, got:\n%s", preRefresh, want, outSame.AdditionalContext)
			}
		}
		stAfter, _ := state.Load(dir)
		if stAfter.LastHandoff == nil || stAfter.LastHandoff.CheckpointSHA != "9f11a42" || stAfter.LastHandoff.Stale {
			t.Fatalf("expected refreshed CheckpointSHA=9f11a42 and Stale=false (preRefresh=%v), got: %+v", preRefresh, stAfter.LastHandoff)
		}
	}

	// #50: Same session on same branch still rejects a handoff invalidated by non-HEAD-drift staleness (e.g. merged subject PR).
	st, _ = state.Load(dir)
	st.Git.Branch = "main"
	st.Git.HeadSHA = "9f11a42"
	st.CurrentSessionID = "session-A"
	st.SetHandoff(state.Handoff{
		Goal:          "PR #38: ship model routing UI",
		Addresses:     "PR #38",
		DoneWhen:      "merged",
		Branch:        "main",
		CheckpointSHA: "1111111",
		SessionID:     "session-A",
	})
	st.RefreshHandoffStaleness()
	_ = state.Save(dir, st)
	outNonHeadStale, err := Handle(dir, "pre-compact", strings.NewReader(`{"hook_event_name":"PreCompress","session_id":"session-A"}`))
	if err != nil {
		t.Fatalf("Handle pre-compact non-HEAD stale: %v", err)
	}
	if !strings.Contains(outNonHeadStale.AdditionalContext, "Goal: UNKNOWN — Auto-saved before context compaction") {
		t.Fatalf("expected non-HEAD-drift stale handoff to be replaced with UNKNOWN fallback, got:\n%s", outNonHeadStale.AdditionalContext)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
func TestHookLatencyBudget(t *testing.T) {
	dir := t.TempDir()
	_, _ = Handle(dir, "session-start", strings.NewReader(`{}`))

	start := time.Now()
	const iterations = 20
	for i := 0; i < iterations; i++ {
		if _, err := Handle(dir, "before-prompt", strings.NewReader(`{"prompt":"implement handler"}`)); err != nil {
			t.Fatalf("Handle before-prompt iteration %d: %v", i, err)
		}
		if _, err := Handle(dir, "turn-end", strings.NewReader(`{"session_id":"s1"}`)); err != nil {
			t.Fatalf("Handle turn-end iteration %d: %v", i, err)
		}
	}
	avg := time.Since(start) / (iterations * 2)
	// Same gate as doctor: 10ms is the target, 100ms the hard ceiling. A wall-clock
	// average under -race on a shared CI runner drifts past 10ms (#137, #241).
	if avg > 100*time.Millisecond {
		t.Errorf("average hook latency %v exceeds 100ms hard ceiling (target <10ms)", avg)
	} else if avg > 10*time.Millisecond {
		t.Logf("average hook latency %v exceeds the 10ms target (hard ceiling 100ms)", avg)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestSessionStartSkipsBuildProvenanceInForeignCheckout(t *testing.T) {
	origBuildCommit := state.BuildCommit
	t.Cleanup(func() { state.BuildCommit = origBuildCommit })
	for _, build := range []string{"990e19c000000000000000000000000000000000", "unknown"} {
		for name, goMod := range map[string]string{"foreign go.mod": "module example.com/adopter\n", "no go.mod": ""} {
			t.Run(build[:7]+"/"+name, func(t *testing.T) {
				state.BuildCommit = build
				dir := t.TempDir()
				if err := os.MkdirAll(filepath.Join(dir, ".git", "refs", "heads"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, ".git", "refs", "heads", "main"), []byte("abad85b343390e142faee9edcf1ba14979e3218a\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if goMod != "" {
					if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				out, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"sess-foreign"}`))
				if err != nil {
					t.Fatalf("Handle session-start: %v", err)
				}
				if !strings.Contains(out.AdditionalContext, "head=abad85b") {
					t.Fatalf("HEAD was not resolved, the test proves nothing:\n%s", out.AdditionalContext)
				}
				for _, unexpected := range []string{"is behind HEAD", "has no build provenance"} {
					if strings.Contains(out.AdditionalContext, unexpected) {
						t.Fatalf("foreign checkout must not get %q, got:\n%s", unexpected, out.AdditionalContext)
					}
				}
			})
		}
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
// spec: openspec/specs/harness/spec.md#Requirement: Fast Git identity across worktrees
// spec: openspec/specs/harness/spec.md#Requirement: Durable shared state and five-field handoff
func TestSessionStartDetectsHeadDrift(t *testing.T) {
	dir := t.TempDir()
	headsDir := filepath.Join(dir, ".git", "refs", "heads")
	if err := os.MkdirAll(headsDir, 0o755); err != nil {
		t.Fatalf("mkdir .git/refs/heads: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatalf("write .git/HEAD: %v", err)
	}
	if err := os.WriteFile(filepath.Join(headsDir, "main"), []byte("cd8ea792914382474208bd59658c26d00bed9860\n"), 0o644); err != nil {
		t.Fatalf("write refs/heads/main: %v", err)
	}

	st := &state.State{
		Mode: state.ModeOn,
		Git:  state.GitStatus{Branch: "main", HeadSHA: "148420d"},
		LastHandoff: &state.Handoff{
			Goal:          "Complete dual-forge webhook receiver",
			Addresses:     "openspec/changes/dual-forge-webhooks",
			Constraints:   "Hold on task 2.1",
			DoneWhen:      "task verify green",
			ChecksToRun:   "task verify",
			Branch:        "main",
			CheckpointSHA: "148420d",
		},
	}
	if err := state.Save(dir, st); err != nil {
		t.Fatalf("state.Save: %v", err)
	}

	out, err := Handle(dir, "session-start", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("Handle session-start: %v", err)
	}
	wantDrift := "Last Handoff (HEAD drifted from 148420d -> cd8ea79): STALE — handoff omitted"
	if !strings.Contains(out.AdditionalContext, wantDrift) {
		t.Errorf("expected %q in SessionStart AdditionalContext, got:\n%s", wantDrift, out.AdditionalContext)
	}
	if strings.Contains(out.AdditionalContext, "Complete dual-forge webhook receiver") {
		t.Errorf("expected stale handoff 5-field block to be omitted, got:\n%s", out.AdditionalContext)
	}
}

// Claude Code rejected ateam's PreCompact output ("hookSpecificOutput.hookEventName: expected one of ...") and
// would read plain stdout as compaction instructions, so the Claude hook saves the checkpoint and prints nothing.
// Other agents keep their output. Wrong behavior: a hookSpecificOutput or any context text for Claude (#11).
// spec: harness / Claude pre-compact output
func TestClaudePreCompactSavesAndPrintsNothing(t *testing.T) {
	for _, agent := range []string{"claude", "Claude", "codex", "gemini"} {
		t.Run(agent, func(t *testing.T) {
			dir := t.TempDir()
			if err := state.Save(dir, &state.State{Mode: state.ModeOn}); err != nil {
				t.Fatal(err)
			}
			out, err := HandleWithAgent(dir, "pre-compact", agent, strings.NewReader(`{"hook_event_name":"PreCompact","session_id":"sess-11"}`))
			if err != nil {
				t.Fatal(err)
			}
			st, err := state.Load(dir)
			if err != nil || st.LastHandoff == nil || !st.LastHandoff.AutoCompacted {
				t.Fatalf("checkpoint not saved: %+v (%v)", st, err)
			}
			raw, err := json.Marshal(out)
			if err != nil {
				t.Fatal(err)
			}
			if strings.EqualFold(agent, "claude") {
				if out.HasPayload() || strings.Contains(string(raw), "hookSpecificOutput") {
					t.Fatalf("claude pre-compact printed %s, want nothing", raw)
				}
				return
			}
			if !out.HasPayload() || !strings.Contains(string(raw), "Auto-handoff checkpoint saved") {
				t.Fatalf("%s pre-compact output %s lost its checkpoint text", agent, raw)
			}
		})
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
// spec: openspec/specs/harness/spec.md#Requirement: OpenSpec queue and stray Hold detection
func TestPreCompactSavesCheckpointDespiteStrayHold(t *testing.T) {
	// #460: a Hold: line outside every task block made pre-compact return its error, so compaction ran
	// with no auto-handoff. The checkpoint must still be saved, with the scan error recorded.
	dir := t.TempDir()
	cached := []state.HoldItem{{File: "openspec/changes/old/tasks.md", Line: 3, Text: "Hold: cached"}}
	if err := state.Save(dir, &state.State{Mode: state.ModeOn, Holds: cached}); err != nil {
		t.Fatal(err)
	}
	changeDir := filepath.Join(dir, "openspec", "changes", "stray")
	if err := os.MkdirAll(changeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(changeDir, "tasks.md"), []byte("## 1. Work\n\nNote for reviewers. Hold: see #12\n\n- [x] 1.1 Task\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := Handle(dir, "pre-compact", strings.NewReader(`{"hook_event_name":"PreCompact","session_id":"sess-460"}`))
	if err != nil {
		t.Fatalf("pre-compact with a stray Hold returned an error: %v", err)
	}
	if !strings.Contains(out.AdditionalContext, "Auto-handoff checkpoint saved before compaction") {
		t.Fatalf("expected the checkpoint context, got %q", out.AdditionalContext)
	}
	st, err := state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.LastHandoff == nil || !st.LastHandoff.AutoCompacted {
		t.Fatalf("expected an AutoCompacted handoff, got %+v", st.LastHandoff)
	}
	if !strings.Contains(st.HoldScanError, "openspec/changes/stray/tasks.md:3: Hold: outside task block") {
		t.Fatalf("HoldScanError = %q, want the stray line named", st.HoldScanError)
	}
	if len(st.Holds) != 1 || st.Holds[0].Text != "Hold: cached" {
		t.Fatalf("expected the cached holds kept, got %+v", st.Holds)
	}
	if !strings.HasPrefix(st.LastHandoff.Constraints, "holds unavailable, ") {
		t.Fatalf("Constraints = %q, want it to start with holds unavailable", st.LastHandoff.Constraints)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
// spec: openspec/specs/harness/spec.md#Requirement: OpenSpec queue and stray Hold detection
func TestSessionStartSurfacesHoldScanErrorsAndWriterLeaseAndUnknownEvent(t *testing.T) {
	dir := t.TempDir()

	// F-08: Unknown event must be a fast no-op returning empty Output{}.
	unknownOut, err := Handle(dir, "Notification", strings.NewReader(`{"hook_event_name":"Notification"}`))
	if err != nil {
		t.Fatalf("Handle unknown event: %v", err)
	}
	if unknownOut.AdditionalContext != "" || unknownOut.HookSpecific != nil {
		t.Fatalf("expected empty Output for unknown event, got: %+v", unknownOut)
	}

	// #42: Dead PID (999999) in writer lease must report (exited) and NOT trigger competing-writer warning.
	deadLease := []byte(`{"agent":"claude","session_id":"sess-dead","pid":999999,"last_seen":"` + time.Now().UTC().Format(time.RFC3339) + `"` + localPlaceJSON() + `}`)
	_ = os.MkdirAll(filepath.Join(dir, ".ateam"), 0o755)
	if err := os.WriteFile(state.WriterLeasePath(dir), deadLease, 0o644); err != nil {
		t.Fatal(err)
	}
	deadOut, err := Handle(dir, "session-start", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("Handle session-start with dead PID lease: %v", err)
	}
	if !strings.Contains(deadOut.AdditionalContext, "pid=999999 (exited)") || strings.Contains(deadOut.AdditionalContext, "WARNING: another writer may be active") {
		t.Fatalf("expected dead PID lease to report (exited) without warning, got:\n%s", deadOut.AdditionalContext)
	}

	// F-06: Active writer lease from another live session must be surfaced in session-start pickup summary.
	livePID := strconv.Itoa(os.Getpid())
	leaseData := []byte(`{"agent":"claude","session_id":"sess-other","pid":` + livePID + `,"last_seen":"` + time.Now().UTC().Format(time.RFC3339) + `"` + localPlaceJSON() + `}`)
	if err := os.WriteFile(state.WriterLeasePath(dir), leaseData, 0o644); err != nil {
		t.Fatal(err)
	}

	// Astra #3: Failed Hold/OpenSpec scan (e.g. stray Hold or invalid UTF-8 tasks.md) must NOT silently report holds=0.
	changeDir := filepath.Join(dir, "openspec", "changes", "broken-hold")
	_ = os.MkdirAll(changeDir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "openspec", "changes", "broken-hold", "tasks.md"), []byte("## 1. Work\nHold: stray hold outside task\n- [ ] 1.1 Task\n"), 0o644)

	out, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"sess-current"}`))
	if err != nil {
		t.Fatalf("Handle session-start: %v", err)
	}
	if strings.Contains(out.AdditionalContext, "holds=0") {
		t.Fatalf("session-start reported holds=0 on failed Hold scan:\n%s", out.AdditionalContext)
	}
	if !strings.Contains(out.AdditionalContext, "holds=unavailable") || !strings.Contains(out.AdditionalContext, "WARNING: Hold/OpenSpec scan failed") {
		t.Fatalf("session-start missing Hold scan failure warning:\n%s", out.AdditionalContext)
	}
	if !strings.Contains(out.AdditionalContext, "WARNING: another writer may be active") {
		t.Fatalf("session-start missing active writer lease warning:\n%s", out.AdditionalContext)
	}

	// Astra #5 & G-01: Same session ID must NOT warn even when PID differs, and removing the lease clears it.
	// turn-end leaves another session's live lease in place (#287 D3), so release it first, as its handoff would.
	if err := os.Remove(state.WriterLeasePath(dir)); err != nil {
		t.Fatal(err)
	}
	if _, err := HandleWithAgent(dir, "turn-end", "codex", strings.NewReader(`{"session_id":"same-session"}`)); err != nil {
		t.Fatalf("HandleWithAgent turn-end: %v", err)
	}
	sameOut, err := HandleWithAgent(dir, "session-start", "codex", strings.NewReader(`{"session_id":"same-session"}`))
	if err != nil {
		t.Fatalf("HandleWithAgent session-start same-session: %v", err)
	}
	if !strings.Contains(sameOut.AdditionalContext, "agent=codex") {
		t.Fatalf("expected agent=codex in writer lease line, got:\n%s", sameOut.AdditionalContext)
	}
	if strings.Contains(sameOut.AdditionalContext, "WARNING: another writer may be active") {
		t.Fatalf("same-session lease triggered false competing-writer warning:\n%s", sameOut.AdditionalContext)
	}

	if err := os.Remove(state.WriterLeasePath(dir)); err != nil {
		t.Fatalf("remove writer lease: %v", err)
	}
	afterHandoffOut, err := HandleWithAgent(dir, "session-start", "claude", strings.NewReader(`{"session_id":"next-session"}`))
	if err != nil {
		t.Fatalf("HandleWithAgent after the lease is removed: %v", err)
	}
	if strings.Contains(afterHandoffOut.AdditionalContext, "WARNING: another writer may be active") {
		t.Fatalf("cleared writer lease still triggered warning:\n%s", afterHandoffOut.AdditionalContext)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
func TestAntigravityHookContract(t *testing.T) {
	dir := t.TempDir()

	// Strict protojson-style oracle for Antigravity SessionStart/PreInvocation stdout.
	type agyStepOracle struct {
		InjectSteps []struct {
			SystemMessage struct {
				SystemMessage string `json:"systemMessage"`
			} `json:"systemMessage"`
		} `json:"injectSteps"`
	}
	// Strict protojson-style oracle for Antigravity Stop stdout.
	type agyStopOracle struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason,omitempty"`
	}

	// 1. SessionStart with --agent agy emits strictly injectSteps (no unknown additionalContext field).
	startOut, err := HandleWithAgent(dir, "session-start", "agy", strings.NewReader(`{"conversationId":"conv-agy-123","modelName":"auto"}`))
	if err != nil {
		t.Fatalf("HandleWithAgent agy session-start: %v", err)
	}
	if !startOut.HasPayload() {
		t.Fatal("expected agy session-start HasPayload() == true")
	}
	rawStart, err := json.Marshal(startOut)
	if err != nil {
		t.Fatalf("marshal startOut: %v", err)
	}
	decStart := json.NewDecoder(bytes.NewReader(rawStart))
	decStart.DisallowUnknownFields()
	var parsedStart agyStepOracle
	if err := decStart.Decode(&parsedStart); err != nil {
		t.Fatalf("agy session-start output violated strict protojson schema (%s): %v", string(rawStart), err)
	}
	if len(parsedStart.InjectSteps) != 1 || !strings.Contains(parsedStart.InjectSteps[0].SystemMessage.SystemMessage, "PONYTAIL MODE [on]") {
		t.Fatalf("expected agy injectSteps with Ponytail ladder, got: %s", string(rawStart))
	}

	// 2. PreInvocation normalizes to before-prompt, records conversationId in writer lease, and emits {} when no mode switch occurs.
	preOut, err := HandleWithAgent(dir, "", "agy", strings.NewReader(`{"event":"PreInvocation","conversationId":"conv-agy-123","invocationNum":1}`))
	if err != nil {
		t.Fatalf("HandleWithAgent agy PreInvocation: %v", err)
	}
	if !preOut.HasPayload() {
		t.Fatal("expected agy PreInvocation HasPayload() == true for empty JSON object")
	}
	rawPre, err := json.Marshal(preOut)
	if err != nil || string(rawPre) != "{}" {
		t.Fatalf("expected agy PreInvocation stdout {}, got %q (err=%v)", string(rawPre), err)
	}
	wl, err := state.ReadWriterLease(dir)
	if err != nil || wl == nil {
		t.Fatalf("expected writer lease after agy PreInvocation, got wl=%+v err=%v", wl, err)
	}
	if wl.Agent != "agy" || wl.SessionID != "conv-agy-123" {
		t.Fatalf("expected writer lease agent=agy session=conv-agy-123, got %+v", wl)
	}

	// 3. Stop (turn-end) with --agent agy emits {"decision":"allow"} and does not trigger competing-writer warning on same conversationId.
	stopOut, err := HandleWithAgent(dir, "turn-end", "agy", strings.NewReader(`{"conversationId":"conv-agy-123","terminationReason":"NO_TOOL_CALL","fullyIdle":true}`))
	if err != nil {
		t.Fatalf("HandleWithAgent agy turn-end: %v", err)
	}
	rawStop, err := json.Marshal(stopOut)
	if err != nil {
		t.Fatalf("marshal stopOut: %v", err)
	}
	decStop := json.NewDecoder(bytes.NewReader(rawStop))
	decStop.DisallowUnknownFields()
	var parsedStop agyStopOracle
	if err := decStop.Decode(&parsedStop); err != nil || parsedStop.Decision != "allow" {
		t.Fatalf("expected agy Stop output {\"decision\":\"allow\"}, got %s (err=%v)", string(rawStop), err)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: MCP process attribution
func TestSessionStartSkipsOlderThanHeadMCPLineInForeignCheckout(t *testing.T) {
	const line = "MCP server PID 3475 (build unknown) is older than HEAD; restart the client"
	origInspect := inspectClientMCP
	inspectClientMCP = func(context.Context, string, string, int) ([]state.MCPProcess, []string) {
		return []state.MCPProcess{{PID: 3475, BuildCommit: "unknown"}}, []string{line}
	}
	t.Cleanup(func() { inspectClientMCP = origInspect })
	for name, goMod := range map[string]string{"foreign go.mod": "module example.com/adopter\n", "no go.mod": ""} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			headsDir := filepath.Join(dir, ".git", "refs", "heads")
			if err := os.MkdirAll(headsDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(headsDir, "main"), []byte("990e19c000000000000000000000000000000000\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if goMod != "" {
				if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			out, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"sess-foreign-mcp"}`))
			if err != nil {
				t.Fatalf("Handle session-start: %v", err)
			}
			if !strings.Contains(out.AdditionalContext, "head=990e19c") {
				t.Fatalf("HEAD was not resolved, the test proves nothing:\n%s", out.AdditionalContext)
			}
			if strings.Contains(out.AdditionalContext, "is older than HEAD") {
				t.Fatalf("foreign checkout must not get the older-than-HEAD MCP line, got:\n%s", out.AdditionalContext)
			}
		})
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
func TestHookWarnsStaleClientMCPOncePerSession(t *testing.T) {
	dir := t.TempDir()
	headsDir := filepath.Join(dir, ".git", "refs", "heads")
	if err := os.MkdirAll(headsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/topic\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(headsDir, "topic"), []byte("990e19c000000000000000000000000000000000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module github.com/c360studio/ateam\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	calls := 0
	origInspect := inspectClientMCP
	inspectClientMCP = func(_ context.Context, _, headSHA string, _ int) ([]state.MCPProcess, []string) {
		if headSHA != "990e19c" {
			t.Errorf("inspectClientMCP headSHA = %q, want 990e19c", headSHA)
		}
		calls++
		return []state.MCPProcess{{PID: 3475, BuildCommit: "unknown"}}, []string{
			"MCP server PID 3475 (build unknown) is older than HEAD; restart the client",
		}
	}
	t.Cleanup(func() { inspectClientMCP = origInspect })

	const wantLine = "MCP server PID 3475 (build unknown) is older than HEAD; restart the client"

	// 1. First session-start for sess-1 runs the scan and prints the one-line warning.
	out1, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"sess-1"}`))
	if err != nil {
		t.Fatalf("Handle session-start sess-1: %v", err)
	}
	if !strings.Contains(out1.AdditionalContext, wantLine) {
		t.Fatalf("expected stale MCP warning in session-start output, got:\n%s", out1.AdditionalContext)
	}
	if calls != 1 {
		t.Fatalf("inspectClientMCP calls = %d, want 1", calls)
	}

	// 2. Subsequent before-prompt and session-start in sess-1 do not re-run the scan or re-emit the warning.
	promptOut, err := Handle(dir, "before-prompt", strings.NewReader(`{"session_id":"sess-1","prompt":"implement feature"}`))
	if err != nil {
		t.Fatalf("Handle before-prompt sess-1: %v", err)
	}
	if promptOut.AdditionalContext != "" || calls != 1 {
		t.Fatalf("expected empty output and no extra scan on before-prompt in sess-1, got out=%q calls=%d", promptOut.AdditionalContext, calls)
	}
	repeatStart, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"sess-1"}`))
	if err != nil {
		t.Fatalf("Handle repeat session-start sess-1: %v", err)
	}
	if strings.Contains(repeatStart.AdditionalContext, wantLine) || calls != 1 {
		t.Fatalf("expected repeat session-start in sess-1 not to re-warn, got calls=%d out:\n%s", calls, repeatStart.AdditionalContext)
	}

	// 3. A new session (sess-2) calling before-prompt directly warns once and marks sess-2 checked.
	promptSess2, err := Handle(dir, "before-prompt", strings.NewReader(`{"session_id":"sess-2","prompt":"check status"}`))
	if err != nil {
		t.Fatalf("Handle before-prompt sess-2: %v", err)
	}
	if promptSess2.AdditionalContext != wantLine || calls != 2 {
		t.Fatalf("expected before-prompt for new session sess-2 to warn once, got out=%q calls=%d", promptSess2.AdditionalContext, calls)
	}
	promptSess2Again, err := Handle(dir, "before-prompt", strings.NewReader(`{"session_id":"sess-2","prompt":"next step"}`))
	if err != nil {
		t.Fatalf("Handle second before-prompt sess-2: %v", err)
	}
	if promptSess2Again.AdditionalContext != "" || calls != 2 {
		t.Fatalf("expected second before-prompt for sess-2 to be silent, got out=%q calls=%d", promptSess2Again.AdditionalContext, calls)
	}

	// 4. Review #70 Finding 1a: Interleaved sessions (sess-1 -> sess-2 -> sess-1 -> sess-2) must not clobber each other's checked status.
	for _, sess := range []string{"sess-1", "sess-2"} {
		interleaved, err := Handle(dir, "before-prompt", strings.NewReader(`{"session_id":"`+sess+`","prompt":"follow-up"}`))
		if err != nil {
			t.Fatalf("Handle interleaved before-prompt %s: %v", sess, err)
		}
		if interleaved.AdditionalContext != "" || calls != 2 {
			t.Fatalf("expected interleaved before-prompt for %s to stay silent with calls=2, got out=%q calls=%d", sess, interleaved.AdditionalContext, calls)
		}
	}

	// 5. Review #70 Finding 1b: Clearing the writer lease (as handoff does) must preserve the session's checked status.
	if err := os.Remove(state.WriterLeasePath(dir)); err != nil {
		t.Fatalf("remove writer lease: %v", err)
	}
	afterHandoff, err := Handle(dir, "before-prompt", strings.NewReader(`{"session_id":"sess-1","prompt":"resume after handoff"}`))
	if err != nil {
		t.Fatalf("Handle before-prompt after the lease is removed: %v", err)
	}
	if afterHandoff.AdditionalContext != "" || calls != 2 {
		t.Fatalf("expected before-prompt after the lease is removed to stay silent with calls=2, got out=%q calls=%d", afterHandoff.AdditionalContext, calls)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
func TestSessionStartWarnsWhenBinaryBehindHead(t *testing.T) {
	dir := t.TempDir()
	headsDir := filepath.Join(dir, ".git", "refs", "heads")
	if err := os.MkdirAll(headsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(headsDir, "main"), []byte("abad85b343390e142faee9edcf1ba14979e3218a\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module github.com/c360studio/ateam\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	origBuildCommit := state.BuildCommit
	t.Cleanup(func() { state.BuildCommit = origBuildCommit })

	// 1. Binary built before HEAD prints "binary <x> is behind HEAD <y>; replace <path>: ..." at session-start and nothing on subsequent prompts.
	state.BuildCommit = "990e19c000000000000000000000000000000000"
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	wantBehind := "binary 990e19c is behind HEAD abad85b; replace " + exe + ": (cd '" + dir + "' && task build) && ln -sf '" + dir + "/bin/ateam' '" + exe + "'"
	outBehind, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"sess-behind"}`))
	if err != nil {
		t.Fatalf("Handle session-start behind HEAD: %v", err)
	}
	if !strings.Contains(outBehind.AdditionalContext, wantBehind) {
		t.Fatalf("expected stale binary warning %q in session-start output, got:\n%s", wantBehind, outBehind.AdditionalContext)
	}
	promptOut, err := Handle(dir, "before-prompt", strings.NewReader(`{"session_id":"sess-behind","prompt":"continue work"}`))
	if err != nil {
		t.Fatalf("Handle before-prompt after stale binary session-start: %v", err)
	}
	if promptOut.AdditionalContext != "" {
		t.Fatalf("expected empty output on before-prompt, got %q", promptOut.AdditionalContext)
	}

	// 2. Binary matching HEAD prints no stale-binary or missing-provenance warning.
	state.BuildCommit = "abad85b343390e142faee9edcf1ba14979e3218a"
	outCurrent, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"sess-current"}`))
	if err != nil {
		t.Fatalf("Handle session-start current HEAD: %v", err)
	}
	for _, unexpected := range []string{"is behind HEAD", "binary has no build provenance; build with task build"} {
		if strings.Contains(outCurrent.AdditionalContext, unexpected) {
			t.Fatalf("expected no stale binary warning when current, found %q in:\n%s", unexpected, outCurrent.AdditionalContext)
		}
	}

	// 3. build=unknown prints "binary has no build provenance; build with task build".
	state.BuildCommit = "unknown"
	const wantUnknown = "binary has no build provenance; build with task build"
	outUnknown, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"sess-unknown"}`))
	if err != nil {
		t.Fatalf("Handle session-start unknown build: %v", err)
	}
	if !strings.Contains(outUnknown.AdditionalContext, wantUnknown) {
		t.Fatalf("expected missing build provenance warning %q in session-start output, got:\n%s", wantUnknown, outUnknown.AdditionalContext)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Durable shared state and five-field handoff
// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
func TestReview79HookPreCompactAndWorktreeBranchSwitch(t *testing.T) {
	t.Setenv("ATEAM_AGENT", "")
	t.Setenv("ATEAM_SESSION_ID", "")
	t.Setenv("CLAUDE_SESSION_ID", "")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	t.Setenv("CODEX_SESSION_ID", "")
	t.Setenv("GEMINI_SESSION_ID", "")
	t.Setenv("CLAUDECODE", "")

	dir := t.TempDir()
	headsDir := filepath.Join(dir, ".git", "refs", "heads")
	if err := os.MkdirAll(filepath.Join(headsDir, "codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(headsDir, "main"), []byte("2222222000000000000000000000000000000000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(headsDir, "codex", "feat"), []byte("3333333000000000000000000000000000000000\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Finding 1: SetHandoff followed by HEAD advance + intermediate state.Refresh or RefreshHandoffStaleness
	// must still preserve the 5 semantic fields on same-session pre-compact.
	st := &state.State{
		Mode: state.ModeOn,
		Git: state.GitStatus{
			Branch:  "main",
			HeadSHA: "1111111",
			Worktrees: []state.Worktree{
				{Path: dir, Branch: "main", Head: "1111111"},
			},
		},
	}
	st.SetHandoff(state.Handoff{
		Goal:          "Claude main checkpoint before commit",
		Addresses:     "issue #72",
		Constraints:   "preserve across Refresh",
		DoneWhen:      "task verify green",
		ChecksToRun:   "task verify",
		Agent:         "claude",
		SessionID:     "sess-claude-1",
		Branch:        "main",
		CheckpointSHA: "1111111",
		UpdatedAt:     time.Now().UTC(),
	})
	if err := state.Save(dir, st); err != nil {
		t.Fatal(err)
	}

	// Simulate an intermediate RefreshHandoffStaleness at new HEAD 2222222 before pre-compact.
	loaded, err := state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	loaded.SyncBranchHead("main", "2222222")
	loaded.RefreshHandoffStaleness()
	if err := state.Save(dir, loaded); err != nil {
		t.Fatal(err)
	}

	compactOut, err := HandleWithAgent(dir, "pre-compact", "claude", strings.NewReader(`{"hook_event_name":"PreCompress","session_id":"sess-claude-1"}`))
	if err != nil {
		t.Fatalf("HandleWithAgent pre-compact: %v", err)
	}
	// Claude's pre-compact prints nothing Claude Code would reject (#11), so the preserved goal is read from state.
	if !reflect.DeepEqual(compactOut, Output{}) {
		t.Fatalf("claude pre-compact output = %+v, want the empty output", compactOut)
	}
	if compacted, err := state.Load(dir); err != nil || compacted.LastHandoff == nil || compacted.LastHandoff.Goal != "Claude main checkpoint before commit" {
		t.Fatalf("expected pre-compact to preserve SetHandoff goal across RefreshHandoffStaleness, got %+v (%v)", compacted.LastHandoff, err)
	}

	// Finding 3: Switching branch to codex/feat and running session-start must NOT see stale cached Worktrees[main].Head=1111111
	// and must keep claude@main (now at 2222222) as a live other handoff.
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/codex/feat\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	startOut, err := HandleWithAgent(dir, "session-start", "codex", strings.NewReader(`{"session_id":"sess-codex-1"}`))
	if err != nil {
		t.Fatalf("HandleWithAgent session-start on codex/feat: %v", err)
	}
	for _, want := range []string{
		"Last Handoff: none for codex@codex/feat",
		"other handoffs: claude@main (",
	} {
		if !strings.Contains(startOut.AdditionalContext, want) {
			t.Fatalf("session-start after branch switch missing %q:\n%s", want, startOut.AdditionalContext)
		}
	}

	// Codex review Finding 4: Switching between two branches at the same commit with identical (Agent, Goal, CheckpointSHA)
	// but different Constraints/DoneWhen must still persist the updated LastHandoff compatibility alias on session-start.
	if err := os.WriteFile(filepath.Join(headsDir, "codex", "feat"), []byte("2222222000000000000000000000000000000000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stSameGoal, err := state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	stSameGoal.SyncBranchHead("main", "2222222")
	stSameGoal.SyncBranchHead("codex/feat", "2222222")
	stSameGoal.SetHandoff(state.Handoff{
		Goal:          "Shared goal across branches",
		Addresses:     "codex/feat",
		Constraints:   "Constraint on codex/feat",
		DoneWhen:      "Done on codex/feat",
		ChecksToRun:   "task verify",
		Agent:         "claude",
		Branch:        "codex/feat",
		CheckpointSHA: "2222222",
		UpdatedAt:     time.Now().UTC(),
	})
	stSameGoal.SetHandoff(state.Handoff{
		Goal:          "Shared goal across branches",
		Addresses:     "main",
		Constraints:   "Constraint on main",
		DoneWhen:      "Done on main",
		ChecksToRun:   "task verify",
		Agent:         "claude",
		Branch:        "main",
		CheckpointSHA: "2222222",
		UpdatedAt:     time.Now().UTC(),
	})
	if err := state.Save(dir, stSameGoal); err != nil {
		t.Fatal(err)
	}
	if _, err := HandleWithAgent(dir, "session-start", "claude", strings.NewReader(`{"session_id":"sess-claude-2"}`)); err != nil {
		t.Fatal(err)
	}
	afterSwitchDisk, err := state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if afterSwitchDisk.LastHandoff == nil || afterSwitchDisk.LastHandoff.Branch != "codex/feat" || afterSwitchDisk.LastHandoff.Constraints != "Constraint on codex/feat" {
		t.Fatalf("expected session-start on codex/feat to persist updated LastHandoff alias on disk, got %+v", afterSwitchDisk.LastHandoff)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Dual-forge GitHub and Gitea state sync
func TestSessionStartStaleForgeCacheWorktreeLabels(t *testing.T) {
	dir := t.TempDir()
	headsDir := filepath.Join(dir, ".git", "refs", "heads")
	if err := os.MkdirAll(headsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(headsDir, "main"), []byte("abad85b000000000000000000000000000000000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirtyFalse := false
	st := &state.State{
		Mode:          state.ModeOn,
		Forge:         state.ForgeConfig{Provider: state.ForgeGitHub, Owner: "c360", Repo: "ateam"},
		BoardSyncedAt: time.Now().UTC().Add(-4 * time.Hour),
		Git: state.GitStatus{
			Branch:  "main",
			HeadSHA: "abad85b",
			Worktrees: []state.Worktree{
				{Path: dir, Branch: "main", Head: "abad85b", Dirty: &dirtyFalse, AheadCount: 0, MergedIntoMain: true},
				{Path: filepath.Join(dir, ".worktrees", "wt-64"), Branch: "codex/mercury-offline-contract", Head: "e50ca10f", Dirty: &dirtyFalse, AheadCount: 4},
				{Path: filepath.Join(dir, ".worktrees", "wt-no-pr"), Branch: "codex/review-pr-79", Head: "d7bb7968", Dirty: &dirtyFalse, AheadCount: 5},
				// A cache written before #96 recorded a detached checkout as branch "HEAD".
				{Path: filepath.Join(dir, ".worktrees", "wt-detached"), Branch: "HEAD", Head: "a30ca68", Dirty: &dirtyFalse, AheadCount: 4},
				{Path: filepath.Join(dir, ".worktrees", "wt-fresh"), Branch: "gemini/fresh", Head: "abad85b", Dirty: &dirtyFalse, MergedIntoMain: true},
			},
		},
		Cards: []state.BoardCard{
			{ID: "GH-PR-64", Number: 64, Type: "pr", Column: "in_progress", Branch: "codex/mercury-offline-contract", HeadSHA: "e50ca10f"},
		},
	}
	if err := state.Save(dir, st); err != nil {
		t.Fatal(err)
	}
	out, err := HandleWithAgent(dir, "session-start", "gemini", strings.NewReader(`{"session_id":"sess-73"}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"labels from forge cache synced 4h ago; run ateam state pickup",
		"- codex/mercury-offline-contract (head=e50ca10f, dirty=false, ahead=4, open PR #64 (cache 4h))",
		"- codex/review-pr-79 (head=d7bb7968, dirty=false, ahead=5, no PR (cache 4h))",
		"- detached (head=a30ca68, dirty=false, ahead=4, detached)",
		"- gemini/fresh (head=abad85b, dirty=false, ahead=0, no commits yet)",
	} {
		if !strings.Contains(out.AdditionalContext, want) {
			t.Fatalf("expected session-start output to contain %q, got:\n%s", want, out.AdditionalContext)
		}
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Default-branch handoff freshness follows the remote tip
func TestPreCompactPreservesOwnHandoffBehindRemoteTip(t *testing.T) {
	// #210 review: local main unpulled, origin/main ahead. The holder's pre-compact keeps its five
	// fields and its next session-start shows them; another session's write still replaces it.
	for _, k := range []string{"ATEAM_AGENT", "ATEAM_SESSION_ID", "CLAUDE_SESSION_ID", "CLAUDE_CODE_SESSION_ID", "CODEX_SESSION_ID", "GEMINI_SESSION_ID", "CLAUDECODE"} {
		t.Setenv(k, "")
	}
	dir := t.TempDir()
	headsDir := filepath.Join(dir, ".git", "refs", "heads")
	if err := os.MkdirAll(headsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(headsDir, "main"), []byte("1111111000000000000000000000000000000000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fields := state.Handoff{
		Goal:        "preserve my deliberate goal",
		Addresses:   "issue #210",
		Constraints: "keep across compaction",
		DoneWhen:    "fields survive",
		ChecksToRun: "go test ./internal/hook",
	}
	st := &state.State{
		Mode: state.ModeOn,
		Git:  state.GitStatus{Branch: "main", HeadSHA: "1111111", DefaultRemoteRef: "origin/main", DefaultRemoteHead: "2222222"},
	}
	h := fields
	h.Agent, h.SessionID, h.Branch, h.CheckpointSHA, h.UpdatedAt = "claude", "A", "main", "1111111", time.Now().UTC()
	st.SetHandoff(h)
	if err := state.Save(dir, st); err != nil {
		t.Fatal(err)
	}

	want := []string{fields.Goal, fields.Addresses, fields.Constraints, fields.DoneWhen, fields.ChecksToRun}
	out, err := HandleWithAgent(dir, "pre-compact", "claude", strings.NewReader(`{"session_id":"A"}`))
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := persisted.Handoffs["claude@main"]
	if got == nil {
		t.Fatal("pre-compact dropped the slot")
	}
	for i, v := range []string{got.Goal, got.Addresses, got.Constraints, got.DoneWhen, got.ChecksToRun} {
		if v != want[i] {
			t.Errorf("persisted field %d = %q, want %q", i, v, want[i])
		}
	}
	// Claude's pre-compact prints nothing (#11); the session-start below carries the fields back.
	if out.HasPayload() {
		t.Errorf("claude pre-compact printed %+v, want nothing", out)
	}

	out, err = HandleWithAgent(dir, "session-start", "claude", strings.NewReader(`{"session_id":"A"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.AdditionalContext, fields.Goal) {
		t.Errorf("holder's session-start omitted its handoff:\n%s", out.AdditionalContext)
	}

	persisted, err = state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := persisted.SetHandoffGuarded(state.Handoff{Goal: "B goal", Agent: "claude", SessionID: "B", Branch: "main", CheckpointSHA: "1111111", UpdatedAt: time.Now().UTC()}, false); err != nil {
		t.Fatalf("another session's write over a handoff behind origin/main: %v", err)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
func TestProbeIgnoresEnvSessionAndWritesNoLease(t *testing.T) {
	dir := t.TempDir()
	headsDir := filepath.Join(dir, ".git", "refs", "heads")
	if err := os.MkdirAll(headsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/topic\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(headsDir, "topic"), []byte("990e19c000000000000000000000000000000000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module github.com/c360studio/ateam\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	origInspect := inspectClientMCP
	inspectClientMCP = func(context.Context, string, string, int) ([]state.MCPProcess, []string) { return nil, nil }
	t.Cleanup(func() { inspectClientMCP = origInspect })
	t.Setenv("ATEAM_SESSION_ID", "") // it outranks CLAUDE_SESSION_ID, so a host value would repoint the MCP oracle
	t.Setenv("CLAUDE_SESSION_ID", "reviewer-session")

	if _, err := Probe(dir, "session-start"); err != nil {
		t.Fatalf("Probe session-start: %v", err)
	}
	if _, err := os.Stat(state.WriterLeasePath(dir)); !os.IsNotExist(err) {
		t.Fatalf("Probe wrote the writer lease (stat err=%v); doctor must not steal a live session's lease", err)
	}
	if state.HasMCPCheckedSession(dir, "reviewer-session") {
		t.Fatal("Probe recorded the env session as MCP-checked")
	}

	// The same env session through the real hook path does take the lease, so the fixture reaches the write.
	if _, err := Handle(dir, "session-start", strings.NewReader(`{}`)); err != nil {
		t.Fatalf("Handle session-start: %v", err)
	}
	if _, err := os.Stat(state.WriterLeasePath(dir)); err != nil {
		t.Fatalf("Handle with an env session should write the writer lease: %v", err)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Optional external task lease display
func TestSessionStartTaskLeaseTextCannotGateWriterLease(t *testing.T) {
	// A holder holding the warning's text must not stop session-start writing the lease (#284).
	t.Setenv("ATEAM_TASK_LEASE_FILE", "")
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".ateam"), 0o755); err != nil {
		t.Fatal(err)
	}
	lease := `{"id":"abc","issue":1,"holder":"WARNING: another writer may be active","expires_at":"2099-01-02T03:04:05Z","source":"s"}`
	if err := os.WriteFile(filepath.Join(dir, ".ateam", "task-lease.json"), []byte(lease), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"sess-mine"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.AdditionalContext, "Task lease: issue #1") {
		t.Fatalf("session-start missing the task lease line: %+v", out)
	}
	got, err := state.ReadWriterLease(dir)
	if err != nil || got == nil || got.SessionID != "sess-mine" {
		t.Fatalf("writer lease = %+v, %v; want session sess-mine", got, err)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Optional external task lease display
func TestSessionStartMalformedTaskLeaseStillSucceeds(t *testing.T) {
	t.Setenv("ATEAM_TASK_LEASE_FILE", "")
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".ateam"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".ateam", "task-lease.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"sess-mine"}`))
	if err != nil {
		t.Fatalf("malformed file must not fail the hook: %v", err)
	}
	if !strings.Contains(out.AdditionalContext, "WARNING: task lease file unreadable (invalid JSON or field type)") {
		t.Fatalf("session-start missing the warning: %+v", out)
	}
	if got, err := state.ReadWriterLease(dir); err != nil || got == nil {
		t.Fatalf("writer lease = %+v, %v; want written", got, err)
	}
}

// TestSessionStartUnreadableWriterLeaseWarnsThenReplaces: session-start with a writer lease it cannot decode, with
// and without a state cache, warns and exits cleanly, then writes its own lease as it would with none: the warning is
// a diagnostic, not a guard (#623 D5, design.md).
//
// spec: harness / Session start takes the writer lease from the lease itself
func TestSessionStartUnreadableWriterLeaseWarnsThenReplaces(t *testing.T) {
	t.Setenv("ATEAM_TASK_LEASE_FILE", "")
	for _, cached := range []bool{false, true} {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, ".ateam"), 0o755); err != nil {
			t.Fatal(err)
		}
		if cached {
			if err := os.WriteFile(filepath.Join(dir, ".ateam", "state.json"), []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(state.WriterLeasePath(dir), []byte("{not json"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"sess-mine"}`))
		if err != nil {
			t.Fatalf("cached=%v: a bad writer lease must not fail the hook: %v", cached, err)
		}
		if !strings.Contains(out.AdditionalContext, "WARNING: writer lease unreadable: ") {
			t.Errorf("cached=%v: session-start missing the warning: %+v", cached, out)
		}
		if got, err := state.ReadWriterLease(dir); err != nil || got == nil || got.SessionID != "sess-mine" {
			t.Errorf("cached=%v: writer lease = %+v, %v; want replaced by session sess-mine", cached, got, err)
		}
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Read-only review session writes no writer lease
func TestReviewRoleWritesNoWriterLease(t *testing.T) {
	newRepo := func(t *testing.T) string {
		dir := t.TempDir()
		headsDir := filepath.Join(dir, ".git", "refs", "heads")
		if err := os.MkdirAll(headsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/topic\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(headsDir, "topic"), []byte("990e19c000000000000000000000000000000000\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	origInspect := inspectClientMCP
	inspectClientMCP = func(context.Context, string, string, int) ([]state.MCPProcess, []string) { return nil, nil }
	t.Cleanup(func() { inspectClientMCP = origInspect })
	t.Setenv("ATEAM_SESSION_ID", "")
	t.Setenv("CLAUDE_SESSION_ID", "")
	events := []string{"session-start", "before-prompt", "turn-end"}
	run := func(t *testing.T, dir, ev string) {
		t.Helper()
		if _, err := Handle(dir, ev, strings.NewReader(`{"session_id":"reviewer"}`)); err != nil {
			t.Fatalf("Handle %s: %v", ev, err)
		}
	}

	t.Run("each event keeps another writer's lease", func(t *testing.T) {
		t.Setenv("ATEAM_ROLE", "review")
		for _, ev := range events {
			dir := newRepo(t)
			if _, err := state.WriteWriterLease(dir, "claude", "writer"); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(state.WriterLeasePath(dir))
			if err != nil {
				t.Fatal(err)
			}
			run(t, dir, ev)
			after, err := os.ReadFile(state.WriterLeasePath(dir))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Fatalf("%s under ATEAM_ROLE=review rewrote the lease:\nbefore %s\nafter  %s", ev, before, after)
			}
		}
	})

	t.Run("each event takes no lease in an empty checkout", func(t *testing.T) {
		t.Setenv("ATEAM_ROLE", "review")
		for _, ev := range events {
			dir := newRepo(t)
			run(t, dir, ev)
			if _, err := os.Stat(state.WriterLeasePath(dir)); !os.IsNotExist(err) {
				t.Fatalf("%s under ATEAM_ROLE=review wrote a lease (stat err=%v)", ev, err)
			}
		}
	})

	// The same events without the exact role do take the lease, so the fixture reaches every write.
	for _, role := range []string{"", "Review", "reviewer"} {
		t.Run("role "+strconv.Quote(role)+" writes the lease", func(t *testing.T) {
			t.Setenv("ATEAM_ROLE", role)
			for _, ev := range events {
				dir := newRepo(t)
				run(t, dir, ev)
				lease, err := state.ReadWriterLease(dir)
				if err != nil || lease == nil || lease.SessionID != "reviewer" {
					t.Fatalf("%s with ATEAM_ROLE=%q: lease %+v, err %v; want session reviewer", ev, role, lease, err)
				}
			}
		})
	}
}

// spec: harness / Default-branch checkout writes no writer lease
func TestDefaultBranchCheckoutWritesNoWriterLease(t *testing.T) {
	// newRepo writes a checkout whose HEAD is head (a "ref: refs/heads/<b>" line or a bare SHA for detached) and,
	// when settings is set, .agents/ateam.json.
	newRepo := func(t *testing.T, head, settings string) string {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, ".git", "refs", "heads"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte(head+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if b, ok := strings.CutPrefix(head, "ref: refs/heads/"); ok {
			if err := os.WriteFile(filepath.Join(dir, ".git", "refs", "heads", b), []byte("990e19c000000000000000000000000000000000\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if settings != "" {
			if err := os.MkdirAll(filepath.Join(dir, ".agents"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, ".agents", "ateam.json"), []byte(settings), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	origInspect := inspectClientMCP
	inspectClientMCP = func(context.Context, string, string, int) ([]state.MCPProcess, []string) { return nil, nil }
	t.Cleanup(func() { inspectClientMCP = origInspect })
	t.Setenv("ATEAM_SESSION_ID", "")
	t.Setenv("CLAUDE_SESSION_ID", "")
	events := []string{"session-start", "before-prompt", "turn-end"}
	run := func(t *testing.T, dir, ev string) {
		t.Helper()
		if _, err := Handle(dir, ev, strings.NewReader(`{"session_id":"mover"}`)); err != nil {
			t.Fatalf("Handle %s: %v", ev, err)
		}
	}
	trunk := `{"version":1,"default_branch":"trunk"}`

	for _, c := range []struct{ name, head, settings string }{
		{"main, nothing configured", "ref: refs/heads/main", ""},
		{"master, nothing configured", "ref: refs/heads/master", ""},
		{"configured trunk", "ref: refs/heads/trunk", trunk},
	} {
		t.Run(c.name+" takes no lease", func(t *testing.T) {
			for _, ev := range events {
				dir := newRepo(t, c.head, c.settings)
				run(t, dir, ev)
				if _, err := os.Stat(state.WriterLeasePath(dir)); !os.IsNotExist(err) {
					t.Fatalf("%s on the default branch wrote a lease (stat err=%v)", ev, err)
				}
			}
		})
	}

	t.Run("an existing lease on main is unchanged", func(t *testing.T) {
		for _, ev := range events {
			dir := newRepo(t, "ref: refs/heads/main", "")
			if _, err := state.WriteWriterLease(dir, "claude", "earlier"); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(state.WriterLeasePath(dir))
			if err != nil {
				t.Fatal(err)
			}
			run(t, dir, ev)
			after, err := os.ReadFile(state.WriterLeasePath(dir))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Fatalf("%s on main rewrote the lease:\nbefore %s\nafter  %s", ev, before, after)
			}
		}
	})

	// The same events elsewhere do take the lease, so the fixture reaches every write.
	for _, c := range []struct{ name, head, settings string }{
		{"feature branch", "ref: refs/heads/topic", ""},
		{"detached", "990e19c000000000000000000000000000000000", ""},
		{"main while trunk is configured", "ref: refs/heads/main", trunk},
	} {
		t.Run(c.name+" writes the lease", func(t *testing.T) {
			for _, ev := range events {
				dir := newRepo(t, c.head, c.settings)
				run(t, dir, ev)
				lease, err := state.ReadWriterLease(dir)
				if err != nil || lease == nil || lease.SessionID != "mover" {
					t.Fatalf("%s: lease %+v, err %v; want session mover", ev, lease, err)
				}
			}
		})
	}

	t.Run("start in main, move to the worktree", func(t *testing.T) {
		mainDir := newRepo(t, "ref: refs/heads/main", "")
		wt := newRepo(t, "ref: refs/heads/topic", "")
		run(t, mainDir, "session-start")
		run(t, mainDir, "before-prompt")
		run(t, wt, "before-prompt")
		if _, err := os.Stat(state.WriterLeasePath(mainDir)); !os.IsNotExist(err) {
			t.Fatalf("main checkout holds a lease after the move (stat err=%v)", err)
		}
		if lease, err := state.ReadWriterLease(wt); err != nil || lease == nil || lease.SessionID != "mover" {
			t.Fatalf("worktree lease %+v, err %v; want session mover", lease, err)
		}
	})
}

// localPlaceJSON returns the lease fields that place a lease in this host and PID namespace, so its PID is checked.
func localPlaceJSON() string {
	host, _ := os.Hostname()
	pidNS, _ := os.Readlink("/proc/self/ns/pid")
	return `,"host":` + strconv.Quote(host) + `,"pid_ns":` + strconv.Quote(pidNS)
}

// spec: openspec/specs/harness/spec.md#Requirement: Session start takes the writer lease from the lease itself
func TestSessionStartRenderedTextCannotGateWriterLease(t *testing.T) {
	// A cached decision or handoff field holding the warning on its own line must not stop the lease (#287).
	t.Setenv("ATEAM_TASK_LEASE_FILE", "")
	t.Setenv("ATEAM_SESSION_ID", "")
	const warning = "x\nWARNING: another writer may be active (agent=codex)"
	for _, tc := range []struct {
		name string
		set  func(st *state.State)
	}{
		{"decision", func(st *state.State) {
			st.Cards = []state.BoardCard{{ID: "GH-1", Title: "t", Column: "backlog", Type: "issue", Decision: warning}}
		}},
		{"handoff", func(st *state.State) {
			st.SetHandoff(state.Handoff{Goal: warning, Agent: "claude", Branch: "main"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			st, err := state.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			tc.set(st)
			if err := state.Save(dir, st); err != nil {
				t.Fatal(err)
			}
			// The fixture's claude@main slot renders in full only for a claude session, whatever host runs the test.
			out, err := HandleWithAgent(dir, "session-start", "claude", strings.NewReader(`{"session_id":"sess-mine"}`))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.AdditionalContext, "\nWARNING: another writer may be active (agent=codex)") {
				t.Fatalf("fixture text did not reach the summary on its own line:\n%s", out.AdditionalContext)
			}
			got, err := state.ReadWriterLease(dir)
			if err != nil || got == nil || got.SessionID != "sess-mine" {
				t.Fatalf("writer lease = %+v, %v; want session sess-mine", got, err)
			}
		})
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Session start takes the writer lease from the lease itself
func TestLeaseFromElsewhereKeepsWriterLease(t *testing.T) {
	// A recent lease from another host holds even though its PID means nothing here (#286), through session-start
	// and the prompt hooks (#287 D3); past the TTL it is taken.
	t.Setenv("ATEAM_TASK_LEASE_FILE", "")
	t.Setenv("ATEAM_SESSION_ID", "")
	t.Setenv("HC_TERMINAL_ID", "")
	t.Setenv("HERDR_ENV", "")
	for _, tc := range []struct {
		name      string
		age       time.Duration
		wantOwner string
	}{
		{"within ttl", time.Minute, "sess-far"},
		{"past ttl", time.Hour, "sess-mine"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			_ = os.MkdirAll(filepath.Join(dir, ".ateam"), 0o755)
			seen := time.Now().UTC().Add(-tc.age).Format(time.RFC3339)
			lease := `{"agent":"codex","session_id":"sess-far","pid":999999,"last_seen":"` + seen + `","host":"another-host-287","pid_ns":"pid:[1]"}`
			if err := os.WriteFile(state.WriterLeasePath(dir), []byte(lease), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := Handle(dir, "session-start", strings.NewReader(`{"session_id":"sess-mine"}`))
			if err != nil {
				t.Fatal(err)
			}
			warned := strings.Contains(out.AdditionalContext, "WARNING: another writer may be active (agent=codex, session=sess-far")
			if warned != (tc.wantOwner == "sess-far") {
				t.Fatalf("warning shown = %v, want %v:\n%s", warned, !warned, out.AdditionalContext)
			}
			if strings.Contains(out.AdditionalContext, "(exited)") || !strings.Contains(out.AdditionalContext, "pid=999999 (other host)") {
				t.Fatalf("writer line should name the place, not a PID status:\n%s", out.AdditionalContext)
			}
			for _, ev := range []string{"session-start", "before-prompt", "turn-end"} {
				if ev != "session-start" {
					if _, err := Handle(dir, ev, strings.NewReader(`{"session_id":"sess-mine","prompt":"go"}`)); err != nil {
						t.Fatal(err)
					}
				}
				got, err := state.ReadWriterLease(dir)
				if err != nil || got == nil || got.SessionID != tc.wantOwner {
					t.Fatalf("after %s writer lease = %+v, %v; want session %s", ev, got, err, tc.wantOwner)
				}
			}
		})
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
func TestCodexHookOutputCarriesOnlyHookSpecificOutput(t *testing.T) {
	// Codex rejects a top-level additionalContext ("hook returned invalid
	// session start JSON output", #513), so its stdout must decode strictly
	// into the documented nested shape and nothing else.
	type codexOracle struct {
		HookSpecificOutput struct {
			HookEventName     string `json:"hookEventName"`
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	cases := []struct {
		event, payload, wantEvent string
	}{
		{"session-start", `{"hook_event_name":"SessionStart","source":"startup"}`, "SessionStart"},
		{"before-prompt", `{"hook_event_name":"UserPromptSubmit","prompt":"/ponytail on"}`, "UserPromptSubmit"},
	}
	for _, tc := range cases {
		out, err := HandleWithAgent(t.TempDir(), tc.event, "codex", strings.NewReader(tc.payload))
		if err != nil {
			t.Fatalf("codex %s: %v", tc.event, err)
		}
		raw, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		var got codexOracle
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("codex %s stdout %s is not hookSpecificOutput only: %v", tc.event, raw, err)
		}
		if got.HookSpecificOutput.HookEventName != tc.wantEvent || !strings.Contains(got.HookSpecificOutput.AdditionalContext, "PONYTAIL MODE [on]") {
			t.Fatalf("codex %s stdout = %s, want hookEventName %s with the ladder", tc.event, raw, tc.wantEvent)
		}
	}

	// Claude and Gemini keep both keys (#513 leaves them unchanged).
	for _, agent := range []string{"claude", "gemini"} {
		out, err := HandleWithAgent(t.TempDir(), "session-start", agent, strings.NewReader(`{}`))
		if err != nil {
			t.Fatalf("%s session-start: %v", agent, err)
		}
		raw, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(raw, &keys); err != nil {
			t.Fatal(err)
		}
		if _, ok := keys["additionalContext"]; !ok || len(keys) != 2 || keys["hookSpecificOutput"] == nil {
			t.Fatalf("%s session-start stdout = %s, want additionalContext and hookSpecificOutput", agent, raw)
		}
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
func TestCodexPreCompactPrintsOnlySystemMessage(t *testing.T) {
	// Codex 0.171.0's pre-compact.command.output schema allows only continue,
	// stopReason, suppressOutput and systemMessage (additionalProperties false),
	// so a hookSpecificOutput there fails the hook (#519).
	type codexPreCompactOracle struct {
		SystemMessage string `json:"systemMessage"`
	}
	decodeCodex := func(t *testing.T, out Output) string {
		t.Helper()
		raw, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		var got codexPreCompactOracle
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("codex pre-compact stdout %s is not systemMessage only: %v", raw, err)
		}
		if !out.HasPayload() {
			t.Fatalf("codex pre-compact output %s would not be printed", raw)
		}
		return got.SystemMessage
	}

	dir := t.TempDir()
	headsDir := filepath.Join(dir, ".git", "refs", "heads")
	if err := os.MkdirAll(headsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(headsDir, "main"), []byte("9f11a42000000000000000000000000000000000\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Save path.
	out, err := HandleWithAgent(dir, "pre-compact", "codex", strings.NewReader(`{"hook_event_name":"PreCompact","session_id":"sess-codex"}`))
	if err != nil {
		t.Fatalf("codex pre-compact: %v", err)
	}
	if msg := decodeCodex(t, out); !strings.HasPrefix(msg, "Auto-handoff checkpoint saved before compaction:\nGoal: UNKNOWN — Auto-saved before context compaction") {
		t.Fatalf("codex pre-compact systemMessage = %q, want the saved checkpoint", msg)
	}

	// Held-slot path: another session's deliberate handoff in codex@main.
	st, err := state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	st.SetHandoff(state.Handoff{
		Goal:          "Session A deliberate goal",
		Addresses:     "branch main, SHA 9f11a42",
		DoneWhen:      "done",
		Agent:         "codex",
		Branch:        "main",
		CheckpointSHA: "9f11a42",
		SessionID:     "session-A",
	})
	if err := state.Save(dir, st); err != nil {
		t.Fatal(err)
	}
	out, err = HandleWithAgent(dir, "pre-compact", "codex", strings.NewReader(`{"hook_event_name":"PreCompact","session_id":"session-B"}`))
	if err != nil {
		t.Fatalf("codex pre-compact held slot: %v", err)
	}
	if msg := decodeCodex(t, out); msg != "No auto-handoff saved before compaction: handoff slot codex@main is held by session-A and was not overwritten. Reconcile via /pickup." {
		t.Fatalf("codex held-slot systemMessage = %q", msg)
	}

	// Gemini keeps both context keys on PreCompact (#519 leaves it unchanged); Claude prints nothing (#11,
	// TestClaudePreCompactSavesAndPrintsNothing).
	for _, agent := range []string{"gemini"} {
		out, err := HandleWithAgent(t.TempDir(), "pre-compact", agent, strings.NewReader(`{}`))
		if err != nil {
			t.Fatalf("%s pre-compact: %v", agent, err)
		}
		raw, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(raw, &keys); err != nil {
			t.Fatal(err)
		}
		if _, ok := keys["additionalContext"]; !ok || len(keys) != 2 || out.HookSpecific == nil || out.HookSpecific.HookEventName != "PreCompact" {
			t.Fatalf("%s pre-compact stdout = %s, want additionalContext and hookSpecificOutput PreCompact", agent, raw)
		}
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
// spec: openspec/specs/harness/spec.md#Requirement: Prune finished worktrees the caller owns
func TestSessionStartLatencyWithLeasedFinishedWorktrees(t *testing.T) {
	// #620: pickup's prune-candidate hint runs PruneVerdict for every finished worktree at session start, and
	// each one now reads its lease and classifies it (host name and PID namespace lookups). Time session-start
	// itself with worktrees that reach that check, half removable (lease's process exited here) and half kept
	// (an expired lease from another host).
	for _, k := range []string{"ATEAM_SESSION_ID", "CLAUDE_SESSION_ID", "CLAUDE_CODE_SESSION_ID", "CLAUDECODE", "CODEX_SESSION_ID", "GEMINI_SESSION_ID"} {
		t.Setenv(k, "")
	}
	t.Setenv("ATEAM_AGENT", "claude")
	root := t.TempDir()
	host, _ := os.Hostname()
	ns, _ := os.Readlink("/proc/self/ns/pid")
	proc := exec.Command("true")
	if err := proc.Run(); err != nil {
		t.Fatal(err)
	}
	exited := proc.Process.Pid
	if state.IsProcessAlive(exited) {
		t.Skipf("pid %d was reused", exited)
	}
	const worktrees = 12
	clean := false
	st := &state.State{}
	st.Git.Branch = "claude/here"
	st.Git.Worktrees = []state.Worktree{{Path: root, Branch: "main", Head: "99999999", Dirty: &clean}}
	for i := 0; i < worktrees; i++ {
		branch := "claude/done-" + strconv.Itoa(i)
		dir := filepath.Join(root, ".worktrees", "claude-done-"+strconv.Itoa(i))
		if err := os.MkdirAll(filepath.Join(dir, ".ateam"), 0o755); err != nil {
			t.Fatal(err)
		}
		lease := state.WriterLease{Agent: "claude", SessionID: "ended-" + strconv.Itoa(i), PID: exited, LastSeen: time.Now().Add(-2 * time.Hour), Host: host, PIDNamespace: ns}
		if i%2 == 1 {
			lease.Host = "another-host"
		}
		data, err := json.Marshal(lease)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(state.WriterLeasePath(dir), data, 0o644); err != nil {
			t.Fatal(err)
		}
		head := strconv.Itoa(10000000 + i)
		st.Git.Worktrees = append(st.Git.Worktrees, state.Worktree{Path: dir, Branch: branch, Head: head, Dirty: &clean, AheadCount: 1})
		st.Cards = append(st.Cards, state.BoardCard{ID: "GH-PR-" + strconv.Itoa(i+1), Number: i + 1, Type: "pr", Column: "done", Merged: true, Branch: branch, HeadSHA: head})
	}
	if err := state.Save(root, st); err != nil {
		t.Fatal(err)
	}

	out, err := Handle(root, "session-start", strings.NewReader(`{"session_id":"me"}`))
	if err != nil {
		t.Fatal(err)
	}
	// Assertion activation: the verdict reached both lease outcomes, so the timing covers the classifier.
	if got := strings.Count(out.AdditionalContext, ", prune candidate)"); got != worktrees/2 {
		t.Fatalf("prune candidates = %d, want %d (only the exited-here leases):\n%s", got, worktrees/2, out.AdditionalContext)
	}

	const iterations = 20
	start := time.Now()
	for i := 0; i < iterations; i++ {
		if _, err := Handle(root, "session-start", strings.NewReader(`{"session_id":"me"}`)); err != nil {
			t.Fatalf("session-start iteration %d: %v", i, err)
		}
	}
	avg := time.Since(start) / iterations
	t.Logf("session-start with %d leased finished worktrees: average %v (target <10ms, hard ceiling 100ms)", worktrees, avg)
	if avg > 100*time.Millisecond {
		t.Errorf("average session-start latency %v exceeds the 100ms hard ceiling (target <10ms)", avg)
	} else if avg > 10*time.Millisecond {
		t.Logf("average session-start latency %v exceeds the 10ms target (hard ceiling 100ms)", avg)
	}
}
