package bootstrap

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var harnessDocs = []string{"AGENTS.md", "CLAUDE.md", ".agents/protocol.md", ".agents/rules-index.md"}

func fixedClock() func() time.Time {
	return func() time.Time { return time.Date(2026, 10, 24, 13, 5, 9, 0, time.UTC) }
}

func writeRel(t *testing.T, root, rel, data string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readRel(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestForceInitBacksUpModifiedHarnessDocuments(t *testing.T) {
	templates := defaultTemplateFiles()
	applyT3Profile(templates, false) // init in a bare root writes no T3 parts (#7)
	for _, rel := range harnessDocs {
		t.Run(rel, func(t *testing.T) {
			root := t.TempDir()
			hand := "# My project\n\nNo tabs. Run make test.\n"
			writeRel(t, root, rel, hand)

			res, err := InitRepo(context.Background(), root, Options{Force: true, now: fixedClock()})
			if err != nil {
				t.Fatal(err)
			}
			backup := rel + ".ateam-backup-20261024-130509"
			if !slices.Equal(res.BackedUp, []string{backup}) {
				t.Fatalf("BackedUp = %v, want [%s]", res.BackedUp, backup)
			}
			if got := readRel(t, root, backup); got != hand {
				t.Fatalf("backup bytes = %q, want %q", got, hand)
			}
			if got := readRel(t, root, rel); got != templates[rel] {
				t.Fatalf("%s was not replaced by the template", rel)
			}
		})
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestForceInitSkipsBackupOfUnmodifiedTemplate(t *testing.T) {
	root := t.TempDir()
	if _, err := InitRepo(context.Background(), root, Options{}); err != nil {
		t.Fatal(err)
	}
	res, err := InitRepo(context.Background(), root, Options{Force: true, now: fixedClock()})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.BackedUp) != 0 {
		t.Fatalf("BackedUp = %v, want none for unmodified templates", res.BackedUp)
	}
	if got, err := json.Marshal(res.BackedUp); err != nil || string(got) != "[]" {
		t.Fatalf("BackedUp JSON = %s (%v), want []", got, err)
	}
	matches, err := filepath.Glob(filepath.Join(root, "*.ateam-backup-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("unexpected backup files: %v", matches)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestForceInitFailedBackupKeepsOriginal(t *testing.T) {
	docs := append(slices.Clone(harnessDocs), ".agents/contracts/reviewer.md", "openspec/config.yaml")
	for _, failing := range docs {
		t.Run(failing, func(t *testing.T) {
			root := t.TempDir()
			for _, rel := range docs {
				writeRel(t, root, rel, "# hand-written "+rel+"\n")
			}
			earlier := "an earlier backup\n"
			collision := failing + ".ateam-backup-20261024-130509"
			writeRel(t, root, collision, earlier)

			res, err := InitRepo(context.Background(), root, Options{Force: true, now: fixedClock()})
			if err == nil {
				t.Fatal("InitRepo succeeded although the backup path already existed")
			}
			for _, rel := range docs {
				if got := readRel(t, root, rel); got != "# hand-written "+rel+"\n" {
					t.Fatalf("%s replaced although a backup failed (%s): %q", rel, failing, got)
				}
			}
			if got := readRel(t, root, collision); got != earlier {
				t.Fatalf("existing backup overwritten: %q", got)
			}
			if len(res.Written) != 0 {
				t.Fatalf("files written although a backup failed: %v", res.Written)
			}
			if _, err := os.Stat(filepath.Join(root, ".agents", "README.md")); !os.IsNotExist(err) {
				t.Fatalf(".agents/README.md created although a backup failed: %v", err)
			}
			for _, b := range res.BackedUp {
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(b))); err != nil {
					t.Fatalf("reported backup %s missing: %v", b, err)
				}
			}
		})
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestForceInitFailureAfterBackupReportsBackups(t *testing.T) {
	root := t.TempDir()
	hand := "# Mine\n"
	writeRel(t, root, "AGENTS.md", hand)
	// A read-only skills directory reads as empty (no backups needed) but makes
	// the write loop's mkdir fail after the AGENTS.md backup is made.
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

	res, err := InitRepo(context.Background(), root, Options{Force: true, now: fixedClock()})
	if err == nil {
		t.Fatal("InitRepo succeeded although .agents/skills is read-only")
	}
	backup := "AGENTS.md.ateam-backup-20261024-130509"
	if !slices.Equal(res.BackedUp, []string{backup}) {
		t.Fatalf("BackedUp on failure = %v, want [%s]", res.BackedUp, backup)
	}
	if got := readRel(t, root, backup); got != hand {
		t.Fatalf("backup bytes = %q, want %q", got, hand)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestForceInitBacksUpEveryEditedFileItReplaces(t *testing.T) {
	// #615: after init, an adopter appended to a contract, a skill, the OpenSpec
	// config and AGENTS.md; --force backed up only AGENTS.md and lost the rest.
	root := t.TempDir()
	if _, err := InitRepo(context.Background(), root, Options{}); err != nil {
		t.Fatal(err)
	}
	edited := []string{".agents/contracts/reviewer.md", ".agents/skills/preflight/SKILL.md", "AGENTS.md", "openspec/config.yaml"}
	for _, rel := range edited {
		writeRel(t, root, rel, readRel(t, root, rel)+"\nOur own rule for "+rel+".\n")
	}
	want := map[string]string{}
	for _, rel := range edited {
		want[rel+".ateam-backup-20261024-130509"] = readRel(t, root, rel)
	}
	res, err := InitRepo(context.Background(), root, Options{Force: true, now: fixedClock()})
	if err != nil {
		t.Fatal(err)
	}
	wantList := []string{
		".agents/contracts/reviewer.md.ateam-backup-20261024-130509",
		".agents/skills/preflight/SKILL.md.ateam-backup-20261024-130509",
		"AGENTS.md.ateam-backup-20261024-130509",
		"openspec/config.yaml.ateam-backup-20261024-130509",
	}
	if !slices.Equal(res.BackedUp, wantList) {
		t.Fatalf("BackedUp = %v, want %v: every edited file --force replaces needs a backup, untouched ones none", res.BackedUp, wantList)
	}
	for backup, bytes := range want {
		if got := readRel(t, root, backup); got != bytes {
			t.Fatalf("%s = %q, want the edited bytes %q", backup, got, bytes)
		}
	}
	templates := defaultTemplateFiles()
	for _, rel := range edited {
		if got := readRel(t, root, rel); got != templates[rel] {
			t.Fatalf("%s was not replaced by the template", rel)
		}
	}
	var found []string
	err = filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.Contains(path, ".ateam-backup-") {
			rel, _ := filepath.Rel(root, path)
			found = append(found, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(found)
	if !slices.Equal(found, wantList) {
		t.Fatalf("backup files on disk = %v, want %v", found, wantList)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestForceInitBackupLeavesClientConfigPreserved(t *testing.T) {
	root := t.TempDir()
	settings := `{"permissions":{"allow":["Bash(make test)"]}}`
	writeRel(t, root, ".claude/settings.json", settings)
	writeRel(t, root, "AGENTS.md", "# Mine\n")

	res, err := InitRepo(context.Background(), root, Options{Force: true, now: fixedClock()})
	if err != nil {
		t.Fatal(err)
	}
	if got := readRel(t, root, ".claude/settings.json"); got != settings {
		t.Fatalf("client config overwritten under --force: %q", got)
	}
	if !slices.Equal(res.BackedUp, []string{"AGENTS.md.ateam-backup-20261024-130509"}) {
		t.Fatalf("BackedUp = %v, want only the AGENTS.md backup", res.BackedUp)
	}
	if slices.Contains(res.Written, ".claude/settings.json") {
		t.Fatal("client config reported as written")
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Agent initialization and configuration parity
func TestForceInitReplacesSymlinkInsteadOfWritingThrough(t *testing.T) {
	root := t.TempDir()
	shared := filepath.Join(t.TempDir(), "shared-rules.md")
	hand := "# Shared rules\n\nUsed by several repos.\n"
	if err := os.WriteFile(shared, []byte(hand), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(shared, filepath.Join(root, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}

	res, err := InitRepo(context.Background(), root, Options{Force: true, now: fixedClock()})
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(shared)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != hand {
		t.Fatalf("symlink target was rewritten: %q", got)
	}
	fi, err := os.Lstat(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !fi.Mode().IsRegular() {
		t.Fatalf("AGENTS.md mode = %v, want a regular file", fi.Mode())
	}
	if got := readRel(t, root, "AGENTS.md"); got != defaultTemplateFiles()["AGENTS.md"] {
		t.Fatal("AGENTS.md was not replaced by the template")
	}
	backup := "AGENTS.md.ateam-backup-20261024-130509"
	if !slices.Equal(res.BackedUp, []string{backup}) {
		t.Fatalf("BackedUp = %v, want [%s]", res.BackedUp, backup)
	}
	if got := readRel(t, root, backup); got != hand {
		t.Fatalf("backup bytes = %q, want the target's %q", got, hand)
	}
}
