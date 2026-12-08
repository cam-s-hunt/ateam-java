# Design: remove-t3code-575

## Context

Opened in this run at `4773764` (`git grep -i -E 't3 ?code|t3code|T3CODE|t3-card|t3card|t3/'` outside `openspec/changes/archive/`):

- `cmd/ateam/reviewlaunch.go:55-86` `detectHost`: `T3CODE_THREAD_ID` → `t3code` (`:66-67`), `return_to` the thread id (`:78-79`); comment `:56-61`. `loadHostManifest` maps any host name to `.agents/hosts/<host>.toml`, so `ATEAM_HOST=t3code` with a leftover manifest still loads it, with an empty `return_to`.
- Tests: `cmd/ateam/reviewlaunch_test.go:61,69,72,73` (detection rows), `:140` and `:800` (shipped-manifest loops include `t3code`), `:520-524` (a T3 notify fixture).
- `.agents/hosts/t3code.toml` (gate file, `scripts/gate-files.sh` lists `.agents/hosts/`): launch "not yet run live".
- Card: `.agents/skills/handoff/t3-card.html`; `templates.go:20` (embed), `internal/bootstrap/embedded.go:20`, `embedded_test.go:40`, `internal/bootstrap/templates.go:502,536-545` (path, condition, paragraph), `t3card_test.go` (whole file); the paragraph in `.agents/skills/pickup/SKILL.md:40` and `.agents/skills/handoff/SKILL.md:42`.
- Claim rule: `AGENTS.md:99`, `.agents/protocol.md:30`, `internal/bootstrap/templates.go:532` (`protocolClaimStep`), `internal/bootstrap/reviewrecord.go:27` (`protocolClaimStepAIP`), `reviewrecord_test.go:169-185` (`TestInitClaimNamesHostCreatedWorktrees` asserts the T3 wording).
- Unprefixed-branch owner: `internal/state/state.go:3658-3660` (`worktreeHostOwner`, comment names T3), `state_test.go:2046-2115` (fixtures on `t3/...` branches). Added by `56b6f85` (#296).
- Coordinate skill launch list: `.agents/skills/coordinate/SKILL.md:30` ("T3 Code `t3_thread_launch`").
- Docs: `docs/hosts.md:3,23-31` (T3 section), `:51` (detection row), `:63` (shipped manifests), `:69` (T3 launch); `README.md:66,124`; `docs/adoption.md:78,267`; `docs/daily-use.md:100`.
- Specs: `harness` *Prune finished worktrees the caller owns* (`:1045` scenario example), *Host launch manifest* (`:1271,1279,1291`), *T3 Code in-thread confidence card* (`:1491-1509`), *Doctor warns on stale host manifests* (`:2186`); `model-review` *Reviewer notify commands name the host* (`:550`).
- `cmd/ateam/doctorhosts.go` has no T3 rule; doctor needs no change.

## Goals / Non-Goals

**Goals:** no T3-only code, manifest, card, spec text or docs remain; every other host behaves exactly as before.

**Non-goals:** archived changes; cleanup tooling for adopters; #574's support table; Enjoy and herdr behaviour.

## Decisions

**D1. Remove all T3-only surface in one change.** (a) *Recommended:* delete detection, manifest, card, tests, spec Requirement and doc section together, as the owner ruled. Cost: about 250 deleted lines, one gate-file approval. Forecloses nothing: it returns from git history (`56b6f85`, `#300`, `#304`). (b) Keep `t3code.toml` as an unverified reference: leaves a gate file every host change must still read, which is the cost #575 named. *Adopter seam:* inside a T3 thread, `ateam review request` now detects herdr, Enjoy or `cli` and prints the launch; `ATEAM_HOST=t3code` with a copied manifest still expands it but has no `return_to`, so a launch naming `{return_to}` exits 2 asking for `--return-to`.

**D2. Unprefixed-branch owner lookup.** (a) *Recommended:* keep `worktreeHostOwner` and its scenario; reword its comment and the scenario example to "a branch with no agent prefix, made by hand or by a host", and rename the test branches from `t3/...` to `feature/...`. Cost: text only. It still names the owner of any hand-made branch, which pickup otherwise leaves as `owner unknown`. (b) Delete it as T3-only: about 30 lines less, but a regression for hand-made branches, which a person or any host can still create. *Adopter seam:* none; output unchanged.

**D3. Adopters' leftover files.** (a) *Recommended:* `ateam init` stops writing the card and the skill paragraph; an existing `t3-card.html` or `t3code.toml` stays and is inert (no skill reads the card; no host is detected as `t3code`). `docs/hosts.md` gets one line saying so. Cost: one doc line. (b) Have doctor warn on, or init delete, the leftover files: new mechanism under the feature freeze, and deleting files init did not just write risks a local edit. *Adopter seam:* doing nothing leaves two dead files; a doctor parity run after `ateam init` refreshes the skills shows no drift.

## Risks / Trade-offs

- Someone on a sem* or bb* repository may still run T3 Code; nobody said so on #575 before the ruling. They keep plain-terminal behaviour.
- #574 (host support levels, open) edits `docs/hosts.md`; textual conflicts only.

## Migration Plan

Single PR. Adopters pick it up on their next `ateam init`; nothing to migrate in `.ateam/` state.

## Open Questions

None beyond D1–D3; each is answered by its recommended option unless the owner names another.
