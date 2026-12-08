package testspec

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const legacyGo = `package p

import "testing"

func TestLegacyA(t *testing.T) {
	_ = 1
}

func TestLegacyB(t *testing.T) {}

// spec: openspec/specs/demo/spec.md#Requirement: Old
func TestLegacyC(t *testing.T) {}

// spec: bad_legacy_citation
func TestLegacyMalformed(t *testing.T) {
	_ = 4
}

// aip:verifies DEV-001.1
func TestLegacySpacedAIP(t *testing.T) {
	_ = 5
}

//aip:verifies
func TestLegacyEmptyAIP(t *testing.T) {
	_ = 6
}
`

const legacyVitest = `import { it } from 'vitest';
it('legacy', () => {
  const x = 1;
});
it('other', () => {});
`

// legacyNode imports another runner's test, an unsupported test wrapper (#351).
const legacyNode = "import { test } from 'node:test';\ntest('n', () => {\n  const y = 1;\n});\n"

const legacyPlaywright = "import { test } from '@playwright/test';\ntest('p', async () => {\n  const z = 1;\n});\ntest('q', async () => {});\n"

// legacyFixture and legacyFixtureSpec: a cited test importing a fixtures module (#730 review).
const legacyFixture = "export { test } from '@playwright/test';\n"

const legacyFixtureSpec = "import { test } from './fx';\n" + citation + "test('f', async () => {});\n"

const nodeWrapper = "ui/node.test.ts:1: unsupported test wrapper: test from 'node:test'; import test from vitest or @playwright/test, or from a repository-relative module exporting test.extend(...)\n"

const legacySpaced = "package p\n\nimport \"testing\"\n\nfunc TestSpaced(t *testing.T) {\n\t_ = 1\n}\n"

// legacyPayload holds a raw string whose edited line can print as a +++ file header.
const legacyPayload = "package p\n\nimport \"testing\"\n\nvar fixture = `\nold text\n`\n\nfunc TestPayload(t *testing.T) {\n\t_ = 1\n}\n"

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// brownfield returns a repository whose main branch holds uncited legacy tests,
// checked out on a feature branch with no changes yet.
func brownfield(t *testing.T) string {
	t.Helper()
	root := fixture(t, "", "### Requirement: Works\n\n### Requirement: Old\n")
	if err := os.Remove(filepath.Join(root, "sample_test.go")); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, root, map[string]string{"legacy_test.go": legacyGo, "ui/legacy.test.ts": legacyVitest, "ui/node.test.ts": legacyNode, "ui/e2e/legacy.spec.ts": legacyPlaywright, "ui/e2e/fx.ts": legacyFixture, "ui/e2e/fx.spec.ts": legacyFixtureSpec, ".gitignore": "node_modules\n",
		"some tests/legacy space_test.go": legacySpaced, "payload_test.go": legacyPayload})
	git(t, root, "init", "-q", "-b", "main")
	git(t, root, "add", ".")
	git(t, root, "commit", "-q", "-m", "legacy")
	git(t, root, "checkout", "-q", "-b", "feature")
	return root
}

func linkTypeScript(t *testing.T, root string) {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Clean(filepath.Join(cwd, "../../ui/node_modules")), filepath.Join(root, "ui/node_modules")); err != nil {
		t.Fatal(err)
	}
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Diff-scoped attribution
func TestBaseScope(t *testing.T) {
	cited := "package p\n\nimport \"testing\"\n\n" + citation + "func TestNew(t *testing.T) {}\n"
	uncited := "package p\n\nimport \"testing\"\n\nfunc TestNew(t *testing.T) {}\n"
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, root string)
		want   string // exact Format output; "" means the gate passes
	}{
		{"cited new test passes over uncited legacy", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"new_test.go": cited})
			git(t, root, "add", ".")
			git(t, root, "commit", "-q", "-m", "new")
		}, ""},
		{"committed uncited new test fails", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"new_test.go": uncited})
			git(t, root, "add", ".")
			git(t, root, "commit", "-q", "-m", "new")
		}, "new_test.go:5: TestNew: missing spec citation\n"},
		{"untracked uncited test file fails", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"new_test.go": uncited})
		}, "new_test.go:5: TestNew: missing spec citation\n"},
		{"uncommitted edit inside a legacy body fails only that test", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"legacy_test.go": strings.Replace(legacyGo, "_ = 1", "_ = 2", 1)})
		}, "legacy_test.go:5: TestLegacyA: missing spec citation\n"},
		{"edited legacy test with malformed spec citation fails only that test", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"legacy_test.go": strings.Replace(legacyGo, "_ = 4", "_ = 40", 1)})
		}, "legacy_test.go:14: TestLegacyMalformed: malformed spec citation\n"},
		{"edited legacy test with spaced aip directive fails only that test", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"legacy_test.go": strings.Replace(legacyGo, "_ = 5", "_ = 50", 1)})
		}, "legacy_test.go:19: TestLegacySpacedAIP: write //aip:verifies without a space\n"},
		{"edited legacy test with empty aip directive fails only that test", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"legacy_test.go": strings.Replace(legacyGo, "_ = 6", "_ = 60", 1)})
		}, "legacy_test.go:24: TestLegacyEmptyAIP: aip:verifies names no scenario IDs\n"},
		{"removing a legacy citation fails", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"legacy_test.go": strings.Replace(legacyGo, "// spec: openspec/specs/demo/spec.md#Requirement: Old\n", "", 1)})
		}, "legacy_test.go:11: TestLegacyC: missing spec citation\n"},
		{"edited Vitest legacy body fails only that test", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"ui/legacy.test.ts": strings.Replace(legacyVitest, "const x = 1", "const x = 2", 1)})
		}, "ui/legacy.test.ts:2: legacy: missing spec citation\n"},
		{"edited Playwright legacy body fails only that test", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"ui/e2e/legacy.spec.ts": strings.Replace(legacyPlaywright, "const z = 1", "const z = 2", 1)})
		}, "ui/e2e/legacy.spec.ts:2: p: missing spec citation\n"},
		{"edited file importing another runner's test reports the wrapper", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"ui/node.test.ts": strings.Replace(legacyNode, "const y = 1", "const y = 2", 1)})
		}, nodeWrapper},
		{"untracked file importing another runner's test reports the wrapper", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"ui/new.test.ts": legacyNode})
		}, strings.Replace(nodeWrapper, "node.test.ts", "new.test.ts", 1)},
		{"broken fixtures module fails its untouched importing test", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"ui/e2e/fx.ts": legacyFixture + "const broken = ;\n"})
		}, "ui/e2e/fx.spec.ts:1: parse error in imported module ui/e2e/fx.ts:2: Expression expected.\n"},
		{"context coalesced by diff.interHunkContext stays out of scope", func(t *testing.T, root string) {
			git(t, root, "config", "diff.interHunkContext", "10")
			edited := strings.Replace(legacyGo, "_ = 1", "_ = 2", 1)
			edited = strings.Replace(edited, "func TestLegacyC(t *testing.T) {}", "func TestLegacyC(t *testing.T) { _ = 3 }", 1)
			writeFiles(t, root, map[string]string{"legacy_test.go": edited})
		}, "legacy_test.go:5: TestLegacyA: missing spec citation\n"},
		{"edit in a path with spaces fails", func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"some tests/legacy space_test.go": strings.Replace(legacySpaced, "_ = 1", "_ = 2", 1)})
		}, "some tests/legacy space_test.go:5: TestSpaced: missing spec citation\n"},
		{"header-looking payload does not hide a later edit", func(t *testing.T, root string) {
			edited := strings.Replace(strings.Replace(legacyPayload, "old text", "++ b/other_test.go", 1), "_ = 1", "_ = 2", 1)
			writeFiles(t, root, map[string]string{"payload_test.go": edited})
		}, "payload_test.go:9: TestPayload: missing spec citation\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := brownfield(t)
			linkTypeScript(t, root)
			tc.change(t, root)
			ds, err := Check(context.Background(), root, "main")
			if err != nil {
				t.Fatal(err)
			}
			if got := Format(ds); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}

	t.Run("dangling citation on an untouched legacy test fails", func(t *testing.T) {
		root := brownfield(t)
		linkTypeScript(t, root)
		writeFiles(t, root, map[string]string{"openspec/specs/demo/spec.md": "### Requirement: Works\n"})
		ds, err := Check(context.Background(), root, "main")
		if err != nil {
			t.Fatal(err)
		}
		if len(ds) != 1 || ds[0].File != "legacy_test.go" || ds[0].Line != 11 || !strings.HasPrefix(ds[0].Message, "TestLegacyC: ") || strings.Contains(ds[0].Message, "missing spec citation") {
			t.Fatalf("want one unresolved citation on TestLegacyC, got %q", Format(ds))
		}
	})

	t.Run("full scope still reports every legacy test", func(t *testing.T) {
		root := brownfield(t)
		linkTypeScript(t, root)
		ds, err := Check(context.Background(), root, "")
		if err != nil {
			t.Fatal(err)
		}
		want := "legacy_test.go:5: TestLegacyA: missing spec citation\nlegacy_test.go:9: TestLegacyB: missing spec citation\n" +
			"legacy_test.go:14: TestLegacyMalformed: malformed spec citation\n" +
			"legacy_test.go:19: TestLegacySpacedAIP: write //aip:verifies without a space\n" +
			"legacy_test.go:24: TestLegacyEmptyAIP: aip:verifies names no scenario IDs\n" +
			"payload_test.go:9: TestPayload: missing spec citation\nsome tests/legacy space_test.go:5: TestSpaced: missing spec citation\n" +
			"ui/e2e/legacy.spec.ts:2: p: missing spec citation\nui/e2e/legacy.spec.ts:5: q: missing spec citation\n" +
			"ui/legacy.test.ts:2: legacy: missing spec citation\nui/legacy.test.ts:5: other: missing spec citation\n" + nodeWrapper
		if got := Format(ds); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	})
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Diff-scoped attribution
func TestBaseRefusals(t *testing.T) {
	root := brownfield(t)
	shallow := filepath.Join(t.TempDir(), "shallow")
	git(t, root, "commit", "-q", "--allow-empty", "-m", "feature")
	git(t, root, "checkout", "-q", "main")
	git(t, root, "commit", "-q", "--allow-empty", "-m", "main moves")
	git(t, root, "checkout", "-q", "feature")
	git(t, filepath.Dir(shallow), "clone", "-q", "--depth", "1", "--no-single-branch", "--branch", "feature", "file://"+root, shallow)
	for name, tc := range map[string]struct {
		root, base, want string
	}{
		"unknown ref":         {root, "no-such-branch", "does not resolve"},
		"option-shaped ref":   {root, "--output=x", "cannot start with '-'"},
		"shallow clone":       {shallow, "origin/main", "no merge base"},
		"not a git work tree": {fixture(t, "package p\n", "### Requirement: Works\n"), "main", "does not resolve"},
	} {
		t.Run(name, func(t *testing.T) {
			ds, err := Check(context.Background(), tc.root, tc.base)
			if err == nil || !strings.Contains(err.Error(), tc.want) || ds != nil {
				t.Fatalf("want error containing %q and no diagnostics, got %v, %q", tc.want, err, Format(ds))
			}
		})
	}
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Diff-scoped attribution
func TestParseHunks(t *testing.T) {
	patch := "diff --git a/x_test.go b/x_test.go\n--- a/x_test.go\n+++ b/x_test.go\n" +
		"@@ -3 +3 @@ func A\n-a\n+b\n" + // one line, no count
		"@@ -7,2 +7,0 @@\n-c\n-d\n" + // deletion-only: marks the line after the deletion point
		"@@ -20,0 +18,2 @@\n+e\n+f\n" + // pure addition
		"diff --git a/gone_test.go b/gone_test.go\n--- a/gone_test.go\n+++ /dev/null\n@@ -1,3 +0,0 @@\n-x\n-y\n-z\n"
	got, err := parseHunks(patch)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]lineSet{"x_test.go": {lines: map[int]bool{3: true, 8: true, 18: true, 19: true}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	// A hunk line that reads as a file header stays payload, and git's separator tab
	// after a name containing a space is not part of the name.
	payload := "diff --git a/p_test.go b/p_test.go\n--- a/p_test.go\n+++ b/p_test.go\n" +
		"@@ -6 +6 @@\n-old text\n+++ b/other_test.go\n@@ -10 +10 @@\n-\t_ = 1\n+\t_ = 2\n" +
		"diff --git a/q r_test.go b/q r_test.go\n--- a/q r_test.go\t\n+++ b/q r_test.go\t\n@@ -1 +1 @@\n-a\n+b\n"
	payload += "diff --git a/c_test.go b/c_test.go\n--- a/c_test.go\n+++ b/c_test.go\n" +
		"@@ -3,5 +3,5 @@\n-a\n+b\n \n c\n \n-d\n+e\n" // context lines between two edits are not changes
	got, err = parseHunks(payload)
	if err != nil {
		t.Fatal(err)
	}
	want = map[string]lineSet{"p_test.go": {lines: map[int]bool{6: true, 10: true}}, "q r_test.go": {lines: map[int]bool{1: true}}, "c_test.go": {lines: map[int]bool{3: true, 7: true}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("payload: got %v want %v", got, want)
	}
	for _, bad := range []string{
		"+++ b/x_test.go\n@@ -1 +1 @@\n-a\n", // truncated body
		"+++ b/x_test.go\n@@ -1 +x,2 @@\n",
		"+++ b/x_test.go\n@@ -1\n",
		"+++ \"b/tab\\tname_test.go\"\n",
	} {
		if _, err := parseHunks(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

// Java positions and git hunks share LF coordinates, so lone CRs before a test cannot shift an edited test out of
// --base scope (a false negative) or shift an unrelated edit into another test (a false positive). Wrong behavior:
// counting each lone CR as a line, which moved every later declaration past git's hunk (#11, review round 1).
// spec: openspec/specs/test-attribution/spec.md#Requirement: Diff-scoped attribution
// spec: test-attribution / Java line terminators and identifiers
func TestBaseScopeJavaLoneCR(t *testing.T) {
	legacy := "class A {\r// one\r// two\r// three\r// four\r\n" +
		"  @Test\n  void a() {\n    int x = 1;\n  }\n" +
		"  @Test\n  void b() {\n    int y = 1;\n  }\n" +
		"\r" + citation[:len(citation)-1] + "\r  @Test\r  void c() {\r    int z = 1;\r  }\n}\n"
	for _, tc := range []struct{ name, from, to, want string }{
		{"edited test after lone CRs is in scope", "int x = 1;", "int x = 2;", "A.java:3: A.a: missing spec citation\n"},
		{"edit in one test does not select another", "int y = 1;", "int y = 2;", "A.java:7: A.b: missing spec citation\n"},
		{"cited CR-only test passes when edited", "int z = 1;", "int z = 2;", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, "", "### Requirement: Works\n")
			if err := os.Remove(filepath.Join(root, "sample_test.go")); err != nil {
				t.Fatal(err)
			}
			writeFiles(t, root, map[string]string{"A.java": legacy})
			git(t, root, "init", "-q", "-b", "main")
			git(t, root, "add", ".")
			git(t, root, "commit", "-q", "-m", "legacy")
			git(t, root, "checkout", "-q", "-b", "feature")
			writeFiles(t, root, map[string]string{"A.java": strings.Replace(legacy, tc.from, tc.to, 1)})
			ds, err := Check(context.Background(), root, "main")
			if err != nil {
				t.Fatal(err)
			}
			if got := Format(ds); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}
