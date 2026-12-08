package testspec

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// gitmoduleCases pair .gitmodules text with the submodule paths git itself reads from it (checked against
// `git config` by TestGitmodulePathsMatchGit when git is installed).
var gitmoduleCases = []struct {
	name, src string
	want      map[string]string
}{
	{"plain", "[submodule \"include/osh-core\"]\n\tpath = include/osh-core\n\turl = https://example.invalid/x.git\n",
		map[string]string{"include/osh-core": "include/osh-core"}},
	{"inline comment", "[submodule \"vendor\"]\n\tpath = vendor-src # upstream\n", map[string]string{"vendor": "vendor-src"}},
	{"semicolon comment", "[submodule \"v\"]\n\tpath = v-src;note\n", map[string]string{"v": "v-src"}},
	{"quoted with comment", "[submodule \"q\"]\n\tpath = \"quoted lib\" ; why\n", map[string]string{"q": "quoted lib"}},
	{"quoted hash kept", "[submodule \"h\"]\n\tpath = \"a#b\"\n", map[string]string{"h": "a#b"}},
	{"key and section case", "[Submodule \"Lib\"]\n\tPath = Lib-src\n", map[string]string{"Lib": "Lib-src"}},
	{"escapes", "[submodule \"e\"]\n\tpath = a\\\\b\\\"c\n", map[string]string{"e": "a\\b\"c"}},
	{"continuation", "[submodule \"c\"]\n\tpath = long\\\n-name\n", map[string]string{"c": "long-name"}},
	{"crlf", "[submodule \"w\"]\r\n\tpath = win-src\r\n", map[string]string{"w": "win-src"}},
	{"inner spaces", "[submodule \"s\"]\n\tpath = a \t b  \n", map[string]string{"s": "a \t b"}},
	{"last wins", "[submodule \"l\"]\n\tpath = first\n[submodule \"l\"]\n\tpath = second\n", map[string]string{"l": "second"}},
	{"old subsection syntax", "[submodule.Old]\n\tpath = old-src\n", map[string]string{"old": "old-src"}},
	{"key after header", "[submodule \"k\"] path = k-src\n", map[string]string{"k": "k-src"}},
	{"escaped quote in name", "[submodule \"a\\\"b\"]\n\tpath = ab\n", map[string]string{"a\"b": "ab"}},
	{"other sections ignored", "[core]\n\tpath = no\n[submodule]\n\tpath = no2\n[remote \"x\"]\n\tpath = no3\n", map[string]string{}},
	{"comment lines and bare keys", "# top\n; also\n[submodule \"b\"]\n\tactive\n\tpath = b-src\n", map[string]string{"b": "b-src"}},
	{"dotted section with subsection", "[Submodule.A \"B\"]\npath = ab-src\n[.x \"\"]\npath = no\n", map[string]string{"a.B": "ab-src"}},
	{"byte order mark", "\uFEFF[submodule \"v\"]\npath = vendor-src\n", map[string]string{"v": "vendor-src"}},
	{"bare key overrides", "[submodule \"v\"]\npath = vendor-src\npath\n", map[string]string{"v": ""}},
	{"no final newline", "[submodule \"n\"]\n\tpath = n-src", map[string]string{"n": "n-src"}},
}

// spec: openspec/specs/test-attribution/spec.md#Requirement: Deterministic discovery and verification
func TestGitmodulePaths(t *testing.T) {
	for _, c := range gitmoduleCases {
		if got := gitmodulePaths(c.src); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	// A line git rejects ends the parse; what came before it is kept.
	got := gitmodulePaths("[submodule \"a\"]\n\tpath = a-src\n\tpath = \"unterminated\n[submodule \"b\"]\n\tpath = b\n")
	if want := map[string]string{"a": "a-src"}; !reflect.DeepEqual(got, want) {
		t.Errorf("malformed: got %q, want %q", got, want)
	}
}

// The literal expectations above are git's own reading, checked here against `git config` itself.
// spec: openspec/specs/test-attribution/spec.md#Requirement: Deterministic discovery and verification
func TestGitmodulePathsMatchGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	for _, c := range gitmoduleCases {
		got, ok := gitConfigPaths(t, c.src)
		if !ok {
			t.Errorf("%s: git rejects the fixture", c.name)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: git reads %q, the case expects %q", c.name, got, c.want)
		}
	}
}

// FuzzGitmodulePaths checks the parser against git on any input git accepts.
// spec: openspec/specs/test-attribution/spec.md#Requirement: Deterministic discovery and verification
func FuzzGitmodulePaths(f *testing.F) {
	if _, err := exec.LookPath("git"); err != nil {
		f.Skip("git not installed")
	}
	for _, c := range gitmoduleCases {
		f.Add(c.src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if strings.ContainsAny(src, "\x00") || strings.Contains(src, "include") {
			t.Skip() // git's include directives and NUL handling are out of scope
		}
		want, ok := gitConfigPaths(t, src)
		if !ok {
			t.Skip()
		}
		if got := gitmodulePaths(src); !reflect.DeepEqual(got, want) {
			t.Fatalf("src %q: got %q, git reads %q", src, got, want)
		}
	})
}

// gitConfigPaths returns the last submodule.<name>.path per name as git reads src, and false when git rejects it.
func gitConfigPaths(t *testing.T, src string) (map[string]string, bool) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "gitmodules")
	if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "config", "--file", file, "--null", "--get-regexp", `^submodule\.`) // filtered below: git's "." does not match a non-UTF-8 byte
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
	out, err := cmd.Output()
	paths := map[string]string{}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return paths, true // valid file, no matching key
	}
	if err != nil {
		return nil, false
	}
	for _, entry := range bytes.Split(out, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		key, value, _ := strings.Cut(string(entry), "\n") // a bare key is printed with no newline and no value
		if !strings.HasSuffix(key, ".path") || len(key) < len("submodule..path") {
			continue // submodule.path, with no subsection, names no submodule
		}
		paths[key[len("submodule."):len(key)-len(".path")]] = value
	}
	return paths, true
}
