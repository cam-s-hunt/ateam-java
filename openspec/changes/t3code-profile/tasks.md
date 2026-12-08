# Tasks: t3code-profile

## 1. Approval

- [x] 1.1 Owner approved `proposal.md`, `design.md` and the spec deltas at sha256:854955d03f84 (2026-12-08), recommended options: "approve t3code-profile at sha256:854955d03f84".

## 2. Implementation

- [x] 2.1 D2 Claim wording (`AGENTS.md:99`, `.agents/protocol.md:30`, `internal/bootstrap/templates.go:541`, `internal/bootstrap/reviewrecord.go:27`): drop the T3 worktree-mode exemption; T3 sentence says claim with `git worktree add` and bind the thread. Accept: `TestInitClaimNamesHostCreatedWorktrees` asserts the new sentence and no exemption, in both record modes.
- [x] 2.2 D2 docs and skill: `docs/hosts.md` T3 section ("ateam wins" first, opt-in, worktree advice replaced), support-table row; `.agents/skills/coordinate/SKILL.md:30` binds T3 launches to a `.worktrees/` checkout. Accept: `ateam doctor --check` parity.
- [x] 2.3 D1 `internal/state/settings.go:21` and `internal/bootstrap/profiles.go:20`: add `t3code` with no skills (`state.ProfileT3Code`, `Settings.HasProfile`); `addProfileFiles` skips a profile with no skills (it panicked on the missing embedded directory). Accept: settings validation accepts it; `TestProfileSkillsMatchEmbeddedDirectories` allows a skill-less profile only with no embedded directory.
- [x] 2.4 D1 init gates (`applyT3Profile` in `internal/bootstrap/profiles.go`, called from both `templateFiles` paths): without the profile, omit the card, strip each card paragraph, the T3 Claim sentence (`t3ClaimClause`) and the T3 clauses in the coordinate and review-pr skills (`t3SkillClauses`). Accept: `TestT3ProfileGatesInitOutput` (default and AIP record modes scanned for any T3 text; profile on writes card, paragraphs and Claim sentence); `ateam mutate` with the gate forced off: `detection`.
- [x] 2.5 D1/D3 detection (`cmd/ateam/reviewlaunch.go`, `detectHost(getenv, t3)`, `t3ProfileOn(root)` at both callers): read `T3CODE_THREAD_ID` only with the profile; `ATEAM_HOST` still wins. Accept: `TestDetectHost` rows `t3code-profile-off`, `t3code-profile-off-alone`, `t3code-override-profile-off`; `ateam mutate` with the profile check removed: `detection`. `TestReviewNotifyNeedsReturnTo` writes the profile for its T3 rows.
- [x] 2.6 This repository: `.agents/ateam.json` with `"profiles": ["t3code"]`; `docs/adoption.md` settings table and `docs/hosts.md` opt-in paragraph. Accept: `ateam doctor --check` 0 violations here.
- [x] 2.7 `task verify`, `ateam doctor --check`. Done at 4eb838d: `task verify` exit 0; doctor 0 violations (warnings: stale local binary and MCP process, build provenance).
- [x] 2.8 Review round 4 (REQUEST CHANGES at 9e1ba26). Finding 1: a profile switch left stale or missing T3 text and doctor passed; `checkT3Profile` (in `CheckParity`) now reports each file whose T3 marker disagrees with the profile, and a left-over card, naming `ateam init --force` or a hand edit, and never deletes. Accept: `TestT3ProfileSwitchReportedByDoctor` (off to on and on to off, default and AIP, then `--force` and card removal); mutation removing the left-over case: `detection`. Finding 2: an unreadable `.agents/ateam.json` read as profile off; `t3ProfileOn` returns the error and `hostOrExit` makes request and notify exit 2 before routing, unless `ATEAM_HOST` is set. Accept: `TestReviewHostNeedsReadableSettings` (request and notify with T3 and herdr markers: exit 2, nothing dispatched; explicit `ATEAM_HOST=t3code` still sends); mutation reading the error as off: `detection`. Non-blocking: the no-T3 scan now bans `T3`, `t3code`, `t3-card`, `t3_thread`. Docs: `docs/hosts.md` opt-in paragraph and `docs/adoption.md` settings row.

## 3. Close

- [ ] 3.1 After the approving review record: archive this change in a document-only commit, ask for the owner's `gate-change-approved` at the live head, and arm auto-merge.
