package bootstrap

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The card ateam init writes stays static and small, and each skill carries the
// card paragraph once, behind the T3 condition (#304).
// spec: harness / T3 Code in-thread confidence card
func TestT3CardTemplate(t *testing.T) {
	root, _ := initWith(t, "", t3Settings)
	card, err := os.ReadFile(filepath.Join(root, t3CardPath))
	if err != nil {
		t.Fatal(err)
	}
	if violations := t3CardViolations(string(card)); len(violations) != 0 {
		t.Fatalf("generated card: %v", violations)
	}
	for _, tc := range []struct{ dir, skill, kind, link string }{
		{root, "pickup", "Pickup", "../handoff/t3-card.html"},
		{root, "handoff", "Handoff", "t3-card.html"},
		// The repository's own canonical skills carry the same paragraph.
		{filepath.Join("..", ".."), "pickup", "Pickup", "../handoff/t3-card.html"},
		{filepath.Join("..", ".."), "handoff", "Handoff", "t3-card.html"},
	} {
		body, err := os.ReadFile(filepath.Join(tc.dir, ".agents", "skills", tc.skill, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		if n := strings.Count(text, "html_render"); n != 2 {
			t.Errorf("%s/%s: html_render named %d times, want 2 (condition and call)", tc.dir, tc.skill, n)
		}
		if n := strings.Count(text, t3CardParagraph(tc.kind, tc.link)); n != 1 {
			t.Errorf("%s/%s: card paragraph appears %d times, want 1", tc.dir, tc.skill, n)
		}
		if !strings.HasPrefix(t3CardParagraph(tc.kind, tc.link), t3CardCondition) {
			t.Errorf("card paragraph does not begin with the T3 condition")
		}
	}
	repoCard, err := os.ReadFile(filepath.Join("..", "..", t3CardPath))
	if err != nil {
		t.Fatal(err)
	}
	if string(repoCard) != t3CardHTML {
		t.Errorf("%s differs from the bootstrap template", t3CardPath)
	}
}

// t3Settings turns on the t3code profile (#7).
const t3Settings = `{"version": 1, "profiles": ["t3code"]}`

// Without the t3code profile init writes nothing about T3 Code; with it, the card and both paragraphs (#7).
// spec: harness / T3 Code is an opt-in profile where ateam governs
func TestT3ProfileGatesInitOutput(t *testing.T) {
	offDefault, _ := initWithPolicy(t, "")
	offAIP, _ := initWithPolicy(t, `{"version":1,"review_record":"aip",`+recordTiers+`}`)
	for _, off := range []string{offDefault, offAIP} {
		scanNoT3(t, off)
	}
	_, on := initWith(t, "", t3Settings)
	if on[t3CardPath] == "" {
		t.Errorf("init with the profile did not write %s", t3CardPath)
	}
	for skill, card := range map[string][2]string{"pickup": {"Pickup", "../handoff/t3-card.html"}, "handoff": {"Handoff", "t3-card.html"}} {
		if n := strings.Count(on[".agents/skills/"+skill+"/SKILL.md"], t3CardParagraph(card[0], card[1])); n != 1 {
			t.Errorf("init with the profile: %s card paragraph appears %d times, want 1", skill, n)
		}
	}
	if !strings.Contains(on[".agents/protocol.md"], t3ClaimClause) {
		t.Errorf("init with the profile: protocol lacks the T3 Claim sentence")
	}
}

// Changing the profile does not rewrite files init already wrote, so doctor reports the mismatch both ways
// and names the fix; init --force replaces the generated text, and a left-over card is the adopter's to
// delete (#7, round 4).
// spec: harness / T3 Code is an opt-in profile where ateam governs
func TestT3ProfileSwitchReportedByDoctor(t *testing.T) {
	const off = `{"version": 1}`
	aip := `{"version":1,"review_record":"aip",` + recordTiers + `}`
	mustInit := func(root string, force bool) {
		t.Helper()
		if _, err := InitRepo(context.Background(), root, Options{Force: force}); err != nil {
			t.Fatalf("init: %v", err)
		}
	}
	has := func(got []string, frag string) bool {
		return slices.ContainsFunc(got, func(v string) bool { return strings.Contains(v, frag) })
	}
	markerFiles := []string{".agents/skills/pickup/SKILL.md", ".agents/skills/handoff/SKILL.md", ".agents/protocol.md", ".agents/skills/coordinate/SKILL.md"}
	for mode, policy := range map[string]string{"default": "", "aip": aip} {
		t.Run(mode+"-off-to-on", func(t *testing.T) {
			root, _ := initWith(t, policy, "")
			writeTeamSettings(t, root, t3Settings)
			mustInit(root, false)
			got := checkT3Profile(root)
			for _, rel := range markerFiles {
				if !has(got, rel+": missing") {
					t.Errorf("doctor did not report %s missing its T3 text: %q", rel, got)
				}
			}
			if want := mode == "default"; has(got, ".agents/skills/review-pr/SKILL.md: missing") != want {
				t.Errorf("%s: review-pr note reported missing = %t, want %t: %q", mode, !want, want, got)
			}
			if n := countPrefix(got, ".agents/skills/coordinate/SKILL.md: missing"); n != 2 {
				t.Errorf("coordinate: %d missing T3 clauses reported, want 2 (detection rule and launch clause): %q", n, got)
			}
			if !slices.Contains(CheckParity(root), got[0]) {
				t.Errorf("CheckParity does not carry the T3 profile report %q", got[0])
			}
			mustInit(root, true)
			if got := checkT3Profile(root); len(got) != 0 {
				t.Errorf("after init --force: %q, want none", got)
			}
		})
		// The "edit it by hand" path: repairing only part of what applyT3Profile removes leaves a report
		// for each clause still there, and finishing the edit clears doctor (#7, round 5).
		t.Run(mode+"-on-to-off-by-hand", func(t *testing.T) {
			root, _ := initWith(t, policy, t3Settings)
			writeTeamSettings(t, root, off)
			edit := func(rel, old string) {
				t.Helper()
				text := readRel(t, root, rel)
				if !strings.Contains(text, old) {
					t.Fatalf("%s lacks %q", rel, old)
				}
				writeRel(t, root, rel, strings.Replace(text, old, "", 1))
			}
			edit(".agents/skills/pickup/SKILL.md", "\n\n"+t3CardParagraph("Pickup", "../handoff/t3-card.html"))
			edit(".agents/skills/handoff/SKILL.md", "\n\n"+t3CardParagraph("Handoff", "t3-card.html"))
			edit(".agents/protocol.md", t3ClaimClause)
			edit(".agents/skills/coordinate/SKILL.md", t3SkillClauses[".agents/skills/coordinate/SKILL.md"][1])
			if err := os.Remove(filepath.Join(root, t3CardPath)); err != nil {
				t.Fatal(err)
			}
			got := checkT3Profile(root)
			if !has(got, ".agents/skills/coordinate/SKILL.md: still has the T3 clause \"T3 Code `t3_thread_launch`") {
				t.Errorf("partial repair: coordinate launch clause not reported: %q", got)
			}
			if want := mode == "default"; has(got, ".agents/skills/review-pr/SKILL.md: still has") != want {
				t.Errorf("%s partial repair: review-pr note reported = %t, want %t: %q", mode, !want, want, got)
			}
			edit(".agents/skills/coordinate/SKILL.md", t3SkillClauses[".agents/skills/coordinate/SKILL.md"][0])
			if mode == "default" {
				edit(".agents/skills/review-pr/SKILL.md", t3SkillClauses[".agents/skills/review-pr/SKILL.md"][0])
			}
			if got := checkT3Profile(root); len(got) != 0 {
				t.Errorf("after the full hand edit: %q, want none", got)
			}
			scanNoT3(t, root)
		})
		t.Run(mode+"-on-to-off", func(t *testing.T) {
			root, _ := initWith(t, policy, t3Settings)
			writeTeamSettings(t, root, off)
			mustInit(root, false)
			got := checkT3Profile(root)
			for _, rel := range append(markerFiles, t3CardPath) {
				if !has(got, rel+": ") {
					t.Errorf("doctor did not report left-over T3 text in %s: %q", rel, got)
				}
			}
			mustInit(root, true)
			if got := checkT3Profile(root); len(got) != 1 || !has(got, t3CardPath+": left over") {
				t.Errorf("after init --force: %q, want only the left-over card", got)
			}
			if err := os.Remove(filepath.Join(root, t3CardPath)); err != nil {
				t.Fatal(err)
			}
			if got := checkT3Profile(root); len(got) != 0 {
				t.Errorf("after deleting the card: %q, want none", got)
			}
		})
	}
	for mode, settings := range map[string]string{"fresh-off": "", "fresh-on": t3Settings} {
		root, _ := initWith(t, "", settings)
		if got := checkT3Profile(root); len(got) != 0 {
			t.Errorf("%s: %q, want none", mode, got)
		}
	}
}

func countPrefix(got []string, prefix string) int {
	n := 0
	for _, v := range got {
		if strings.HasPrefix(v, prefix) {
			n++
		}
	}
	return n
}

// scanNoT3 fails for any file under root that names T3 Code.
func scanNoT3(t *testing.T, root string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, t3CardPath)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("init without the profile wrote %s (stat err %v)", t3CardPath, err)
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, banned := range []string{"T3", "t3code", "t3-card", "t3_thread"} {
			if strings.Contains(string(b), banned) {
				t.Errorf("init without the profile: %s contains %q", path, banned)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The static checker itself names each limit a card can break.
// spec: harness / T3 Code in-thread confidence card
func TestT3CardViolations(t *testing.T) {
	cases := []struct{ name, mutate, want string }{
		{"script", strings.Replace(t3CardHTML, "</body>", "<script>x()</script></body>", 1), "<script"},
		{"remote url", strings.Replace(t3CardHTML, "</body>", `<img src="https://x/y.png"></body>`, 1), "http"},
		{"too big", strings.Replace(t3CardHTML, "</body>", strings.Repeat("x", 8192)+"</body>", 1), "8192"},
		{"row missing", strings.Replace(t3CardHTML, "{{MERGE}}", "", 1), "{{MERGE}}"},
		{"region missing", strings.Replace(t3CardHTML, "Agent-written (not verified)", "Notes", 1), "Agent-written"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(t3CardViolations(tc.mutate), "; ")
			if !strings.Contains(got, tc.want) {
				t.Fatalf("violations %q do not name %q", got, tc.want)
			}
		})
	}
}

// t3CardViolations lists every way a card breaks the Requirement's static limits.
func t3CardViolations(card string) []string {
	var out []string
	lower := strings.ToLower(card)
	if strings.Contains(lower, "<script") {
		out = append(out, "contains <script")
	}
	if strings.Contains(lower, "http") {
		out = append(out, "contains http")
	}
	if len(card) >= 8192 {
		out = append(out, "not under 8192 bytes")
	}
	for _, name := range []string{"{{PROPOSAL}}", "{{CLAIM}}", "{{GATES}}", "{{REVIEW}}", "{{MERGE}}", "{{GOAL}}", "{{DONE_WHEN}}"} {
		if !strings.Contains(card, name) {
			out = append(out, "missing "+name)
		}
	}
	if !strings.Contains(card, "Agent-written (not verified)") {
		out = append(out, "missing Agent-written region")
	}
	return out
}
