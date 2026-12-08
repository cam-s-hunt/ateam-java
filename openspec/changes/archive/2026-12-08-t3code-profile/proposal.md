# Proposal: t3code-profile
Approved-by: cam-s-hunt (2026-12-08) sha256:854955d03f84

## Track

`design`: it adds a `harness` Requirement, changes what `ateam init` writes (an adopter-facing surface), and changes host detection in `ateam review request`. See `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **T3 Code support is opt-in, through the profile setting the OSH work added** (D1). A team turns it on with `"profiles": ["t3code"]` in `.agents/ateam.json`. Without it, `ateam init` writes nothing about T3 Code: no card, no card paragraph in the pickup and handoff skills, and no T3 sentence in the Claim rule. `ateam review request` then treats a T3 thread like a plain terminal, as upstream v0.4.18 does. This repository turns the profile on for itself.
- **Where T3 Code and ateam conflict, ateam wins** (D2). With the profile on, a T3 thread claims work with `git worktree add` under `.worktrees/` on an agent-prefixed branch and binds the thread to that checkout. It never uses T3's own worktree mode or `t3/` branches, whose cleanup can delete uncommitted work and `.ateam/` state. ateam's handoff, pickup, state file, OpenSpec change and merge gate are the record. T3's thread history, handoffs, PR watch and workflows are conveniences, never a merge decision or a replacement for the coordinator.
- **An explicit `ATEAM_HOST=t3code` still works without the profile** (D3). A team that keeps its own `.agents/hosts/t3code.toml` can select it, as upstream allows today. The profile only controls automatic detection and what `init` writes.

## Why

Owner, 2026-12-08: "If there is a conflict between ateam and t3 in terms of workflow, memory, and state/context management I want ateam to win" (with upstream ateam #732 as background), and "can we make sure T3 is optional for ateam-java users?". PR #8 restored T3 support unconditionally and kept upstream v0.4.17's exemption that let T3's worktree mode and `t3/` branches stand in for ateam's Claim.

## What Changes

1. `state.KnownProfiles` gains `t3code`, which has no skills of its own.
2. `ateam init` without the profile: omits `.agents/skills/handoff/t3-card.html`, removes the card paragraph from the pickup and handoff skills, and removes the T3 sentence from the Claim step (both record modes). With the profile it writes all three.
3. `detectHost` reads `T3CODE_THREAD_ID` only when the profile is on. `ATEAM_HOST` overrides as before.
4. Claim wording (`AGENTS.md`, `.agents/protocol.md`, the init templates) drops the T3 worktree-mode exemption. The T3 sentence says to claim with `git worktree add` and bind the thread to that checkout.
5. `docs/hosts.md` T3 section: how to opt in; "ateam wins" stated first; the worktree-mode advice replaced. The coordinate skill binds T3 launches to a `.worktrees/` checkout.
6. `.agents/ateam.json` for this repository: `{"version": 1, "profiles": ["t3code"]}`.

## Scope & Non-Goals

- **In-bounds:** the files above and their tests.
- **Non-goals:** enforcing the precedence in hooks (for example, warning when a session runs outside `.worktrees/`); changing `t3code.toml`; any other host; upstreaming.

## Definition of Done

- Init in an empty directory writes no file or line containing `T3` or `t3code`. With `"profiles": ["t3code"]` it writes the card, both paragraphs, and the T3 Claim sentence. Neither mode writes `t3/<topic>` or a T3 Claim exemption.
- `TestDetectHost`: `T3CODE_THREAD_ID` selects `t3code` only with the profile on; without it, the next host or `cli`. Mutation checks give `detection` for the profile gate in init and in detection.
- `task verify` and `ateam doctor --check` are green in this repository (profile on); the change is archived per the Close rule; the owner's `gate-change-approved` is at the final head.
