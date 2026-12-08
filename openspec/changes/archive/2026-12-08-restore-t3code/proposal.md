# Proposal: restore-t3code
Approved-by: cam-s-hunt (2026-12-08) sha256:e07aa4e673d1

## Track

`design`: it restores the gate file `.agents/hosts/t3code.toml`, adds back a `harness` Requirement, and touches two capabilities (`harness`, `model-review`). See `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Restore T3 Code support by reverting upstream's removal in one pull request** (D1). Inside a T3 Code thread, ateam again detects the `t3code` host, the T3 reviewer launch file comes back, and pickup and handoff draw the T3 card again. Enjoy, herdr and plain-terminal behaviour is unchanged. Because the launch file is a gate file, the pull request needs your gate approval at the end.
- **Keep upstream's archived removal record as written, and mark the fork's divergence in the host guide** (D2). History stays honest, and the host guide's support table gains a T3 Code row saying this fork keeps it.
- **Future upstream syncs keep T3 Code** (D3). Whoever syncs this fork with upstream treats any further T3 removal as a conflict to resolve in T3's favour, unless you rule otherwise.

## Why

Owner request, 2026-12-08: "Can we keep the T3 compatibility? I know that was removed, but we need it back". This fork's own sessions run in T3 Code, and upstream v0.4.18 (merged here in #6) removed T3 Code support (upstream #575).

## What Changes

1. Revert upstream commit `602595a` (upstream #717) except its archived OpenSpec change: detection, `t3code.toml`, the T3 card and its tests, the claim-rule wording, and the docs.
2. `docs/hosts.md`: resolve the conflict with upstream's later support-level table by adding a T3 Code row.
3. Spec deltas: add back *T3 Code in-thread confidence card*; restore the T3 wording in four Requirements.

## Scope & Non-Goals

- **In-bounds:** the files `602595a` touched outside `openspec/changes/archive/`, and the support-table row.
- **Non-goals:** sending this back upstream; new T3 features; changing upstream's archived change; any other host's behaviour.

## Definition of Done

- `git diff 602595a^ HEAD -- <the files 602595a touched, archive excluded>` shows only changes upstream made after `602595a`, plus the support-table row.
- `TestDetectHost`: `T3CODE_THREAD_ID` selects `t3code` with its thread id as `return_to`. `task mutate:check` reports `detection` with the T3 case removed.
- `task verify` and `ateam doctor --check` are green; the owner's `gate-change-approved` is at the final head; the change is archived per the Close rule.
