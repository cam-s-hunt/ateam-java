# Design: t3code-profile

## Context

Opened in this run on branch `claude/restore-t3code` (PR #8, after the `restore-t3code` archive at `3e4888d`):

- Profiles: `internal/state/settings.go:21` `KnownProfiles = {"osh"}`. `internal/bootstrap/profiles.go:20-62`: `profileSkills`, `addProfileFiles`, `expectedSkills`. Init calls `addProfileFiles` in `internal/bootstrap/reviewrecord.go:87,100`.
- Card: `internal/bootstrap/templates.go:506` writes `t3CardPath` unconditionally. `:545-553` `t3CardCondition` and `t3CardParagraph`. The paragraph sits in the canonical `.agents/skills/{pickup,handoff}/SKILL.md`, embedded verbatim (`templates.go:372-373`).
- Claim: `internal/bootstrap/templates.go:541` `protocolClaimStep` and `reviewrecord.go:27` `protocolClaimStepAIP` both carry `herdr, T3 Code)` and `T3 Code names its own t3/<topic>` at the base; `AGENTS.md:99`; `.agents/protocol.md:30`. Test: `internal/bootstrap/reviewrecord_test.go:170` `TestInitClaimNamesHostCreatedWorktrees`.
- Detection: `cmd/ateam/reviewlaunch.go:62` `detectHost(getenv)`, called at `:216` (request) and `:554` (notify). Test: `TestDetectHost`.
- Overlaps named in upstream ateam #732 (read 2026-12-08): T3's worktree mode, checkpoints and cleanup run `git clean`/`git reset`, which can delete uncommitted work and `.ateam/` state; T3's workflows, handoffs and PR watch overlap the coordinator. `docs/hosts.md` "T3 Code hosts" already says not to use revert-to-checkpoint, the commit dialog or PR refresh.

## Decisions

**D1. How T3 is made optional.** (a) *Recommended:* a `t3code` profile in `.agents/ateam.json`, reusing the profile setting, its validation and doctor's unknown-profile check. Cost: one map entry, gates in init (card file, two paragraphs, one Claim sentence) and in detection. (b) A new `hosts` key: a second mechanism for the same "opt in to an extra" idea. (c) Leave it always on: every adopter gets T3 text they did not ask for. *Adopter seam:* a team that never names the profile sees v0.4.18 behaviour; one that names it gets everything PR #8 restores.

**D2. Precedence.** (a) *Recommended:* state it in the instructions agents already read (Claim rule, host guide, coordinate skill) and remove the T3 worktree-mode Claim exemption. Cost: wording and one test. (b) Also enforce it with a hook warning when the session's checkout is outside `.worktrees/`: catches drift, but adds hook code on the <10 ms path for one host. Left for a later issue if drift is seen. *Adopter seam:* with the profile on, T3 worktree-mode threads are now off-rule; existing `t3/` worktrees still show in pickup with their owner.

**D3. Explicit host override.** (a) *Recommended:* `ATEAM_HOST=t3code` keeps working without the profile, since it names a repository-owned manifest deliberately. (b) Refuse it without the profile: blocks an adopter maintaining their own file, which #732 describes. *Adopter seam:* none.

## Risks / Trade-offs

- Init output now depends on the profile in two skills and the protocol, so parity checks must read settings. `expectedSkills` already does; the same settings read is reused.
- Detection needs the repository root to read settings. Both callers already have it.

## Migration Plan

Single PR (#8). Existing adopters of this fork that relied on T3 behaviour add `"profiles": ["t3code"]` and rerun `ateam init`.

## Open Questions

None beyond D1–D3.
