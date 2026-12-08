package bootstrap

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/c360studio/ateam/internal/state"
)

func initWithProfileSettings(t *testing.T, settings string) string {
	t.Helper()
	root := t.TempDir()
	if settings != "" {
		if err := os.MkdirAll(filepath.Join(root, ".agents"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, state.SettingsPath), []byte(settings), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := InitRepo(context.Background(), root, Options{}); err != nil {
		t.Fatal(err)
	}
	return root
}

func oshFiles(t *testing.T, root string) []string {
	t.Helper()
	var got []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.Contains(path, "osh-") {
			rel, _ := filepath.Rel(root, path)
			got = append(got, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(got)
	return got
}

// spec: harness / OpenSensorHub driver profile
func TestOSHProfileInitAndDoctor(t *testing.T) {
	t.Run("no profile writes no OSH files", func(t *testing.T) {
		root := initWithProfileSettings(t, "")
		if got := oshFiles(t, root); len(got) != 0 {
			t.Fatalf("OSH files written without the profile: %v", got)
		}
		if got := CheckParity(root); len(got) != 0 {
			t.Fatalf("parity violations: %v", got)
		}
	})

	t.Run("osh profile writes three skills and their adapters", func(t *testing.T) {
		root := initWithProfileSettings(t, `{"version": 1, "profiles": ["osh"]}`)
		got := oshFiles(t, root)
		for _, s := range []string{"osh-driver", "osh-node", "osh-consys"} {
			for _, want := range []string{".agents/skills/" + s + "/SKILL.md", ".claude/skills/" + s + "/SKILL.md", ".gemini/commands/" + s + ".toml"} {
				if i := sort.SearchStrings(got, want); i == len(got) || got[i] != want {
					t.Errorf("missing %s (all: %v)", want, got)
				}
			}
		}
		if v := CheckParity(root); len(v) != 0 {
			t.Fatalf("parity violations: %v", v)
		}
	})

	t.Run("doctor reports a missing profile skill", func(t *testing.T) {
		root := initWithProfileSettings(t, `{"version": 1, "profiles": ["osh"]}`)
		if err := os.Remove(filepath.Join(root, ".agents/skills/osh-node/SKILL.md")); err != nil {
			t.Fatal(err)
		}
		requireViolation(t, CheckParity(root), ".agents/skills/osh-node/SKILL.md: missing canonical skill")
	})

	// Dropping the profile leaves its skills loaded by every agent; doctor names each file and deletes none (#11).
	t.Run("doctor reports skills left after the profile is dropped", func(t *testing.T) {
		root := initWithProfileSettings(t, `{"version": 1, "profiles": ["osh"]}`)
		before := oshFiles(t, root)
		if err := os.WriteFile(filepath.Join(root, state.SettingsPath), []byte(`{"version": 1}`), 0o644); err != nil {
			t.Fatal(err)
		}
		v := CheckParity(root)
		for _, s := range []string{"osh-driver", "osh-node", "osh-consys"} {
			for _, rel := range []string{".agents/skills/" + s + "/SKILL.md", ".claude/skills/" + s + "/SKILL.md", ".gemini/commands/" + s + ".toml"} {
				requireViolation(t, v, rel+": left over although .agents/ateam.json does not name the osh profile")
			}
		}
		if len(v) != 9 {
			t.Fatalf("got %d violations, want 9: %v", len(v), v)
		}
		if after := oshFiles(t, root); !reflect.DeepEqual(after, before) {
			t.Fatalf("doctor changed files: before %v, after %v", before, after)
		}
	})

	t.Run("doctor reports an unknown profile", func(t *testing.T) {
		root := initWithProfileSettings(t, "")
		if err := os.WriteFile(filepath.Join(root, state.SettingsPath), []byte(`{"version": 1, "profiles": ["nope"]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		requireViolation(t, CheckParity(root), `unknown profile "nope"`)
	})
}

// spec: harness / OpenSensorHub driver profile
func TestProfileSettingsValidation(t *testing.T) {
	for name, tc := range map[string]struct{ json, wantErr string }{
		"osh":       {`{"version": 1, "profiles": ["osh"]}`, ""},
		"empty":     {`{"version": 1, "profiles": []}`, ""},
		"unknown":   {`{"version": 1, "profiles": ["nope"]}`, `unknown profile "nope"`},
		"duplicate": {`{"version": 1, "profiles": ["osh", "osh"]}`, `"osh" is listed twice`},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			_ = os.MkdirAll(filepath.Join(root, ".agents"), 0o755)
			if err := os.WriteFile(filepath.Join(root, state.SettingsPath), []byte(tc.json), 0o644); err != nil {
				t.Fatal(err)
			}
			_, _, err := state.LoadSettings(root)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("error = %v, want one containing %q", err, tc.wantErr)
			}
		})
	}
}

// Every known profile has a skill list, and the embedded skill directories are exactly that list.
// spec: harness / OpenSensorHub driver profile
func TestProfileSkillsMatchEmbeddedDirectories(t *testing.T) {
	for p := range state.KnownProfiles {
		want := append([]string{}, profileSkills[p]...)
		if _, listed := profileSkills[p]; !listed {
			t.Fatalf("profile %s has no profileSkills entry", p)
		}
		if len(want) == 0 {
			if _, err := profileFS.ReadDir("profiles/" + p + "/skills"); err == nil {
				t.Fatalf("profile %s lists no skills but embeds a skills directory", p)
			}
			continue // t3code gates init output instead of adding skills (#7)
		}
		entries, err := profileFS.ReadDir("profiles/" + p + "/skills")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range entries {
			got = append(got, e.Name())
		}
		sort.Strings(got)
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("profile %s: embedded %v, listed %v", p, got, want)
		}
	}
}

// withheldTokens are SHA-256 prefixes of names the osh skills must never contain: the owner's private reference
// repositories, their organisations, package servers, planning method and reviewer personas (java-osh-1 OQ1).
// Only hashes are kept, so this public test does not itself name them.
var withheldTokens = map[string]bool{
	"67e603f4a2afeeac": true,
	"7359b355003af42a": true,
	"551fa2a034314198": true,
	"add05ffc8513c099": true,
	"527b478a4b0fe83e": true,
	"5d44df4f70673f24": true,
	"4cb520700a736a67": true,
	"c512ca0c5c1e71be": true,
	"a8261baa34930f15": true,
	"f0d9991c5e47e0d2": true,
}

// spec: harness / OpenSensorHub driver profile
func TestOSHSkillsPinVersionAndWithholdPrivateNames(t *testing.T) {
	files := map[string]string{}
	addProfileFiles(files, []string{"osh"})
	ruleID := regexp.MustCompile(`OSH-[A-Z]{3}-[0-9]`)
	word := regexp.MustCompile(`[a-z0-9]+(?:-[a-z0-9]+)*`)
	for rel, text := range files {
		if ruleID.MatchString(text) {
			t.Errorf("%s: contains a withheld rule ID", rel)
		}
		lower := strings.ToLower(text)
		for _, w := range word.FindAllString(lower, -1) {
			sum := sha256.Sum256([]byte(w))
			if withheldTokens[hex.EncodeToString(sum[:])[:16]] {
				t.Errorf("%s: contains a withheld name", rel)
			}
		}
	}
	node := files[".agents/skills/osh-node/SKILL.md"]
	for _, want := range []string{"v2.0.5", "8.10.2", "git submodule update --init", "build.gradle", "dist/config/config.json", "sensors/"} {
		if !strings.Contains(node, want) {
			t.Errorf("osh-node SKILL.md does not mention %q", want)
		}
	}
	if driver := files[".agents/skills/osh-driver/SKILL.md"]; !strings.Contains(driver, "// spec:") {
		t.Error("osh-driver SKILL.md does not show a // spec: test citation")
	}
}

// Generated instructions point Java adopters at a guide they can open: a bare #java-repositories anchor resolves
// in no generated file, and upstream's adoption guide has no Java section, so the link names this fork's guide.
// The test-attribution summary names Java among the supported languages (#11).
// spec: harness / Accurate positioning and adoption boundaries
func TestGeneratedJavaGuidance(t *testing.T) {
	root := initWithProfileSettings(t, "")
	const guide = "https://github.com/cam-s-hunt/ateam-java/blob/main/docs/adoption.md#java-repositories"
	for _, rel := range []string{"AGENTS.md", ".agents/protocol.md"} {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if strings.Contains(strings.ReplaceAll(text, guide, ""), "#java-repositories") {
			t.Errorf("%s has a bare #java-repositories anchor", rel)
		}
		if !strings.Contains(text, "Java adopters use PIT; see "+guide) {
			t.Errorf("%s does not link Java adopters to %s", rel, guide)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, ".agents/protocol.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Playwright JavaScript/TypeScript, Rust, and Java (JUnit 4 and 5)") {
		t.Errorf(".agents/protocol.md supported-language summary omits Java")
	}
}
