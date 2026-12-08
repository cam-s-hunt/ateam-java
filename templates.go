// Package ateam holds the instruction files that ateam init ships unchanged
// from this repository (#619). It is for internal/bootstrap; the files are the
// repository's own, so there is one copy to edit.
package ateam

import "embed"

// Templates holds each file at its repository-relative path. Paths are listed
// one by one because go:embed skips dot-directories matched by a pattern.
//
//go:embed .agents/contracts/architect.md
//go:embed .agents/contracts/coordinator.md
//go:embed .agents/contracts/developer.md
//go:embed .agents/contracts/judge.md
//go:embed .agents/contracts/reviewer.md
//go:embed .agents/skills/cleanup/SKILL.md
//go:embed .agents/skills/coordinate/SKILL.md
//go:embed .agents/skills/design/SKILL.md
//go:embed .agents/skills/handoff/SKILL.md
//go:embed .agents/skills/handoff/t3-card.html
//go:embed .agents/skills/pickup/SKILL.md
//go:embed .agents/skills/prepare/SKILL.md
//go:embed .agents/skills/review-pr/SKILL.md
var Templates embed.FS
