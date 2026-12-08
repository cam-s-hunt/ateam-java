package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/c360studio/ateam/internal/hook"
	"github.com/c360studio/ateam/internal/state"
)

// TestMain clears ATEAM_HOOK_SCOPE so a developer's exported knob does not change the doctor runs here, which
// inherit this environment, or let them read the developer's home directory.
func TestMain(m *testing.M) {
	// An agy shell's ANTIGRAVITY_* variables resolve the caller and session (#540); the tests that need them set them.
	// A Gitea Actions runner exports GITHUB_API_URL as its own API, which forge detection reads (#736).
	for _, k := range []string{"ATEAM_HOOK_SCOPE", "ANTIGRAVITY_AGENT", "ANTIGRAVITY_CONVERSATION_ID", "GITHUB_API_URL"} {
		if err := os.Unsetenv(k); err != nil {
			panic(err)
		}
	}
	os.Exit(m.Run())
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
// spec: openspec/specs/harness/spec.md#Requirement: OpenSpec queue and stray Hold detection
// spec: openspec/specs/harness/spec.md#Requirement: Bounded board reads
func TestCLISubcommands(t *testing.T) {
	if code := run([]string{"--help"}); code != 0 {
		t.Fatalf("run(--help) = %d, want 0", code)
	}
	if code := run([]string{"version"}); code != 0 {
		t.Fatalf("run(version) = %d, want 0", code)
	}
	// Doctor measures hook wall time internally. Measuring the race-instrumented
	// test binary adds instrumentation cost to that production latency gate.
	// Build/startup time is outside doctor's measurement; parity and its original
	// threshold still run against this repository, without relaxing the gate.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	binary := filepath.Join(t.TempDir(), "ateam-doctor")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.CommandContext(ctx, "go", "build", "-race=false", "-o", binary, ".")
	build.WaitDelay = time.Second
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build native doctor: %v\n%s", err, output)
	}
	cmd := exec.CommandContext(ctx, binary, "doctor", "--check")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("native doctor --check: %v\n%s", err, output)
	}
	if code, stderr := captureStderr(t, func() int { return run([]string{"bench", "--selftest"}) }); code != 1 || !strings.Contains(stderr, `unknown command "bench"`) {
		t.Fatalf("run(bench --selftest) = %d, %q; want 1 and unknown command: ateam bench is removed (#565)", code, stderr)
	}
	if code := run([]string{"state", "spec-check"}); code != 0 {
		t.Fatalf("run(state spec-check) = %d, want 0", code)
	}
	if code := run([]string{"state", "spec-queue"}); code != 0 {
		t.Fatalf("run(state spec-queue) = %d, want 0", code)
	}
	if code := run([]string{"unknown-subcommand"}); code == 0 {
		t.Fatalf("expected non-zero exit code for unknown subcommand")
	}

	// Review Finding #3: CLI runStateHandoff populates SessionID from ATEAM_SESSION_ID,
	// and a subsequent session-B pre-compact replaces rather than claims session-A's handoff.
	handoffDir := t.TempDir()
	t.Setenv("ATEAM_SESSION_ID", "cli-session-A")
	if code := runStateHandoff(handoffDir, []string{"--agent", "claude", "--goal", "CLI session A checkpoint", "--done-when", "verified", "--no-post"}); code != 0 {
		t.Fatalf("runStateHandoff = %d, want 0", code)
	}
	loaded, err := state.Load(handoffDir)
	if err != nil || loaded.LastHandoff == nil || loaded.LastHandoff.SessionID != "cli-session-A" || loaded.LastHandoff.Agent != "claude" {
		t.Fatalf("expected CLI handoff SessionID=cli-session-A Agent=claude, got %+v (err=%v)", loaded.LastHandoff, err)
	}
	if loaded.Handoffs["claude@main"] == nil {
		t.Fatalf("expected Handoffs[claude@main] to be populated, got %+v", loaded.Handoffs)
	}
	t.Setenv("ATEAM_SESSION_ID", "")
	compactOut, err := hook.HandleWithAgent(handoffDir, "pre-compact", "claude", strings.NewReader(`{"hook_event_name":"PreCompress","session_id":"cli-session-B"}`))
	if err != nil {
		t.Fatalf("hook.Handle pre-compact: %v", err)
	}
	if strings.Contains(compactOut.AdditionalContext, "CLI session A checkpoint") {
		t.Fatalf("session-B pre-compact preserved CLI session-A handoff:\n%s", compactOut.AdditionalContext)
	}
	if got := runStatePickup(handoffDir, []string{"--agent", "claude"}); got != 0 {
		t.Fatalf("runStatePickup(--agent claude) = %d, want 0", got)
	}
	if got := runStateBoard(handoffDir, []string{"--scope", "done", "--limit", "1"}); got != 0 {
		t.Fatalf("runStateBoard(--scope done --limit 1) = %d, want 0", got)
	}
	if got := runStateBoard(handoffDir, []string{"--scope", "closed"}); got != 1 {
		t.Fatalf("runStateBoard(--scope closed) = %d, want 1", got)
	}

	// Verify the recovery command advertised by stale forge-cache worktree output parses and succeeds through runState.
	dirtyFalse := false
	staleSt := &state.State{
		Mode:          state.ModeOn,
		BoardSyncedAt: time.Now().UTC().Add(-2 * time.Hour),
		Git: state.GitStatus{
			Branch:  "main",
			HeadSHA: "abad85b",
			Worktrees: []state.Worktree{
				{Path: handoffDir, Branch: "codex/feat", Head: "abad85b", Dirty: &dirtyFalse, AheadCount: 1},
			},
		},
	}
	staleSummary := state.BuildPickupSummary(staleSt)
	_, afterRun, ok := strings.Cut(staleSummary, "; run ateam ")
	if !ok {
		t.Fatalf("expected '; run ateam <cmd>' in stale worktree summary, got:\n%s", staleSummary)
	}
	cmdLine, _, _ := strings.Cut(afterRun, "\n")
	cmdFields := strings.Fields(cmdLine)
	if len(cmdFields) < 2 || cmdFields[0] != "state" {
		t.Fatalf("unexpected advertised command %q", cmdLine)
	}
	if got := runState(handoffDir, cmdFields[1:]); got != 0 {
		t.Fatalf("advertised recovery command %q exited with %d, want 0", cmdLine, got)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Dual-forge GitHub and Gitea state sync
// spec: openspec/specs/harness/spec.md#Requirement: Durable shared state and five-field handoff
func TestRecoveryCommandRefreshesSupplyingForge(t *testing.T) {
	now := time.Now().UTC()
	old := now.Add(-4 * time.Hour)
	wt := state.Worktree{Branch: "codex/gt-feature", Head: "1234567", AheadCount: 1}
	gh := state.ForgeConfig{Provider: state.ForgeGitHub, Owner: "test", Repo: "repo"}

	// Case 1: Inactive Gitea provider is reachable via httptest.Server -> recovery refreshes Gitea and clears (cache 4h).
	var giteaPullCalls atomic.Int32 // the sync fetches open and closed pulls concurrently
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/test/repo/issues":
			_ = json.NewEncoder(w).Encode([]map[string]any{})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/test/repo/pulls":
			giteaPullCalls.Add(1)
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"number":   12,
					"title":    "Gitea feature PR",
					"state":    "open",
					"draft":    false,
					"html_url": "http://gitea.local/test/repo/pulls/12",
					"head":     map[string]any{"ref": wt.Branch, "sha": wt.Head},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	gtLive := state.ForgeConfig{Provider: state.ForgeGitea, BaseURL: srv.URL, Owner: "test", Repo: "repo"}
	liveRoot := t.TempDir()
	stLive := &state.State{
		Mode:             state.ModeOn,
		Forge:            gh,
		Forges:           []state.ForgeConfig{gh, gtLive},
		ForgesConfigured: true,
		ForgeSyncedAt:    map[state.ForgeProvider]time.Time{state.ForgeGitHub: now, state.ForgeGitea: old},
		BoardSyncedAt:    now,
		Git:              state.GitStatus{Branch: "main", Worktrees: []state.Worktree{wt}},
		Cards:            []state.BoardCard{{ID: "GT-PR-12", Number: 12, Type: "pr", Forge: "gitea", Column: "in-progress", Branch: wt.Branch}},
	}
	summary := state.BuildPickupSummary(stLive)
	if !strings.Contains(summary, "open PR #12 (cache 4h)") {
		t.Fatalf("expected stale Gitea label before recovery, got:\n%s", summary)
	}
	_, recovery, ok := strings.Cut(summary, "; run ateam ")
	if !ok {
		t.Fatalf("expected recovery instruction in summary, got:\n%s", summary)
	}
	command, _, _ := strings.Cut(recovery, "\n")
	if err := state.Save(liveRoot, stLive); err != nil {
		t.Fatalf("Save(liveRoot): %v", err)
	}
	fields := strings.Fields(command)
	if code := runState(liveRoot, fields[1:]); code != 0 {
		t.Fatalf("recovery command %q failed with %d", command, code)
	}
	afterLive, err := state.Load(liveRoot)
	if err != nil {
		t.Fatalf("Load(liveRoot): %v", err)
	}
	if giteaPullCalls.Load() == 0 || !afterLive.SyncedAtFor(gtLive).After(old) {
		t.Fatalf("expected recovery %q to refresh Gitea (calls=%d, syncedAt=%v, old=%v)", command, giteaPullCalls.Load(), afterLive.SyncedAtFor(gtLive), old)
	}
	if gotStatus := afterLive.WorktreePRStatus(wt); gotStatus != "open PR #12" {
		t.Fatalf("expected fresh Gitea label %q after recovery, got %q", "open PR #12", gotStatus)
	}

	// Case 2: Inactive Gitea provider is unreachable -> recovery attempts Gitea and persists BoardSyncError.
	failRoot := t.TempDir()
	gtFail := state.ForgeConfig{Provider: state.ForgeGitea, BaseURL: "http://127.0.0.1:1", Owner: "test", Repo: "repo"}
	stFail := &state.State{
		Mode:             state.ModeOn,
		Forge:            gh,
		Forges:           []state.ForgeConfig{gh, gtFail},
		ForgesConfigured: true,
		ForgeSyncedAt:    map[state.ForgeProvider]time.Time{state.ForgeGitHub: now, state.ForgeGitea: old},
		BoardSyncedAt:    now,
		Git:              state.GitStatus{Branch: "main", Worktrees: []state.Worktree{wt}},
		Cards:            []state.BoardCard{{ID: "GT-PR-12", Number: 12, Type: "pr", Forge: "gitea", Column: "in-progress", Branch: wt.Branch}},
	}
	if err := state.Save(failRoot, stFail); err != nil {
		t.Fatalf("Save(failRoot): %v", err)
	}
	if code := runState(failRoot, fields[1:]); code != 0 {
		t.Fatalf("recovery command %q on unreachable forge exited %d, want 0", command, code)
	}
	afterFail, err := state.Load(failRoot)
	if err != nil {
		t.Fatalf("Load(failRoot): %v", err)
	}
	if afterFail.SyncedAtFor(gtFail).Equal(old) && afterFail.BoardSyncError == "" {
		t.Fatalf("advertised recovery %q succeeded without attempting the stale provider; label remains %q", command, afterFail.WorktreePRStatus(wt))
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Durable shared state and five-field handoff
func TestStateHandoffRefusesAnotherSessionsFreshHandoff(t *testing.T) {
	// #135: the CLI refuses with exit 2 and leaves the slot alone; --force replaces it.
	dir := t.TempDir()
	t.Setenv("ATEAM_SESSION_ID", "cli-A")
	if code := runStateHandoff(dir, []string{"--agent", "claude", "--goal", "goal A", "--no-post"}); code != 0 {
		t.Fatalf("session A handoff = %d, want 0", code)
	}
	t.Setenv("ATEAM_SESSION_ID", "cli-B")
	if code := runStateHandoff(dir, []string{"--agent", "claude", "--goal", "goal B", "--no-post"}); code != 2 {
		t.Fatalf("session B handoff over A = %d, want 2", code)
	}
	if st, _ := state.Load(dir); st.Handoffs["claude@main"] == nil || st.Handoffs["claude@main"].Goal != "goal A" {
		t.Fatalf("refused handoff changed the slot: %+v", st.Handoffs["claude@main"])
	}
	if code := runStateHandoff(dir, []string{"--agent", "claude", "--goal", "goal B", "--no-post", "--force"}); code != 0 {
		t.Fatalf("session B handoff --force = %d, want 0", code)
	}
	if st, _ := state.Load(dir); st.Handoffs["claude@main"].Goal != "goal B" {
		t.Fatalf("--force did not replace the slot: %+v", st.Handoffs["claude@main"])
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestInitFailureReportsBackups(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("# Mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A read-only skills directory needs no backups but fails init's mkdir after
	// the AGENTS.md backup.
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	skills := filepath.Join(root, ".agents", "skills")
	if err := os.MkdirAll(skills, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(skills, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(skills, 0o755) })
	code, stderr := captureStderr(t, func() int { return runInit(root, []string{"-dir", root, "-force"}) })
	if code == 0 {
		t.Fatal("runInit succeeded although .agents/skills is read-only")
	}
	backups, err := filepath.Glob(filepath.Join(root, "AGENTS.md.ateam-backup-*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups on disk = %v (%v), want one", backups, err)
	}
	want := "ateam init: backed up before failing: " + filepath.Base(backups[0])
	if !strings.Contains(stderr, want) {
		t.Fatalf("stderr = %q, want it to contain %q", stderr, want)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestInitRejectsPositionalPath(t *testing.T) {
	// `ateam init <dir>` once bootstrapped the current directory and ignored <dir> (#679).
	for _, tc := range []struct {
		name string
		args func(target string) []string
	}{
		{"path only", func(target string) []string { return []string{target} }},
		{"flag then path", func(target string) []string { return []string{"-force", target} }},
		{"dir then extra", func(target string) []string { return []string{"-dir", target, "extra"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, target := t.TempDir(), t.TempDir()
			args := tc.args(target)
			var code int
			var stdout string
			_, stderr := captureStderr(t, func() int {
				code, stdout = captureStdout(t, func() int { return runInit(root, args) })
				return code
			})
			if code != 2 || !strings.Contains(stderr, "ateam init: unexpected argument") || !strings.Contains(stderr, "use --dir <path>") {
				t.Fatalf("runInit(%q) = %d, stderr %q; want 2 and an unexpected-argument usage error", args, code, stderr)
			}
			if stdout != "" {
				t.Fatalf("runInit(%q) printed %q, want nothing", args, stdout)
			}
			for _, dir := range []string{root, target} {
				entries, err := os.ReadDir(dir)
				if err != nil || len(entries) != 0 {
					t.Fatalf("runInit(%q) left %d entries in %s (err %v), want none", args, len(entries), dir, err)
				}
			}
		})
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestInitNextStepsCodexTrustInMainCheckout(t *testing.T) {
	// Codex keys a linked worktree's hook approval to its main checkout (#529), so init must not ask for one per worktree (#617).
	root := t.TempDir()
	code, stdout := captureStdout(t, func() int { return runInit(root, []string{"-dir", root}) })
	if code != 0 {
		t.Fatalf("runInit = %d, want 0", code)
	}
	var out struct {
		NextSteps string `json:"next_steps"`
	}
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("init output is not JSON: %v\n%s", err, stdout)
	}
	want := "Codex runs project hooks only after you run codex in the main checkout and approve them, which covers its worktrees; each separate clone needs its own approval"
	if !strings.Contains(out.NextSteps, want) {
		t.Fatalf("next_steps = %q, want it to contain %q", out.NextSteps, want)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
func TestHookLatencyFindings(t *testing.T) {
	tests := []struct {
		name          string
		us            int64
		wantWarning   bool
		wantViolation bool
	}{
		{"within target", 10000, false, false},
		{"just over target", 10001, true, false},
		{"old 5ms target no longer warns", 6000, false, false},
		{"old 25ms ceiling no longer fails", 25001, true, false},
		{"at ceiling", 100000, true, false},
		{"over ceiling", 100001, true, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			warning, violation := hookLatencyFindings(tc.us)
			if (warning != "") != tc.wantWarning || (violation != "") != tc.wantViolation {
				t.Fatalf("hookLatencyFindings(%d) = (%q, %q), want warning=%v violation=%v", tc.us, warning, violation, tc.wantWarning, tc.wantViolation)
			}
		})
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Default-branch handoff freshness follows the remote tip
func TestStateHandoffBehindOriginMainDoesNotHoldSlot(t *testing.T) {
	// #210: session A hands off from an unpulled main; origin/main then moves. Session B's handoff goes through.
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "A")
	a := git("rev-parse", "HEAD")
	git("update-ref", "refs/remotes/origin/main", a)
	t.Setenv("ATEAM_SESSION_ID", "cli-A")
	if code := runStateHandoff(dir, []string{"--agent", "claude", "--goal", "goal A", "--no-post"}); code != 0 {
		t.Fatalf("session A handoff = %d, want 0", code)
	}
	t.Setenv("ATEAM_SESSION_ID", "cli-B")
	if code := runStateHandoff(dir, []string{"--agent", "claude", "--goal", "goal B", "--no-post"}); code != 2 {
		t.Fatalf("session B handoff while A is at origin/main = %d, want 2", code)
	}
	// A commit lands on origin/main (a PR merged on the forge); the local checkout is not pulled.
	b := git("commit-tree", "-p", a, "-m", "B", git("rev-parse", "HEAD^{tree}"))
	git("update-ref", "refs/remotes/origin/main", b)
	if code := runStateHandoff(dir, []string{"--agent", "claude", "--goal", "goal B", "--no-post"}); code != 0 {
		t.Fatalf("session B handoff after origin/main moved = %d, want 0", code)
	}
	if st, _ := state.Load(dir); st.Handoffs["claude@main"] == nil || st.Handoffs["claude@main"].Goal != "goal B" {
		t.Fatalf("slot after origin/main moved = %+v, want goal B", st.Handoffs["claude@main"])
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Default-branch handoff freshness follows the remote tip
func TestStateHandoffWarnsWithoutSessionID(t *testing.T) {
	for _, k := range []string{"ATEAM_SESSION_ID", "CLAUDE_SESSION_ID", "CLAUDE_CODE_SESSION_ID", "CODEX_SESSION_ID", "GEMINI_SESSION_ID"} {
		t.Setenv(k, "")
	}
	const warning = "warning: handoff written without a session id; it will hold slot claude@main against every session"
	dir := t.TempDir()
	code, stderr := captureStderr(t, func() int {
		return runStateHandoff(dir, []string{"--agent", "claude", "--goal", "goal", "--no-post"})
	})
	if code != 0 || !strings.Contains(stderr, warning) {
		t.Fatalf("id-less handoff = %d, stderr %q; want 0 and %q", code, stderr, warning)
	}
	code, stderr = captureStderr(t, func() int {
		return runStateHandoff(dir, []string{"--agent", "claude", "--session", "S", "--goal", "goal", "--no-post", "--force"})
	})
	if code != 0 || strings.Contains(stderr, "without a session id") {
		t.Fatalf("handoff with a session id = %d, stderr %q; want 0 and no warning", code, stderr)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Default-branch handoff freshness follows the remote tip
func TestStateHandoffResolvesAntigravityShell(t *testing.T) {
	// #540: agy's tool shell sets ANTIGRAVITY_AGENT=1 and ANTIGRAVITY_CONVERSATION_ID; a CLI handoff there
	// must land in agy@<branch> under that id, not warn and hold the slot against every session.
	for _, k := range []string{"ATEAM_AGENT", "ATEAM_SESSION_ID", "CLAUDE_SESSION_ID", "CLAUDE_CODE_SESSION_ID", "CLAUDECODE", "CODEX_SESSION_ID", "GEMINI_SESSION_ID", "HC_TERMINAL_ID", "HERDR_ENV", "HERDR_PANE_ID"} {
		t.Setenv(k, "")
	}
	t.Setenv("ANTIGRAVITY_AGENT", "1")
	t.Setenv("ANTIGRAVITY_CONVERSATION_ID", "conv-540")
	dir := t.TempDir()
	code, stderr := captureStderr(t, func() int {
		return runStateHandoff(dir, []string{"--goal", "agy goal", "--no-post"})
	})
	if code != 0 || strings.Contains(stderr, "without a session id") {
		t.Fatalf("agy shell handoff = %d, stderr %q; want 0 and no session warning", code, stderr)
	}
	st, err := state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if h := st.Handoffs["agy@main"]; h == nil || h.SessionID != "conv-540" || h.Goal != "agy goal" {
		t.Fatalf("agy@main = %+v (slots %v), want goal %q from session conv-540", h, slotKeys(st), "agy goal")
	}

	// ATEAM_AGENT and ATEAM_SESSION_ID still win over the host's own variables.
	t.Setenv("ATEAM_AGENT", "codex")
	t.Setenv("ATEAM_SESSION_ID", "ateam-s")
	if code := runStateHandoff(dir, []string{"--goal", "override goal", "--no-post"}); code != 0 {
		t.Fatalf("override handoff = %d, want 0", code)
	}
	if st, _ = state.Load(dir); st.Handoffs["codex@main"] == nil || st.Handoffs["codex@main"].SessionID != "ateam-s" {
		t.Fatalf("codex@main = %+v (slots %v), want session ateam-s", st.Handoffs["codex@main"], slotKeys(st))
	}
}

func slotKeys(st *state.State) []string {
	keys := make([]string, 0, len(st.Handoffs))
	for k := range st.Handoffs {
		keys = append(keys, k)
	}
	return keys
}

// spec: openspec/specs/harness/spec.md#Requirement: Durable shared state and five-field handoff
func TestStateHelpIsReadOnly(t *testing.T) {
	subcommands := []string{"status", "board", "pickup", "handoff", "read-handoff", "holds", "debt", "spec-queue", "spec-check", "sync", "mode"}
	for _, arg := range []string{"--help", "-h", "help"} {
		t.Run(arg, func(t *testing.T) {
			root := t.TempDir()
			code, out := captureStdout(t, func() int { return runState(root, []string{arg}) })
			if code != 0 {
				t.Fatalf("runState(%q) = %d, want 0", arg, code)
			}
			for _, sub := range subcommands {
				if !strings.Contains(out, "\n  "+sub+" ") {
					t.Errorf("runState(%q) usage does not list %q:\n%s", arg, sub, out)
				}
			}
			if _, err := os.Stat(filepath.Join(root, ".ateam")); !os.IsNotExist(err) {
				t.Fatalf("runState(%q) touched .ateam (stat err %v), want no state written", arg, err)
			}
		})
	}

	root := t.TempDir()
	code, stderr := captureStderr(t, func() int { return runState(root, []string{"nope"}) })
	if code != 1 {
		t.Fatalf("runState(nope) = %d, want 1", code)
	}
	if !strings.Contains(stderr, `unknown subcommand "nope"`) || !strings.Contains(stderr, "ateam state --help") {
		t.Fatalf("runState(nope) stderr = %q, want the unknown subcommand and the help path", stderr)
	}
}

// spec: harness / Milestone-scoped next issue
func TestStateNextRejectsUnknownArguments(t *testing.T) {
	for _, tc := range []struct {
		args       []string
		wantCode   int
		wantStderr string
	}{
		{[]string{"next", "--bogus"}, 2, "flag provided but not defined: -bogus"},
		{[]string{"next", "-milestone"}, 2, "flag needs an argument: -milestone"},
		{[]string{"next", "extra"}, 2, `unexpected argument "extra"`},
		{[]string{"next", "--milestone", "v1", "extra"}, 2, `unexpected argument "extra"`},
		{[]string{"next", "--help"}, 0, "-milestone"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			root := t.TempDir()
			var code int
			var stdout string
			_, stderr := captureStderr(t, func() int {
				code, stdout = captureStdout(t, func() int { return runState(root, tc.args) })
				return code
			})
			if code != tc.wantCode || !strings.Contains(stderr, tc.wantStderr) {
				t.Fatalf("runState(%q) = %d, stderr %q; want %d and %q", tc.args, code, stderr, tc.wantCode, tc.wantStderr)
			}
			if stdout != "" {
				t.Fatalf("runState(%q) printed %q, want no next issue", tc.args, stdout)
			}
			// Arguments are checked before any sync, so a typo writes no state.
			if _, err := os.Stat(filepath.Join(root, ".ateam")); !os.IsNotExist(err) {
				t.Fatalf("runState(%q) touched .ateam (stat err %v)", tc.args, err)
			}
		})
	}
}

// spec: harness / Milestone-scoped next issue
func TestStateNextUnresolvedMilestoneFails(t *testing.T) {
	gh := state.ForgeConfig{Provider: state.ForgeGitHub, Owner: "o", Repo: "r"}
	desc := "Order: #4"
	for _, tc := range []struct {
		milestone string
		wantCode  int
		wantOut   string
	}{
		{"nope", 1, "next: none (no such milestone: nope)\n"},
		{"v1", 1, `next: none (ambiguous milestone: v1 matches "v1 a", "v1 b")` + "\n"},
		{"v1 a", 0, "milestone: v1 a\nnext: #4 issue 4\n"},
		{"v2", 0, "milestone: v2 empty\nnext: none (no open issue in milestone)\n"},
	} {
		t.Run(tc.milestone, func(t *testing.T) {
			root := t.TempDir()
			st := &state.State{
				Mode:             state.ModeOn,
				Forge:            gh,
				Forges:           []state.ForgeConfig{gh},
				ForgesConfigured: true,
				ForgeSyncedAt:    map[state.ForgeProvider]time.Time{state.ForgeGitHub: time.Now()},
				BoardSyncedAt:    time.Now(),
				Cards: []state.BoardCard{
					{ID: "GH-4", Number: 4, Type: "issue", Forge: "github", Column: "todo", Title: "issue 4", Milestone: "v1 a", MilestoneDescription: desc},
					{ID: "GH-5", Number: 5, Type: "issue", Forge: "github", Column: "todo", Title: "issue 5", Milestone: "v1 b", MilestoneDescription: "Order: #5"},
				},
			}
			st.SetForgeMilestones(state.ForgeGitHub, []state.MilestoneCount{{Title: "v1 a"}, {Title: "v1 b"}, {Title: "v2 empty"}}, nil)
			if err := state.Save(root, st); err != nil {
				t.Fatal(err)
			}
			code, out := captureStdout(t, func() int { return runState(root, []string{"next", "--milestone", tc.milestone}) })
			if code != tc.wantCode || out != tc.wantOut {
				t.Fatalf("next --milestone %q = %d, %q; want %d, %q", tc.milestone, code, out, tc.wantCode, tc.wantOut)
			}
		})
	}
}

func captureStdout(t *testing.T, run func() int) (int, string) {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdout
	os.Stdout = file
	defer func() { os.Stdout = previous }()
	code := run()
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return code, string(data)
}

// captureStderr runs run with os.Stderr redirected and returns its exit code and what it wrote there.
func captureStderr(t *testing.T, run func() int) (int, string) {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = file
	defer func() { os.Stderr = previous }()
	code := run()
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return code, string(data)
}

// spec: openspec/specs/harness/spec.md#Requirement: Inline shortcut inventory
func TestRunStateDebtWarnsOnMissingTrigger(t *testing.T) {
	root := t.TempDir()
	src := "package x\n\n// shortcut: has a trigger, revisit when it breaks\nvar a = 1\n\n// shortcut: no trigger; only a semicolon\nvar b = 2\n"
	if err := os.WriteFile(filepath.Join(root, "x.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr string
	code, stdout := captureStdout(t, func() int {
		c, errOut := captureStderr(t, func() int { return runStateDebt(root) })
		stderr = errOut
		return c
	})
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(stdout), &items); err != nil {
		t.Fatalf("stdout is not the JSON inventory: %v\n%s", err, stdout)
	}
	if len(items) != 2 {
		t.Fatalf("inventory lists %d items, want both shortcuts: %s", len(items), stdout)
	}
	want := `ateam state debt: warning: x.go:6: shortcut has no revisit trigger; write "<the limit>, <when to upgrade>"` + "\n"
	if stderr != want {
		t.Fatalf("stderr = %q, want only the line-6 warning %q", stderr, want)
	}
}
