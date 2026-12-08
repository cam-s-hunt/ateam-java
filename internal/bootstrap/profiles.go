package bootstrap

import (
	"embed"
	"io/fs"
	"strings"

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
