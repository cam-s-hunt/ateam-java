package bootstrap

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/c360studio/ateam/internal/review"
	"github.com/c360studio/ateam/internal/state"
)

// profileFS holds each opt-in profile's skills (#1). They live here, not under this repository's own
// .agents/skills, so ateam itself does not load them; ateam init copies them only into a repository whose
// .agents/ateam.json names the profile.
//
//go:embed profiles
var profileFS embed.FS

// profileSkills lists each profile's canonical skills; doctor checks them like the built-in canonical skills
// when the profile is named. Every name in state.KnownProfiles has an entry.
var profileSkills = map[string][]string{
	"osh":               {"osh-driver", "osh-node", "osh-consys"},
	state.ProfileT3Code: nil, // no skills; applyT3Profile gates its init output
}

// addProfileFiles adds every file under profiles/<name>/skills as .agents/skills/..., plus the Claude and
// Gemini adapters for each of the profile's skills.
func addProfileFiles(files map[string]string, profiles []string) {
	for _, p := range profiles {
		if len(profileSkills[p]) == 0 {
			continue // a profile such as t3code adds no skills; it gates other init output (#7)
		}
		dir := "profiles/" + p + "/skills"
		err := fs.WalkDir(profileFS, dir, func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := profileFS.ReadFile(name)
			if err != nil {
				return err
			}
			files[".agents/skills/"+strings.TrimPrefix(name, dir+"/")] = string(b)
			return nil
		})
		if err != nil {
			panic("bootstrap: profile " + p + " is not embedded: " + err.Error()) // a build-time programming error
		}
		for _, s := range profileSkills[p] {
			addSkillAdapters(files, s)
		}
	}
}

// expectedSkills is the canonical skill list plus the skills of each profile root's settings name. Unreadable
// settings add none; checkTeamSettings reports that error.
func expectedSkills(root string) []string {
	names := append([]string{}, canonicalSkills...)
	settings, _, err := state.LoadSettings(root)
	if err != nil {
		return names
	}
	for _, p := range settings.Profiles {
		names = append(names, profileSkills[p]...)
	}
	return names
}

// applyT3Profile drops everything T3-specific from init output unless the t3code profile is on (#7):
// the card, the card paragraph in the pickup and handoff skills, and the Claim step's T3 sentence.
func applyT3Profile(files map[string]string, on bool) {
	if on {
		return
	}
	delete(files, t3CardPath)
	for skill, card := range map[string][2]string{"pickup": {"Pickup", "../handoff/t3-card.html"}, "handoff": {"Handoff", "t3-card.html"}} {
		rel := ".agents/skills/" + skill + "/SKILL.md"
		files[rel] = strings.Replace(files[rel], "\n\n"+t3CardParagraph(card[0], card[1]), "", 1)
	}
	files[".agents/protocol.md"] = strings.ReplaceAll(files[".agents/protocol.md"], t3ClaimClause, "")
	for rel, clauses := range t3SkillClauses {
		for _, c := range clauses {
			files[rel] = strings.ReplaceAll(files[rel], c, "")
		}
	}
}

// t3SkillClauses are the T3 Code clauses inside shared skills that applyT3Profile removes without the profile:
// the coordinator's T3 launch tool and T3 detection rule, and the reviewer's T3 --from note.
// TestT3ProfileGatesInitOutput fails if a clause drifts and T3 text is left behind.
var t3SkillClauses = map[string][]string{
	".agents/skills/coordinate/SKILL.md": {
		", T3 Code `t3_thread_launch` with `workspaceStrategy` `existing_worktree` bound to the `.worktrees/` checkout you created with `git worktree add`, never T3's worktree mode",
		"`t3code` when `T3CODE_THREAD_ID` is set, ",
	},
	".agents/skills/review-pr/SKILL.md": {"; T3 Code reads yours from the environment"},
}

type t3Marker struct{ rel, marker, what string }

// t3Markers are everything applyT3Profile removes, so doctor and init cannot drift apart: the card
// paragraphs, the Claim sentence (by the fragment this repository's own wording shares with the template),
// and every t3SkillClauses entry. Changing the profile does not rewrite files init already wrote (it
// preserves them, as for merge_method), so doctor compares them with the profile; t3CardPath is checked by
// its presence. aip leaves out what the AIP variant of a file never carries (review-pr's T3 note).
func t3Markers(aip bool) []t3Marker {
	out := []t3Marker{
		{".agents/skills/pickup/SKILL.md", t3CardCondition, "the T3 card paragraph"},
		{".agents/skills/handoff/SKILL.md", t3CardCondition, "the T3 card paragraph"},
		{".agents/protocol.md", "T3's worktree mode", "the Claim step's T3 sentence"},
	}
	for _, rel := range slices.Sorted(maps.Keys(t3SkillClauses)) {
		if aip && rel == ".agents/skills/review-pr/SKILL.md" {
			continue
		}
		for _, c := range t3SkillClauses[rel] {
			c = strings.TrimLeft(c, ",; ")
			out = append(out, t3Marker{rel, strings.TrimSpace(c), fmt.Sprintf("the T3 clause %q", c)})
		}
	}
	return out
}

// checkProfileSkills reports the skills of each profile root's settings do not name that are still installed (#11):
// dropping a profile leaves its skills and adapters loaded by every agent, and expectedSkills stops checking them.
// Like checkT3Profile it names the fix and deletes nothing. Unreadable settings are checkTeamSettings' report.
func checkProfileSkills(root string) []string {
	settings, _, err := state.LoadSettings(root)
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range slices.Sorted(maps.Keys(profileSkills)) {
		if settings.HasProfile(p) {
			continue
		}
		for _, skill := range profileSkills[p] {
			for _, rel := range []string{".agents/skills/" + skill + "/SKILL.md", ".claude/skills/" + skill + "/SKILL.md", ".gemini/commands/" + skill + ".toml"} {
				if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
					out = append(out, fmt.Sprintf("%s: left over although %s does not name the %s profile; delete the %s skill and its adapters, or name the profile", rel, state.SettingsPath, p, skill))
				}
			}
		}
	}
	return out
}

// checkT3Profile reports generated T3 content that disagrees with the t3code profile (#7): missing with the
// profile on, left over with it off. It names the fix and changes nothing: an adopter's edited file or card
// is theirs to replace or delete. Missing files and unreadable settings are other checks' reports.
func checkT3Profile(root string) []string {
	settings, _, err := state.LoadSettings(root)
	if err != nil {
		return nil
	}
	on := settings.HasProfile(state.ProfileT3Code)
	record, err := policyReviewRecord(root)
	if err != nil {
		return nil // checkReviewSetup reports an unreadable policy
	}
	const fix = "; run `ateam init --force`, which backs up each differing file before replacing it, or edit it by hand"
	var out []string
	for _, m := range t3Markers(record == review.RecordAIP) {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(m.rel)))
		if err != nil {
			continue
		}
		switch has := strings.Contains(string(data), m.marker); {
		case on && !has:
			out = append(out, fmt.Sprintf("%s: missing %s although %s names the %s profile%s", m.rel, m.what, state.SettingsPath, state.ProfileT3Code, fix))
		case !on && has:
			out = append(out, fmt.Sprintf("%s: still has %s although %s does not name the %s profile%s", m.rel, m.what, state.SettingsPath, state.ProfileT3Code, fix))
		}
	}
	_, err = os.Stat(filepath.Join(root, filepath.FromSlash(t3CardPath)))
	switch {
	case on && errors.Is(err, fs.ErrNotExist):
		out = append(out, fmt.Sprintf("%s: missing although %s names the %s profile; run `ateam init`", t3CardPath, state.SettingsPath, state.ProfileT3Code))
	case !on && err == nil:
		out = append(out, fmt.Sprintf("%s: left over although %s does not name the %s profile; delete it, or name the profile", t3CardPath, state.SettingsPath, state.ProfileT3Code))
	}
	return out
}
