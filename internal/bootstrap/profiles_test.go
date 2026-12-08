package bootstrap

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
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
		if len(want) == 0 {
			t.Fatalf("profile %s has no skills", p)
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
