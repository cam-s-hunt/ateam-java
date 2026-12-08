# Design: restore-t3code

## Context

Opened in this run at `16ced31` (fork `main` after #6):

- Upstream `602595a` (upstream #717) removed T3 Code across 30 files; its archive `openspec/changes/archive/2026-12-08-remove-t3code-575/` lists each removed line. `git revert --no-commit 602595a` applied cleanly except `docs/hosts.md`, where upstream's later support-level table (`2eaad45`, upstream #720) conflicts.
- `cmd/ateam/reviewlaunch.go:66,79` (after the revert): `T3CODE_THREAD_ID` → host `t3code`, `return_to` the thread id. Tests: `cmd/ateam/reviewlaunch_test.go`.
- `.agents/hosts/t3code.toml` is a gate file (`scripts/gate-files.sh` lists `.agents/hosts/`).
- Card: `.agents/skills/handoff/t3-card.html`, `templates.go:20`, `internal/bootstrap/embedded.go`, `internal/bootstrap/templates.go`, `internal/bootstrap/t3card_test.go`.
- Claim rule: `AGENTS.md:99`, `.agents/protocol.md:30`, `internal/bootstrap/templates.go`, `internal/bootstrap/reviewrecord.go:27`.
- Specs: the four `harness` and one `model-review` Requirements upstream's archive names.

## Goals / Non-Goals

**Goals:** T3 Code works as it did in v0.4.17, and everything else v0.4.18 brought stays.

**Non-goals:** upstreaming; new T3 behaviour; editing upstream's archive.

## Decisions

**D1. How to restore.** (a) *Recommended:* `git revert` of `602595a` without its archive, plus a resolved `docs/hosts.md`. Cost: about 250 lines back, one gate approval. It is mechanical and checkable against `602595a^`. (b) Re-implement T3 support by hand: more review surface for the same result. (c) Pin the fork at v0.4.17: loses v0.4.18's coordinator and policy work, including `judge_gate_proposals`. *Adopter seam:* projects initialised from this fork get the T3 card and claim wording back on their next `ateam init`. Doing nothing leaves T3 threads on plain-terminal behaviour.

**D2. Record.** (a) *Recommended:* keep upstream's archive as written, and add a support-table row naming this fork's divergence. (b) Delete the archive with the revert: rewrites history the fork merged. *Adopter seam:* none.

**D3. Future syncs.** (a) *Recommended:* treat T3 removals as conflicts resolved in T3's favour; the support-table row is the marker a syncer reads. (b) Re-decide at every sync: repeats this ruling. *Adopter seam:* none.

## Risks / Trade-offs

- Upstream will keep changing host code without T3 in mind, so each sync may need a small conflict fix or a test update for the T3 rows.
- T3 detection is exercised by unit tests and this fork's daily use, not by upstream CI.

## Migration Plan

Single PR. Nothing to migrate in `.ateam/` state.

## Open Questions

None beyond D1–D3; each is answered by its recommended option unless the owner names another.
