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
	"osh": {"osh-driver", "osh-node", "osh-consys"},
}

// addProfileFiles adds every file under profiles/<name>/skills as .agents/skills/..., plus the Claude and
// Gemini adapters for each of the profile's skills.
func addProfileFiles(files map[string]string, profiles []string) {
	for _, p := range profiles {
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
