# Tasks: t3code-profile

## 1. Approval

- [x] 1.1 Owner approved `proposal.md`, `design.md` and the spec deltas at sha256:854955d03f84 (2026-12-08), recommended options: "approve t3code-profile at sha256:854955d03f84".

## 2. Implementation

- [ ] 2.1 D2 Claim wording (`AGENTS.md:99`, `.agents/protocol.md:30`, `internal/bootstrap/templates.go:541`, `internal/bootstrap/reviewrecord.go:27`): drop the T3 worktree-mode exemption; T3 sentence says claim with `git worktree add` and bind the thread. Accept: `TestInitClaimNamesHostCreatedWorktrees` asserts the new sentence and no exemption, in both record modes.
- [ ] 2.2 D2 docs and skill: `docs/hosts.md` T3 section ("ateam wins" first, opt-in, worktree advice replaced), support-table row; `.agents/skills/coordinate/SKILL.md:30` binds T3 launches to a `.worktrees/` checkout. Accept: `ateam doctor --check` parity.
- [ ] 2.3 D1 `internal/state/settings.go:21` and `internal/bootstrap/profiles.go:20`: add `t3code` with no skills. Accept: settings validation accepts it.
- [ ] 2.4 D1 init gates (`internal/bootstrap/templates.go:506`, the pickup/handoff skill bodies, both Claim steps): without the profile, omit the card, strip each card paragraph and the T3 Claim sentence. Accept: new test for both scenarios ("No profile, no T3 output", "Profile on"); mutation `detection` with the gate removed.
- [ ] 2.5 D1/D3 detection (`cmd/ateam/reviewlaunch.go:62,216,554`): read `T3CODE_THREAD_ID` only with the profile; `ATEAM_HOST` still wins. Accept: `TestDetectHost` rows for profile on, off, and explicit override; mutation `detection`.
- [ ] 2.6 This repository: `.agents/ateam.json` with `"profiles": ["t3code"]`. Accept: `ateam doctor --check` green here.
- [ ] 2.7 `task verify`, `ateam doctor --check`.

## 3. Close

- [ ] 3.1 After the approving review record: archive this change in a document-only commit, ask for the owner's `gate-change-approved` at the live head, and arm auto-merge.
