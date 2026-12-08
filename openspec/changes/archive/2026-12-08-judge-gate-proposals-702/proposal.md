# Proposal: judge-gate-proposals-702
Approved-by: cglusky (2026-12-08) sha256:8ea2974eb56a

## Track

`design`: it touches a gate file (`internal/review/policy.go`, which parses `.agents/review-policy.json`), adds a policy setting an adopting repository can set, and adds a spec Requirement.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **D1. A judge may approve only the proposal of a gate-file change, never the final gate approval** (recommended). With the new setting on, a gate-file change's proposal is judged like any other, so you are no longer asked for it. You are still asked for the final yes at the pull request's live head before it merges, exactly as today. Alternative: let a judge give that final yes too, which removes your last check on a change to the merge gate itself.
- **D2. A separate on/off setting, off unless you turn it on, that works only alongside hold-my-beer** (recommended). Repositories that already run hold-my-beer keep stopping for gate-file proposals until someone opts in. Alternative: make hold-my-beer itself cover gate-file proposals, which changes what teams already opted into without asking them.
- **D3. Only the setting as it stands on the main branch counts** (recommended). A pull request that turns the setting on cannot get its own proposal judged; its proposal still comes to you. Alternative: read the setting from the pull request's own copy, which lets a change switch on its own judging.
- **D4. No new automatic check** (recommended). The judge and coordinator instructions carry the rule, as they do today for gate-file proposals. Alternative: the spec check also rejects a judge's approval on a gate-file change while the setting is off, which needs the gate-file list kept in a second place.
- **D5. This change ships the setting switched off in this repository** (recommended). Turning it on here is a one-line follow-up you approve. Alternative: switch it on in this same pull request, which your final gate approval of this pull request would then cover.

## Why

#702: in the v0.4.17 run, four of 18 units touched gate files and each stopped for your proposal approval (#624 twice), about half of that run's owner prompts. You asked for an opt-in way to let a judge approve those.

## What Changes

1. `internal/review/policy.go`: an optional boolean `judge_gate_proposals`, absent meaning false; parse test.
2. `.agents/contracts/judge.md` and `.agents/contracts/coordinator.md` (shipped by `ateam init`): a gate-file proposal is judged only while the default branch's policy sets both `hold_my_beer` and `judge_gate_proposals`; `gate-change-approved` stays the owner's.
3. `docs/model-review.md` § Hold-my-beer and `docs/daily-use.md`: the setting.
4. A new spec Requirement, *Judge approval of gate-file proposals under a second opt-in*; literals in `internal/bootstrap/coordinator_test.go`.

## Scope & Non-Goals

- **In-bounds:** the files above.
- **Non-goals:** the final `gate-change-approved` (D1), `scripts/gate-files.sh` and the workflows (unchanged), a `spec:check` rule (D4), turning the setting on here (D5), and spec-check's existing reading of `hold_my_beer` from the checkout (see `design.md` Risks).

## Definition of Done

- The policy parses the setting and rejects a non-boolean; the shipped contracts carry the new sentences and the shipped-text test asserts them; a non-destructive mutation of each shows `detection`.
- `task verify`, `ateam doctor --check`, `ateam bench --selftest` green; your gate approval at the live head; change archived per the Close rule.
