package bootstrap

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	ateam "github.com/c360studio/ateam"
)

// The thirteen instruction files init ships unchanged come from the root
// package's embed, and init writes every one of them (#619).
// spec: harness / Agent initialization and configuration parity
func TestEmbeddedTemplatesShip(t *testing.T) {
	var paths []string
	err := fs.WalkDir(ateam.Templates, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			paths = append(paths, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	want := []string{
		".agents/contracts/architect.md",
		".agents/contracts/coordinator.md",
		".agents/contracts/developer.md",
		".agents/contracts/judge.md",
		".agents/contracts/reviewer.md",
		".agents/skills/cleanup/SKILL.md",
		".agents/skills/coordinate/SKILL.md",
		".agents/skills/design/SKILL.md",
		".agents/skills/handoff/SKILL.md",
		".agents/skills/handoff/t3-card.html",
		".agents/skills/pickup/SKILL.md",
		".agents/skills/prepare/SKILL.md",
		".agents/skills/review-pr/SKILL.md",
	}
	if strings.Join(paths, "\n") != strings.Join(want, "\n") {
		t.Fatalf("embedded paths = %q, want %q", paths, want)
	}

	dir := t.TempDir()
	// With the t3code profile every embedded file ships verbatim; without it, applyT3Profile trims the T3 parts (#7).
	if err := os.MkdirAll(filepath.Join(dir, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".agents", "ateam.json"), []byte(`{"version": 1, "profiles": ["t3code"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	for _, rel := range want {
		src, _ := ateam.Templates.ReadFile(rel)
		if len(src) == 0 {
			t.Errorf("embedded %s is empty", rel)
		}
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("init did not write %s: %v", rel, err)
			continue
		}
		if string(got) != string(src) {
			t.Errorf("init wrote %s, but not the embedded file", rel)
		}
	}
}

// The AIP reviewer contract is the embedded one with its PR-comment record
// section swapped, so that section must stay the contract's tail (#619).
// spec: harness / Agent initialization and configuration parity
func TestEmbeddedReviewerContractEndsWithRecordSection(t *testing.T) {
	if !strings.HasSuffix(reviewerContract, reviewerRecordPRComment) {
		t.Fatal(".agents/contracts/reviewer.md no longer ends with reviewerRecordPRComment: the review_record: aip contract would keep the PR-comment record")
	}
	if aip := reviewerContractBody + reviewerRecordAIP; strings.Contains(aip, reviewerRecordPRComment) {
		t.Fatal("the review_record: aip reviewer contract still holds the PR-comment record section")
	}
}
