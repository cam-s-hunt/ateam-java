package testspec

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

const citation = "// spec: openspec/specs/demo/spec.md#Requirement: Works\n"

func fixture(t *testing.T, source, spec string) string {
	t.Helper()
	root := t.TempDir()
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{"sample_test.go": source, "openspec/specs/demo/spec.md": spec} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
func TestGoAttribution(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"missing", "package p\nfunc TestWorks(t *testing.T) {}", "sample_test.go:2: TestWorks: missing spec citation"},
		{"valid", "package p\n" + citation + "func TestWorks(t *testing.T) {}", ""},
		{"gap", "package p\n" + citation + "\nfunc TestWorks(t *testing.T) {}", "missing spec citation"},
		{"malformed sibling", "package p\n" + citation + "// spec: bad\nfunc TestWorks(t *testing.T) {}", "malformed spec citation"},
		{"fixture", "package p\nvar fixture = `func TestFake(t *testing.T) {}`", ""},
		{"main and helper", "package p\nfunc TestMain(m *testing.M) {}\nfunc Testhelper() {}", ""},
		{"fuzz", "package p\nfunc FuzzWorks(f *testing.F) {}", "FuzzWorks: missing spec citation"},
		{"non executable example", "package p\nfunc ExampleWorks() {}", ""},
		{"executable example", "package p\nfunc ExampleWorks() {\n// Output: ok\n}", "ExampleWorks: missing spec citation"},
		{"whole file example", "package p\nvar value = 1\nfunc Example() {\n// Output: ok\n}", "Example: missing spec citation"},
		{"parse error", "package p\nfunc TestBroken(", "parse Go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, tc.source, "### Requirement: Works\n")
			ds, err := Check(context.Background(), root, "")
			if err != nil {
				t.Fatal(err)
			}
			got := Format(ds)
			if tc.want == "" && got != "" || tc.want != "" && !strings.Contains(got, tc.want) {
				t.Fatalf("attribution verdict: got %q want %q", got, tc.want)
			}
		})
	}
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Safe requirement resolution
func TestReferenceRefusals(t *testing.T) {
	for _, tc := range []struct{ name, ref, spec, want string }{
		{"missing", "openspec/specs/demo/spec.md#Requirement: Absent", "### Requirement: Works\n", "requirement resolves 0 times"},
		{"duplicate", "openspec/specs/demo/spec.md#Requirement: Works", "### Requirement: Works\n### Requirement: Works\n", "requirement resolves 2 times"},
		{"traversal", "openspec/specs/../demo/spec.md#Requirement: Works", "", "unsafe spec path"},
		{"absolute", "/tmp/spec.md#Requirement: Works", "", "unsafe spec path"},
		{"arbitrary markdown", "README.md#Requirement: Works", "", "expected canonical or in-flight spec.md"},
		{"long fence", "openspec/specs/demo/spec.md#Requirement: Works", "````md\n```\n### Requirement: Works\n````\n", "requirement resolves 0 times"},
		{"fenced heading", "openspec/specs/demo/spec.md#Requirement: Works", "```md\n### Requirement: Works\n```\n", "requirement resolves 0 times"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, "package p\n// spec: "+tc.ref+"\nfunc TestWorks(t *testing.T) {}", tc.spec)
			ds, err := Check(context.Background(), root, "")
			if err != nil {
				t.Fatal(err)
			}
			if got := Format(ds); !strings.Contains(got, tc.want) {
				t.Fatalf("reference refusal: got %q want %q", got, tc.want)
			}
		})
	}
	t.Run("symlink escape", func(t *testing.T) {
		root := fixture(t, "package p\n"+citation+"func TestWorks(t *testing.T) {}", "### Requirement: Works\n")
		target := filepath.Join(t.TempDir(), "spec.md")
		if err := os.WriteFile(target, []byte("### Requirement: Works\n"), 0644); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, "openspec/specs/demo/spec.md")
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		ds, err := Check(context.Background(), root, "")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(Format(ds), "escapes repository") {
			t.Fatalf("escape accepted: %s", Format(ds))
		}
	})
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
// spec: openspec/specs/test-attribution/spec.md#Requirement: Safe requirement resolution
func TestCapabilityShorthand(t *testing.T) {
	for _, tc := range []struct {
		name, ref, want string
		files           map[string]string
	}{
		{"canonical match", "demo / Works", "", nil},
		{"title with slash", "demo / Works / Quickly", "", map[string]string{"openspec/specs/demo/spec.md": "### Requirement: Works / Quickly\n"}},
		{"title with hash", "demo / Supports C# code", "", map[string]string{"openspec/specs/demo/spec.md": "### Requirement: Supports C# code\n"}},
		{"in-flight fallback when missing from canonical", "demo / New", "", map[string]string{"openspec/changes/c/specs/demo/spec.md": "### Requirement: New\n"}},
		{"in-flight fallback when canonical capability absent", "fresh / New", "", map[string]string{"openspec/changes/c/specs/fresh/spec.md": "### Requirement: New\n"}},
		{"canonical wins over in-flight duplicate", "demo / Works", "", map[string]string{"openspec/changes/c/specs/demo/spec.md": "### Requirement: Works\n"}},
		{"archived change rejected", "demo / Archived", "requirement resolves 0 times: demo / Archived", map[string]string{"openspec/changes/archive/2026-01-01-c/specs/demo/spec.md": "### Requirement: Archived\n"}},
		{"change named archive rejected", "demo / Archived", "requirement resolves 0 times: demo / Archived", map[string]string{"openspec/changes/archive/specs/demo/spec.md": "### Requirement: Archived\n"}},
		{"duplicate in canonical rejected", "demo / Works", "requirement resolves 2 times: demo / Works", map[string]string{"openspec/specs/demo/spec.md": "### Requirement: Works\n### Requirement: Works\n"}},
		{"duplicate across in-flight changes rejected", "demo / New", "requirement resolves 2 times: demo / New", map[string]string{
			"openspec/changes/a/specs/demo/spec.md": "### Requirement: New\n",
			"openspec/changes/b/specs/demo/spec.md": "### Requirement: New\n",
		}},
		{"missing requirement rejected", "demo / Absent", "requirement resolves 0 times: demo / Absent", nil},
		{"nested capability rejected as malformed", "sub/demo / Works", "malformed spec citation", nil},
		{"uppercase or spaced capability rejected as malformed", "Demo Cap / Works", "malformed spec citation", nil},
		{"dotdot capability rejected as malformed", ".. / Works", "malformed spec citation", nil},
		{"no spaces around slash rejected as malformed", "demo/Works", "malformed spec citation", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, "package p\n// spec: "+tc.ref+"\nfunc TestWorks(t *testing.T) {}", "### Requirement: Works\n")
			writeFiles(t, root, tc.files)
			ds, err := Check(context.Background(), root, "")
			if err != nil {
				t.Fatal(err)
			}
			got := Format(ds)
			if tc.want == "" && got != "" || tc.want != "" && !strings.Contains(got, tc.want) {
				t.Fatalf("shorthand verdict: got %q want %q", got, tc.want)
			}
		})
	}
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Deterministic discovery and verification
func TestDiscoveryAndDeterminism(t *testing.T) {
	root := fixture(t, "package p\nfunc TestZ(t *testing.T) {}\n", "### Requirement: Works\n")
	for path, source := range map[string]string{
		"a_test.go":          "//go:build never\n\npackage p\nfunc TestA(t *testing.T) {}\n",
		"testdata/b_test.go": "package p\nfunc TestB(t *testing.T) {}\n",
		"vendor/no_test.go":  "not Go", "node_modules/no.test.ts": "not TypeScript", ".worktrees/no_test.go": "not Go",
	} {
		p := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(source), 0644); err != nil {
			t.Fatal(err)
		}
	}
	want := "a_test.go:4: TestA: missing spec citation\nsample_test.go:2: TestZ: missing spec citation\ntestdata/b_test.go:2: TestB: missing spec citation\n"
	for range 2 {
		ds, err := Check(context.Background(), root, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := Format(ds); got != want {
			t.Fatalf("discovery: got %q want %q", got, want)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Check(ctx, root, ""); err == nil {
		t.Fatal("cancellation ignored")
	}
}

// A directory named target is skipped only as Cargo output (#463): an uncited Go test in a
// plain internal/target package must still fail, while copies under a target holding
// CACHEDIR.TAG or beside Cargo.toml are not discovered.
// spec: openspec/specs/test-attribution/spec.md#Requirement: Deterministic discovery and verification
func TestTargetSkippedOnlyAsCargoOutput(t *testing.T) {
	root := fixture(t, "package p\n", "### Requirement: Works\n")
	uncited := "package p\nfunc TestT(t *testing.T) {}\n"
	writeTree(t, root, map[string]string{
		"internal/target/target_test.go": uncited,
		"tagged/target/CACHEDIR.TAG":     "Signature: 8a477f597d28d172789f06886806bc55\n",
		"tagged/target/gen_test.go":      uncited,
		"crate/Cargo.toml":               "[package]\nname = \"crate\"\n",
		"crate/target/gen_test.go":       uncited,
	})
	ds, err := Check(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	want := "internal/target/target_test.go:2: TestT: missing spec citation\n"
	if got := Format(ds); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

// Code the repository does not own is not discovered: submodule checkouts listed in .gitmodules, Gradle build
// output beside a Gradle script, the .gradle cache, and Maven target beside pom.xml. Look-alikes stay walked: a
// build directory with no Gradle script beside it, and a directory .gitmodules does not list.
// spec: openspec/specs/test-attribution/spec.md#Requirement: Deterministic discovery and verification
func TestSubmodulesAndBuildOutputSkipped(t *testing.T) {
	root := fixture(t, "package p\n", "### Requirement: Works\n")
	uncited := "package p\nfunc TestT(t *testing.T) {}\n"
	writeTree(t, root, map[string]string{
		".gitmodules": "\uFEFF[submodule \"include/osh-core\"]\n\tpath = include/osh-core\n\turl = https://example.invalid/osh-core.git\n[submodule \"q\"]\n\tpath = \"quoted/lib\"\n" +
			"[Submodule \"vendor\"]\n\tPath = vendor-src # upstream\n[submodule \"stale\"]\n\tpath = stale-src\n\tpath\n",
		"include/osh-core/.git":         "gitdir: ../../.git/modules/osh-core\n",
		"include/osh-core/core_test.go": uncited,
		"vendor-src/.git":               "gitdir: ../.git/modules/vendor\n",
		"vendor-src/v_test.go":          uncited,
		"quoted/lib/.git":               "gitdir: ../../.git/modules/q\n",
		"stale-src/s_test.go":           uncited,
		"include/other/other_test.go":   uncited,
		"quoted/lib/lib_test.go":        uncited,
		"groovy/build.gradle":           "",
		"groovy/build/gen_test.go":      uncited,
		"kts/settings.gradle.kts":       "",
		"kts/build/gen_test.go":         uncited,
		"app/.gradle/cache_test.go":     uncited,
		"mvn/pom.xml":                   "<project/>\n",
		"mvn/target/gen_test.go":        uncited,
		"plain/build/build_test.go":     uncited,
	})
	ds, err := Check(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	want := "include/other/other_test.go:2: TestT: missing spec citation\n" +
		"plain/build/build_test.go:2: TestT: missing spec citation\n" +
		"stale-src/s_test.go:2: TestT: missing spec citation\n"
	if got := Format(ds); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A .gitmodules entry is text any commit can edit, so it hides a folder only when that folder is a submodule
// checkout (holds the .git entry git writes there and cannot commit). Wrong behavior: a listed ordinary folder, the
// root, or a path outside the repository hides repository-owned tests.
// spec: openspec/specs/test-attribution/spec.md#Requirement: Submodule exclusion needs a checkout
func TestSubmoduleExclusionNeedsCheckout(t *testing.T) {
	root := fixture(t, "package p\n", "### Requirement: Works\n")
	uncited := "package p\nfunc TestT(t *testing.T) {}\n"
	writeTree(t, root, map[string]string{
		".gitmodules": "[submodule \"fake\"]\n\tpath = lib\n[submodule \"real\"]\n\tpath = dep\n[submodule \"dir\"]\n\tpath = dep2\n" +
			"[submodule \"root\"]\n\tpath = .\n[submodule \"up\"]\n\tpath = ../other\n[submodule \"abs\"]\n\tpath = /tmp\n" +
			"[submodule \"dots\"]\n\tpath = dep/../lib2\n",
		".git/HEAD":      "ref: refs/heads/main\n", // the root holds .git too: "path = ." must still hide nothing
		"lib/l_test.go":  uncited,
		"lib2/l_test.go": uncited,
		"dep/.git":       "gitdir: ../.git/modules/dep\n",
		"dep/d_test.go":  uncited,
		"dep2/.git/HEAD": "ref: refs/heads/main\n",
		"dep2/d_test.go": uncited,
		"top_test.go":    uncited,
	})
	ds, err := Check(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	want := "lib/l_test.go:2: TestT: missing spec citation\n" +
		"lib2/l_test.go:2: TestT: missing spec citation\n" +
		"top_test.go:2: TestT: missing spec citation\n"
	if got := Format(ds); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Safe requirement resolution
func FuzzRequirementResolution(f *testing.F) {
	for _, s := range []string{"Works", "Boundary # with spaces", "", "\n", "é"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, title string) {
		// The accepted title grammar is a single nonblank UTF-8 line. Invalid titles
		// are separately covered by explicit refusal fixtures.
		if !utf8.ValidString(title) || strings.ContainsAny(title, "\r\n") || strings.TrimSpace(title) == "" || strings.TrimSpace(title) != title {
			return
		}
		root := fixture(t, "package p\n", "### Requirement: "+title+"\n")
		ref := "openspec/specs/demo/spec.md#Requirement: " + title
		if err := resolve(root, ref); err != nil {
			t.Fatalf("exact title rejected: %v", err)
		}
		if err := resolve(root, ref+" missing"); err == nil {
			t.Fatal("unresolved title accepted")
		}
	})
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
// spec: openspec/specs/test-attribution/spec.md#Requirement: Deterministic discovery and verification
func TestVitestIntegration(t *testing.T) {
	root := fixture(t, "package p\n", "### Requirement: Works\n")
	if err := os.MkdirAll(filepath.Join(root, "ui"), 0755); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	modules := filepath.Clean(filepath.Join(cwd, "../../ui/node_modules"))
	if err := os.Symlink(modules, filepath.Join(root, "ui/node_modules")); err != nil {
		t.Fatal(err)
	}
	source := "import {it as check} from 'vitest';\n" + citation + "check('valid',()=>{});\ncheck('missing',()=>{});\n"
	if err := os.WriteFile(filepath.Join(root, "ui/sample.test.ts"), []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	ds, err := Check(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := Format(ds); got != "ui/sample.test.ts:4: missing: missing spec citation\n" {
		t.Fatalf("Vitest integration: %q", got)
	}
	if err := os.Remove(filepath.Join(root, "ui/node_modules")); err != nil {
		t.Fatal(err)
	}
	want := "scan JS/TS tests: typescript is not installed for ui/sample.test.ts: run npm ci in ."
	if _, err := Check(context.Background(), root, ""); err == nil || err.Error() != want {
		t.Fatalf("missing TypeScript installation: err %v, want %q", err, want)
	}
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Deterministic discovery and verification
func TestTypeScriptResolution(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	modules := filepath.Clean(filepath.Join(cwd, "../../ui/node_modules"))
	uncited := "import {test} from 'vitest';\ntest('x',()=>{});\n"
	for _, tc := range []struct {
		name    string
		files   map[string]string // repository files; package.json content is irrelevant
		modules string            // directory, relative to root, that gets a node_modules link; "" for none
		test    string            // the uncited test file
		want    string            // exact Format output, or the exact error when wantErr
		wantErr bool
	}{
		{"root package", map[string]string{"package.json": "{}"}, ".", "src/a.test.ts",
			"src/a.test.ts:2: x: missing spec citation\n", false},
		{"nested ui package", map[string]string{"ui/package.json": "{}"}, "ui", "ui/src/a.test.ts",
			"ui/src/a.test.ts:2: x: missing spec citation\n", false},
		{"workspace, typescript at root", map[string]string{"package.json": "{}", "packages/app/package.json": "{}"}, ".", "packages/app/a.test.ts",
			"packages/app/a.test.ts:2: x: missing spec citation\n", false},
		{"workspace, typescript in member", map[string]string{"package.json": "{}", "packages/app/package.json": "{}"}, "packages/app", "packages/app/a.test.ts",
			"packages/app/a.test.ts:2: x: missing spec citation\n", false},
		{"typescript in a sibling member only", map[string]string{"package.json": "{}", "packages/app/package.json": "{}", "packages/lib/package.json": "{}"}, "packages/lib", "packages/app/src/a.test.ts",
			"scan JS/TS tests: typescript is not installed for packages/app/src/a.test.ts: run npm ci in packages/app", true},
		{"typescript only above the root", map[string]string{"package.json": "{}"}, "..", "a.test.ts",
			"scan JS/TS tests: typescript is not installed for a.test.ts: run npm ci in .", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			outer, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			root := filepath.Join(outer, "repo")
			writeFiles(t, root, map[string]string{"openspec/specs/demo/spec.md": "### Requirement: Works\n", tc.test: uncited})
			writeFiles(t, root, tc.files)
			if tc.modules != "" {
				if err := os.Symlink(modules, filepath.Join(root, tc.modules, "node_modules")); err != nil {
					t.Fatal(err)
				}
			}
			ds, err := Check(context.Background(), root, "")
			if tc.wantErr {
				if err == nil || err.Error() != tc.want {
					t.Fatalf("err %v, want %q", err, tc.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := Format(ds); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
func TestModuleTestExtensions(t *testing.T) {
	root := fixture(t, "package p\n", "### Requirement: Works\n")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Clean(filepath.Join(cwd, "../../ui/node_modules")), filepath.Join(root, "node_modules")); err != nil {
		t.Fatal(err)
	}
	uncited := "import {test} from 'vitest';\ntest('x',()=>{});\n"
	writeFiles(t, root, map[string]string{"a.test.mts": uncited, "b.spec.cts": uncited, "c.test.mjs": uncited, "d.spec.cjs": uncited,
		"e.test.mtsx": uncited, "f.fixture.mjs": uncited})
	ds, err := Check(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	want := "a.test.mts:2: x: missing spec citation\nb.spec.cts:2: x: missing spec citation\n" +
		"c.test.mjs:2: x: missing spec citation\nd.spec.cjs:2: x: missing spec citation\n"
	if got := Format(ds); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Deterministic discovery and verification
func TestMissingNode(t *testing.T) {
	root := fixture(t, "package p\n", "### Requirement: Works\n")
	writeFiles(t, root, map[string]string{"a.test.ts": "import {test} from 'vitest';\n"})
	t.Setenv("PATH", t.TempDir())
	want := "scan JS/TS tests: node is not on PATH: install Node 22 or 24 to scan JS/TS tests such as a.test.ts"
	if _, err := Check(context.Background(), root, ""); err == nil || err.Error() != want {
		t.Fatalf("err %v, want %q", err, want)
	}
	if err := os.Remove(filepath.Join(root, "a.test.ts")); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(context.Background(), root, ""); err != nil {
		t.Fatalf("Go-only tree without node: %v", err)
	}
}

const aipSpecRef = "// spec: openspec/specs/test-attribution/spec.md#Requirement: AIP scenario directive\n"

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for path, text := range files {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func checkAIP(t *testing.T, directive string, files map[string]string) string {
	t.Helper()
	root := fixture(t, "package p\n"+directive+"func TestWorks(t *testing.T) {}", "### Requirement: Works\n")
	writeFiles(t, root, files)
	ds, err := Check(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	return Format(ds)
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: AIP scenario directive
func TestAIPDirective(t *testing.T) {
	const canonical = "openspec/specs/dev/spec.md"
	const scenarios = "#### Scenario: DEV-001.1 first\n#### Scenario: DEV-001.2\n"
	const unknown = "sample_test.go:2: TestWorks: unknown scenario ID: "
	for _, tc := range []struct {
		name, directive, want string
		files                 map[string]string
	}{
		{"two known IDs", "//aip:verifies DEV-001.1 DEV-001.2\n", "", map[string]string{canonical: scenarios}},
		{"tab separated", "//aip:verifies\tDEV-001.1\n", "", map[string]string{canonical: scenarios}},
		{"in-flight change", "//aip:verifies NEW-1\n", "", map[string]string{"openspec/changes/c/specs/dev/spec.md": "#### Scenario: NEW-1 x\n"}},
		{"archived only", "//aip:verifies OLD-1\n", unknown + "OLD-1\n", map[string]string{"openspec/changes/archive/2026-01-01-c/specs/dev/spec.md": "#### Scenario: OLD-1 x\n"}},
		{"change directory named archive", "//aip:verifies OLD-2\n", unknown + "OLD-2\n", map[string]string{"openspec/changes/archive/specs/dev/spec.md": "#### Scenario: OLD-2 x\n"}},
		{"unknown", "//aip:verifies DEV-001.1 NOPE-9\n", unknown + "NOPE-9\n", map[string]string{canonical: scenarios}},
		{"empty", "//aip:verifies\n", "sample_test.go:2: TestWorks: aip:verifies names no scenario IDs\n", nil},
		{"spaced form", "// aip:verifies DEV-001.1\n", "sample_test.go:2: TestWorks: write //aip:verifies without a space\n", map[string]string{canonical: scenarios}},
		{"fenced header", "//aip:verifies FENCED-1\n", unknown + "FENCED-1\n", map[string]string{canonical: "```\n#### Scenario: FENCED-1 x\n```\n"}},
		{"prefix boundary", "//aip:verifies DEV-001.1\n", unknown + "DEV-001.1\n", map[string]string{canonical: "#### Scenario: DEV-001.10 x\n"}},
		{"duplicate across files", "//aip:verifies DEV-001.1\n", "", map[string]string{canonical: scenarios, "openspec/specs/other/spec.md": scenarios}},
		{"both forms", citation + "//aip:verifies DEV-001.1\n", "", map[string]string{canonical: scenarios}},
		{"glued suffix", "//aip:verifiesX\n", "sample_test.go:3: TestWorks: missing spec citation\n", nil},
		{"spec citation survives a bad aip ID", citation + "//aip:verifies NOPE-9\n", "sample_test.go:3: TestWorks: unknown scenario ID: NOPE-9\n", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkAIP(t, tc.directive, tc.files); got != tc.want {
				t.Fatalf("aip verdict: got %q want %q", got, tc.want)
			}
		})
	}
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: AIP scenario directive
func TestAIPRootWithGlobMetacharacters(t *testing.T) {
	root := filepath.Join(t.TempDir(), "proj[1")
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, root, map[string]string{
		"sample_test.go":             "package p\n//aip:verifies BR-1\nfunc TestWorks(t *testing.T) {}",
		"openspec/specs/dev/spec.md": "#### Scenario: BR-1 x\n",
	})
	ds, err := Check(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := Format(ds); got != "" {
		t.Fatalf("root with [: got %q want no diagnostics", got)
	}
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: AIP scenario directive
func TestAIPSpecFileRefusals(t *testing.T) {
	root := fixture(t, "package p\n//aip:verifies A-1\nfunc TestWorks(t *testing.T) {}", "### Requirement: Works\n")
	outside := t.TempDir()
	writeFiles(t, root, map[string]string{"openspec/specs/bad/spec.md": "#### Scenario: A-1 \xff\n"})
	writeFiles(t, outside, map[string]string{"spec.md": "#### Scenario: A-1 x\n"})
	if err := os.MkdirAll(filepath.Join(root, "openspec/specs/link"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "spec.md"), filepath.Join(root, "openspec/specs/link/spec.md")); err != nil {
		t.Fatal(err)
	}
	ds, err := Check(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	got := Format(ds)
	for _, want := range []string{
		"openspec/specs/bad/spec.md: spec is not UTF-8",
		"openspec/specs/link/spec.md: spec path escapes repository",
		"unknown scenario ID: A-1",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Attached test citations
func TestPlaywrightFixtureModules(t *testing.T) {
	root := fixture(t, "package p\n", "### Requirement: Works\n")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Clean(filepath.Join(cwd, "../../ui/node_modules")), filepath.Join(root, "node_modules")); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, root, map[string]string{
		"e2e/fixtures.ts": "import { test as base } from '@playwright/test';\nexport const test = base.extend({});\n",
		"e2e/a.spec.ts":   "import { test } from './fixtures.js';\n" + citation + "test('cited', async () => {});\ntest('uncited', async () => {});\n",
		"e2e/b.spec.ts":   "import { test } from '../../outside';\ntest('hidden', async () => {});\n",
		// The #730 round 2 reproduction: bound titles with named callbacks, then an undecidable call.
		"e2e/c.spec.ts": "import { test } from '@playwright/test';\nimport { isMobile, REASON } from './env';\nconst title = 'valid';\nconst handler = async () => {};\n" +
			"test.only(title, handler);\ntest.skip(title, handler);\ntest.fixme(title, handler);\ntest.fail(title, handler);\n" +
			"test.skip(isMobile, REASON);\n",
	})
	ds, err := Check(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	want := "e2e/a.spec.ts:4: uncited: missing spec citation\n" +
		"e2e/b.spec.ts:1: unsupported test wrapper: test from '../../outside'; import test from vitest or @playwright/test, or from a repository-relative module exporting test.extend(...)\n" +
		"e2e/c.spec.ts:5: title: missing spec citation\ne2e/c.spec.ts:6: title: missing spec citation\n" +
		"e2e/c.spec.ts:7: title: missing spec citation\ne2e/c.spec.ts:8: title: missing spec citation\n" +
		"e2e/c.spec.ts:9: cannot tell whether test.skip(...) declares a test or annotates one: use a string title or a function body for a test, or a boolean or callback condition with a string reason for an annotation\n"
	if got := Format(ds); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
