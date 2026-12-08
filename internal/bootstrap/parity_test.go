package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/c360studio/ateam/internal/state"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestAgentSetupParity(t *testing.T) {
	violations := CheckParity(repoRoot(t))
	if len(violations) > 0 {
		t.Fatalf("repo agent setup parity violations:\n- %s", strings.Join(violations, "\n- "))
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
// spec: openspec/specs/harness/spec.md#Requirement: Opt-in design track
func TestInitRepoAndParitySensitivity(t *testing.T) {
	dir := t.TempDir()
	res, err := InitRepo(context.Background(), dir, Options{})
	if err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	if len(res.Written) == 0 {
		t.Fatal("InitRepo wrote 0 files")
	}
	if v := CheckParity(dir); len(v) > 0 {
		t.Fatalf("InitRepo output failed CheckParity:\n- %s", strings.Join(v, "\n- "))
	}

	// Sensitivity checks: prove that breaking each invariant is detected.
	t.Run("CLAUDE.md drops @AGENTS.md", func(t *testing.T) {
		sub := t.TempDir()
		_, _ = InitRepo(context.Background(), sub, Options{})
		_ = os.WriteFile(filepath.Join(sub, "CLAUDE.md"), []byte("# Custom rules\n"), 0o644)
		requireViolation(t, CheckParity(sub), "CLAUDE.md", "@AGENTS.md")
	})

	t.Run("AGENTS.md exceeds 24000 bytes", func(t *testing.T) {
		sub := t.TempDir()
		_, _ = InitRepo(context.Background(), sub, Options{})
		_ = os.WriteFile(filepath.Join(sub, "AGENTS.md"), []byte(strings.Repeat("a", maxAgentsMDBytes)), 0o644)
		requireViolation(t, CheckParity(sub), "AGENTS.md", "24000")
	})

	t.Run("AGENTS.md and rules-index.md row count mismatch", func(t *testing.T) {
		sub := t.TempDir()
		_, _ = InitRepo(context.Background(), sub, Options{})
		data, _ := os.ReadFile(filepath.Join(sub, "AGENTS.md"))
		edited := strings.Replace(string(data), "| `verify` | Source passes the project's formatter, vet and linter with zero warnings (Go: `gofmt`, `go vet`, `revive`; Rust: `rustfmt`, `clippy`; Java: `./gradlew check` or `mvn verify`) | `Taskfile.yml` |\n", "", 1)
		_ = os.WriteFile(filepath.Join(sub, "AGENTS.md"), []byte(edited), 0o644)
		requireViolation(t, CheckParity(sub), "AGENTS.md", ".agents/rules-index.md", "1. Ponytail decision ladder and code discipline")
	})

	t.Run("Claude skill adapter contains copied checkbox", func(t *testing.T) {
		sub := t.TempDir()
		_, _ = InitRepo(context.Background(), sub, Options{})
		p := filepath.Join(sub, ".claude", "skills", "pickup", "SKILL.md")
		data, _ := os.ReadFile(p)
		_ = os.WriteFile(p, append(data, []byte("- [ ] copied item\n")...), 0o644)
		requireViolation(t, CheckParity(sub), ".claude/skills/pickup/SKILL.md", "checkbox")
	})

	t.Run("Gemini hook config missing context.fileName", func(t *testing.T) {
		sub := t.TempDir()
		_, _ = InitRepo(context.Background(), sub, Options{})
		p := filepath.Join(sub, ".gemini", "settings.json")
		data, _ := os.ReadFile(p)
		edited := strings.Replace(string(data), `"fileName": "AGENTS.md"`, `"fileName": "GEMINI.md"`, 1)
		_ = os.WriteFile(p, []byte(edited), 0o644)
		requireViolation(t, CheckParity(sub), ".gemini/settings.json: missing context.fileName AGENTS.md")
	})

	t.Run("Gemini hook config with only the top-level contextFileName", func(t *testing.T) {
		sub := t.TempDir()
		_, _ = InitRepo(context.Background(), sub, Options{})
		p := filepath.Join(sub, ".gemini", "settings.json")
		data, _ := os.ReadFile(p)
		if strings.Contains(string(data), "contextFileName") {
			t.Fatal("init wrote the top-level contextFileName that Gemini CLI ignores")
		}
		edited := strings.Replace(string(data), "\"context\": {\n    \"fileName\": \"AGENTS.md\"\n  },", `"contextFileName": "AGENTS.md",`, 1)
		if edited == string(data) {
			t.Fatal("init no longer writes the nested context.fileName this test rewrites")
		}
		_ = os.WriteFile(p, []byte(edited), 0o644)
		requireViolation(t, CheckParity(sub), ".gemini/settings.json: missing context.fileName AGENTS.md (Gemini CLI ignores the top-level contextFileName)")
	})

	t.Run("Placeholder protocol or canonical skill rejected", func(t *testing.T) {
		sub := t.TempDir()
		_, _ = InitRepo(context.Background(), sub, Options{})
		_ = os.WriteFile(filepath.Join(sub, ".agents", "protocol.md"), []byte("# Shared Work Protocol\n\nClarify, Claim, Merge, Close.\n"), 0o644)
		_ = os.WriteFile(filepath.Join(sub, ".agents", "skills", "handoff", "SKILL.md"), []byte("---\nname: handoff\n---\n# handoff\nFollow protocol.\n"), 0o644)
		requireViolation(t, CheckParity(sub), ".agents/protocol.md", ".agents/skills/handoff/SKILL.md")
	})

	t.Run("review-pr skill is shipped and guarded", func(t *testing.T) {
		for _, rel := range []string{".agents/skills/review-pr/SKILL.md", ".claude/skills/review-pr/SKILL.md", ".gemini/commands/review-pr.toml"} {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
				t.Fatalf("InitRepo did not write %s: %v", rel, err)
			}
		}
		shipped, _ := os.ReadFile(filepath.Join(dir, ".agents", "skills", "review-pr", "SKILL.md"))
		for _, marker := range []string{"reviewed-by:", "Reviewed at"} {
			sub := t.TempDir()
			_, _ = InitRepo(context.Background(), sub, Options{})
			p := filepath.Join(sub, ".agents", "skills", "review-pr", "SKILL.md")
			_ = os.WriteFile(p, []byte(strings.ReplaceAll(string(shipped), marker, "noted")), 0o644)
			requireViolation(t, CheckParity(sub), ".agents/skills/review-pr/SKILL.md", marker)
		}
	})

	t.Run("design skill and architect contract are shipped and guarded", func(t *testing.T) {
		for _, rel := range []string{".agents/skills/design/SKILL.md", ".claude/skills/design/SKILL.md", ".gemini/commands/design.toml"} {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
				t.Fatalf("InitRepo did not write %s: %v", rel, err)
			}
		}
		sub := t.TempDir()
		_, _ = InitRepo(context.Background(), sub, Options{})
		if err := os.Remove(filepath.Join(sub, ".agents", "skills", "design", "SKILL.md")); err != nil {
			t.Fatal(err)
		}
		requireViolation(t, CheckParity(sub), ".agents/skills/design/SKILL.md: missing canonical skill")
	})

	t.Run("Close rule copies match the repository text", func(t *testing.T) {
		// #120: the Close rule changed in the repository but not in the copies init writes.
		for _, c := range []struct{ rel, prefix string }{
			{"AGENTS.md", "| `review` | A PR archives"},
			{".agents/rules-index.md", "| `review` | A PR archives"},
			{".agents/protocol.md", "5. **Handoff or Land (Close):**"},
		} {
			shipped, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(c.rel)))
			repo, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(c.rel)))
			if err != nil {
				t.Fatal(err)
			}
			got, want := lineWithPrefix(string(shipped), c.prefix), lineWithPrefix(string(repo), c.prefix)
			if want == "" {
				t.Fatalf("%s in the repository has no line starting %q", c.rel, c.prefix)
			}
			if got != want {
				t.Fatalf("%s written by InitRepo differs from the repository line starting %q:\n got: %s\nwant: %s", c.rel, c.prefix, got, want)
			}
		}
	})

	t.Run("README.md hook event drift rejected", func(t *testing.T) {
		sub := t.TempDir()
		_, _ = InitRepo(context.Background(), sub, Options{})
		_ = os.WriteFile(filepath.Join(sub, "README.md"), []byte("# Repo\n- `ateam hook <event>` (`session-start`, `pre-tool`, `post-tool`, `stop`)\n"), 0o644)
		requireViolation(t, CheckParity(sub), "README.md", "before-prompt")
	})

	t.Run("Antigravity hooks.json missing --agent agy", func(t *testing.T) {
		sub := t.TempDir()
		_, _ = InitRepo(context.Background(), sub, Options{})
		p := filepath.Join(sub, ".agents", "hooks.json")
		data, _ := os.ReadFile(p)
		edited := strings.ReplaceAll(string(data), "--agent agy", "--agent gemini")
		_ = os.WriteFile(p, []byte(edited), 0o644)
		requireViolation(t, CheckParity(sub), ".agents/hooks.json", "--agent agy")
	})

	t.Run("Antigravity plugin mcp_config.json missing mcp entry", func(t *testing.T) {
		sub := t.TempDir()
		_, _ = InitRepo(context.Background(), sub, Options{})
		p := filepath.Join(sub, ".agents", "plugins", "ateam", "mcp_config.json")
		_ = os.WriteFile(p, []byte(`{"mcpServers":{}}`), 0o644)
		requireViolation(t, CheckParity(sub), ".agents/plugins/ateam/mcp_config.json", "expected enabled ateam stdio registration")
	})
}

func requireViolation(t *testing.T, violations []string, substrings ...string) {
	t.Helper()
	joined := strings.Join(violations, "\n")
	for _, sub := range substrings {
		if !strings.Contains(joined, sub) {
			t.Fatalf("expected violation containing %q, got:\n%s", sub, joined)
		}
	}
}

func writeGoMod(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestBuildProvenanceChecksOnlyTheAteamCheckout(t *testing.T) {
	const staleBuild, head = "ea0c7845a875", "9f11a42"
	tests := []struct {
		name    string
		goMod   *string
		wantApp bool
	}{
		{"ateam module", ptr("module github.com/c360studio/ateam\n\ngo 1.26\n"), true},
		{"module spelled C360Studio is a different path", ptr("module github.com/C360Studio/ateam\n"), false},
		{"header comment before module", ptr("// header\nmodule github.com/c360studio/ateam\n"), true},
		{"quoted ateam module", ptr("module \"github.com/c360studio/ateam\"\n"), true},
		{"foreign module", ptr("module example.com/adopter\n\ngo 1.26\n"), false},
		{"module sharing the ateam prefix", ptr("module github.com/c360studio/ateam-extras\n"), false},
		{"no go.mod", nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.goMod != nil {
				writeGoMod(t, dir, *tc.goMod)
			}
			if got := IsAteamCheckout(dir); got != tc.wantApp {
				t.Fatalf("IsAteamCheckout = %v, want %v", got, tc.wantApp)
			}
			label, got := BuildProvenanceStatus(context.Background(), dir, staleBuild, head, "")
			wantLabel := BuildProvenanceNotApplicable
			if tc.wantApp {
				wantLabel = "checked"
			}
			if label != wantLabel {
				t.Fatalf("BuildProvenanceStatus label = %q, want %q", label, wantLabel)
			}
			if tc.wantApp && (len(got) != 1 || !strings.Contains(got[0], "is not an ancestor of checkout HEAD")) {
				t.Fatalf("ateam checkout: want the not-an-ancestor warning, got %v", got)
			}
			if !tc.wantApp && len(got) != 0 {
				t.Fatalf("foreign checkout: want no build warning, got %v", got)
			}
		})
	}
}

func ptr(s string) *string { return &s }

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
// spec: openspec/specs/harness/spec.md#Requirement: OpenSpec queue and stray Hold detection
func TestDoctorBuildProvenanceAndDuplicateServeDetection(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeGoMod(t, dir, "module github.com/c360studio/ateam\n\ngo 1.26\n")
	// 1. Build provenance drift check:
	if _, v := BuildProvenanceStatus(ctx, dir, "ea0c7845a875", "9f11a42", ""); len(v) == 0 {
		t.Fatal("expected build provenance violation when build rev differs from HEAD")
	}
	if _, v := BuildProvenanceStatus(ctx, dir, "9f11a4200000", "9f11a42", ""); len(v) > 0 {
		t.Fatalf("expected matching build provenance to pass, got: %v", v)
	}
	for _, emptyRev := range []string{"", "dev", "unknown"} {
		_, v := BuildProvenanceStatus(ctx, dir, emptyRev, "9f11a42", "")
		if len(v) == 0 || !strings.Contains(v[0], "binary has no build provenance; build with task build") {
			t.Fatalf("expected missing build provenance warning for %q, got: %v", emptyRev, v)
		}
	}
	if got := FormatStaleBinaryWarning(t.TempDir(), "990e19c", "abad85b", ""); got != "binary 990e19c is behind HEAD abad85b; run task build" {
		t.Fatalf("FormatStaleBinaryWarning behind = %q, want %q", got, "binary 990e19c is behind HEAD abad85b; run task build")
	}

	// 1b. Completed unarchived OpenSpec change warning:
	doneDir := filepath.Join(dir, "openspec", "changes", "done-change")
	_ = os.MkdirAll(doneDir, 0o755)
	_ = os.WriteFile(filepath.Join(doneDir, "tasks.md"), []byte("## 1. Tasks\n\n- [x] 1.1 Finished task\n"), 0o644)
	if w := CheckUnarchivedOpenSpecChanges(dir); len(w) != 1 || !strings.Contains(w[0], "openspec/changes/done-change is completed (1/1 tasks) and not archived") {
		t.Fatalf("expected unarchived OpenSpec change warning, got: %v", w)
	}

	// 2. Duplicate ateam serve process parsing and detection:
	psOut := strings.Join([]string{
		"  PID COMMAND",
		"54395 bin/ateam serve --addr 127.0.0.1:8421",
		"77267 ./bin/ateam serve --addr :8420",
		"88123 /usr/local/bin/ateam hook session-start",
	}, "\n")
	procs := ParseRunningServeProcesses(psOut, 99999)
	if len(procs) != 2 {
		t.Fatalf("expected 2 running serve processes, got %d: %+v", len(procs), procs)
	}
	if v := CheckDuplicateServeProcesses(procs); len(v) == 0 || !strings.Contains(v[0], "54395") || !strings.Contains(v[0], "77267") {
		t.Fatalf("expected duplicate serve process violation listing both PIDs, got: %v", v)
	}
	if v := CheckDuplicateServeProcesses(procs[:1]); len(v) > 0 {
		t.Fatalf("expected single serve process not to report violation, got: %v", v)
	}

	// 3. Running ateam mcp process parsing and stale build warning:
	mcpPS := strings.Join([]string{
		"  PID COMMAND",
		"41001 ./bin/ateam mcp",
		"41002 /repo/bin/ateam mcp",
	}, "\n")
	mcpProcs := ParseRunningMCPProcesses(mcpPS, 99999, []state.MCPProcess{
		{PID: 41001, BuildCommit: "7606b7e"},
	}, "e37563b")
	if len(mcpProcs) != 2 || mcpProcs[0].BuildCommit != "7606b7e" || mcpProcs[1].BuildCommit != "e37563b" {
		t.Fatalf("unexpected parsed MCP processes: %+v", mcpProcs)
	}
	mcpWarnings := CheckRunningMCPProcesses(mcpProcs, "e37563b")
	if len(mcpWarnings) != 1 || !strings.Contains(mcpWarnings[0], "PID 41001, build 7606b7e") {
		t.Fatalf("expected stale MCP warning only for PID 41001, got: %v", mcpWarnings)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestReview65ReusedPIDIsNotMCP(t *testing.T) {
	// 1. Recorded PID 41001 was reused by a non-MCP command (/usr/bin/sleep 600):
	reusedNonMCP := strings.Join([]string{
		"  PID COMMAND",
		"41001 /usr/bin/sleep 600",
	}, "\n")
	if got := ParseRunningMCPProcesses(reusedNonMCP, 99999, []state.MCPProcess{
		{PID: 41001, BuildCommit: "abcdef0"},
	}, "unknown"); len(got) != 0 {
		t.Fatalf("expected reused non-MCP PID to be ignored, got: %+v", got)
	}

	// 2. Recorded PID 41001 was reused by a newer ateam mcp process whose lstart differs from StartedAt:
	oldStart := time.Date(2026, time.October, 20, 10, 0, 0, 0, time.Local).UTC()
	reusedMCP := "41001 Tue Oct 20 11:30:00 2026 ./bin/ateam mcp\n"
	got := ParseRunningMCPProcesses(reusedMCP, 99999, []state.MCPProcess{
		{PID: 41001, BuildCommit: "abcdef0", StartedAt: &oldStart},
	}, "unknown")
	if len(got) != 1 || got[0].BuildCommit != "unknown" {
		t.Fatalf("expected reused MCP PID with mismatched start time to fall back to unknown build, got: %+v", got)
	}

	// 3. Explicit unavailable warning when ps fails:
	emptyPathDir := t.TempDir()
	t.Setenv("PATH", emptyPathDir)
	procs, warnings := InspectRunningMCPProcesses(context.Background(), emptyPathDir, "b25a43f")
	if len(procs) != 0 || len(warnings) != 1 || !strings.Contains(warnings[0], "unable to inspect running ateam mcp processes via ps") {
		t.Fatalf("expected explicit ps unavailable warning, got procs=%+v warnings=%v", procs, warnings)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Lifecycle hook normalization under 10ms
// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestFilterAndCheckClientMCPProcesses(t *testing.T) {
	psTree := strings.Join([]string{
		"  PID  PPID STARTED                      COMMAND",
		"37111 79054 Tue Oct 20 12:00:00 2026 /Users/dev/.local/bin/claude",
		"37128 37111 Tue Oct 20 12:00:01 2026 ateam mcp",
		"37200 37111 Tue Oct 20 12:05:00 2026 /bin/sh -c ateam hook session-start",
		"37201 37200 Tue Oct 20 12:05:00 2026 ateam hook session-start",
		"72264 79054 Tue Oct 20 12:10:00 2026 /Users/dev/.local/bin/codex",
		"72369 72264 Tue Oct 20 12:10:01 2026 ./bin/ateam mcp",
	}, "\n")

	recorded := []state.MCPProcess{
		{PID: 72369, BuildCommit: "7606b7e"},
	}

	// Direct client PID (37111) only matches its own child MCP server (37128), not sibling session 72264's MCP server (72369).
	direct := FilterClientMCPProcesses(psTree, 37201, 37111, recorded, "unknown")
	if len(direct) != 1 || direct[0].PID != 37128 || direct[0].BuildCommit != "unknown" {
		t.Fatalf("FilterClientMCPProcesses direct clientPID = %+v, want [PID 37128 unknown]", direct)
	}

	// Shell wrapper PID (37200 /bin/sh) steps up to parent client 37111 and finds 37128.
	viaShell := FilterClientMCPProcesses(psTree, 37201, 37200, recorded, "unknown")
	if len(viaShell) != 1 || viaShell[0].PID != 37128 {
		t.Fatalf("FilterClientMCPProcesses via shell wrapper = %+v, want [PID 37128]", viaShell)
	}

	// Unrelated process (e.g. go test PID 90000) matches nothing.
	if unrelated := FilterClientMCPProcesses(psTree, 90001, 90000, recorded, "unknown"); len(unrelated) != 0 {
		t.Fatalf("expected 0 processes for unrelated clientPID, got %+v", unrelated)
	}

	// Format check: unknown and older build commits warn, matching HEAD does not.
	wUnknown := CheckClientMCPProcesses(direct, "990e19c")
	wantUnknown := "MCP server PID 37128 (build unknown) is older than HEAD; restart the client"
	if len(wUnknown) != 1 || wUnknown[0] != wantUnknown {
		t.Fatalf("CheckClientMCPProcesses unknown = %v, want [%q]", wUnknown, wantUnknown)
	}

	otherClient := FilterClientMCPProcesses(psTree, 99999, 72264, recorded, "unknown")
	wOlder := CheckClientMCPProcesses(otherClient, "990e19c")
	wantOlder := "MCP server PID 72369 (build 7606b7e) is older than HEAD; restart the client"
	if len(wOlder) != 1 || wOlder[0] != wantOlder {
		t.Fatalf("CheckClientMCPProcesses older = %v, want [%q]", wOlder, wantOlder)
	}

	if wCurrent := CheckClientMCPProcesses(otherClient, "7606b7e"); len(wCurrent) != 0 {
		t.Fatalf("expected 0 warnings when MCP build matches HEAD, got %v", wCurrent)
	}
}

func lineWithPrefix(text, prefix string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return ""
}

// spec: openspec/specs/harness/spec.md#Requirement: Two-tool MCP context budget
func TestDiskBuildStatusForDoctor(t *testing.T) {
	// #121: doctor reports the disk build, and warns when a binary exists but its build cannot be read.
	for _, tc := range []struct {
		name, script, want string
		warn               bool
	}{
		{"no binary", "", "absent", false},
		{"probe exits non-zero", "#!/bin/sh\nexit 1\n", "unreadable", true},
		{"probe names a build", "#!/bin/sh\necho 'ateam v0.1.0 (e37563b)'\n", "e37563b", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.script != "" {
				if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "bin", "ateam"), []byte(tc.script), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			label, warnings := DiskBuildStatus(context.Background(), dir)
			if label != tc.want || (len(warnings) > 0) != tc.warn {
				t.Fatalf("DiskBuildStatus = (%q, %q), want label %q and warning=%v", label, warnings, tc.want, tc.warn)
			}
		})
	}
}
