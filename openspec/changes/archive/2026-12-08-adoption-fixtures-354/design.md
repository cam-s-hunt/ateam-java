# Design: adoption-fixtures-354

Drafted by claude (opus, medium) with the design skill. Ruling is the owner's. #349 settled D1 (npm only), D2 (Node 22 and 24, main `Verify` stays on 22) and D9 (committed trees under `testdata/adoption/`, `.fixture`-suffixed test sources, one script); this design covers what they left open.

## Context

Opened in this run at `eb7d9e2`:

- CI: both forges' `ci.yml` have two jobs, `verify` (Node `22`, `npm ci` at root and in `ui/`, `task build`, `doctor --check`, `task verify`, 15-minute timeout) and `required` (`needs: [verify]`, aggregates `needs.*.result`) (`.github/workflows/ci.yml:26-94`, `.gitea/workflows/ci.yml:26-100`). No browser install, no artifact upload. The last `main` run's `Verify` took 2 min 24 s (run 48142930818).
- Spec and test pin that shape: `harness/spec.md:697-764` (*Merge gate and CI workflow enforcement*: `Verify` 15 minutes, `required` needs `verify`, draft guard and draft name per job, every job on `ubuntu-24.04`); `internal/bootstrap/mergecheck_test.go:977` (`ciJobNames` = verify, required), `:1289-1360` (`ciWorkflowViolations`, `requiredNeeds`, verify timeout).
- Gitea: draft = `WIP:` title; job `name:` expressions and compound `always()` need Gitea 28.x (`harness/spec.md:758`). No Gitea instance or runner is configured for this repository; `docker` 29.10.1 is available on this machine.
- Board browser suite (#352): `Taskfile.yml:116-121` `ui:e2e` = `task build`, `npx playwright install chromium`, `npm run test:e2e`; `ui/playwright.config.ts` keeps trace and screenshot on failure in `ui/test-results/`; each test starts `bin/ateam serve` from `ui/e2e/fixtures.ts:16-26` with a scrubbed environment.
- Scanner: test files are found by name `.test|.spec` + JS/TS extensions; `testdata` is not exempt (`test-attribution/spec.md:89`), so a `.fixture` suffix keeps fixture tests out of ATeam's own `task test:spec`. `ateam state debt` skips `testdata` at any depth (`docs/adoption.md:30`); `go ./...` ignores it. TypeScript is resolved per test file (`internal/testspec/vitest.mjs:306-353`, #350); a missing one fails exit 2 naming the folder.
- Recipe (#353): `docs/adoption.md:76-126` gives the `verify` Taskfile (`npm run lint --if-present`, `check`, `test`, `build`, optional `test:e2e`, then `spec-check`, `test-spec`, `doctor --check`) and the copy-and-checksum mutation steps; its proof runs were throwaway projects (`openspec/changes/archive/2026-12-08-js-recipes-353/proposal.md`).
- Init: writes no Taskfile and, without `--force`, keeps existing instruction files; appends missing `.gitignore` lines (`internal/bootstrap/bootstrap.go:203-209`, `docs/adoption.md:86`).
- Issue text: "benchmark self-tests" — the suite was removed in #646 (`d60bdda`); nothing runs them.

## Goals / Non-Goals

**Goals:** committed fixtures that prove each claimed layout on Node 22 and 24; negative cases that show the checks fail; CI on both forges in which the board browser suite and the fixtures change `Required`; honest Gitea evidence; adopter docs with the support matrix.

**Non-goals:** pnpm/Yarn/Bun/Deno, Firefox/WebKit; scanner, `ateam init` or `ateam doctor` changes; new required check names or ruleset edits; a release version.

## Decisions

**F1. Fixture layouts.** (a) *Recommended:* `js-root` (plain JS package at the repository root, Vitest, `typescript` dev dependency for the scanner); `ts-workspace` (npm workspaces: `packages/core` uses the root-hoisted `typescript`, `packages/legacy` pins a different `typescript` major so npm installs it in the member); `sveltekit` nested one folder down (`app/`, repository root has no `package.json`; Vitest `svelte/server` render plus one Playwright journey against `vite preview`); `brownfield` (a JS project with its own `AGENTS.md`, `.gitignore`, scripts and lockfile). Each tree carries the #353 `Taskfile.yml` and a one-Requirement `openspec/specs/`. Together they cover all four D3 layouts outside `ui/`. Cost: four lockfiles (the SvelteKit one is the largest). (b) SvelteKit at root, no member-local `typescript`: fewer files; the nested and member-local rows stay proved only by ATeam's own `ui/` or not at all. *Adopter seam:* none; fixtures are ATeam's evidence.

**F2. Runner.** (a) *Recommended:* `scripts/adoption-check.sh [tree...]` behind `task adoption:check` (deps: `build`). Per tree: `mktemp -d`, copy, strip `.fixture`, `git init` with a fixed identity and no remote, then run under `env -i` with only `PATH` (with `bin/` first), `HOME=<tmp>`, `GIT_CONFIG_NOSYSTEM=1`, so no forge token or `GITEA_URL` reaches it. Steps: `npm ci`; `ateam init`; `task verify` (the tree's own). Then each negative case on a fresh copy of the tested file, expecting non-zero **and** its message: citation removed → `ateam test-spec` names the test; citation to a missing Requirement → names the heading; behaviour broken (#353 `cp` + SHA-256, restored and checksummed) → `npm test` (or `test:e2e` for the SvelteKit journey) names the test. Brownfield: SHA-256 of `AGENTS.md`, `package.json`, `package-lock.json` and its scripts before and after `ateam init` (no `--force`) must match. On failure it prints the step, keeps the temp tree and writes its path to `$ADOPTION_KEEP` for upload; on success it removes it. Cost: about 150 lines of bash. (b) A Go test: needs network and npm inside offline `task test:unit`. (c) A Node script: one more runtime in the harness path for no gain over bash. *Adopter seam:* none.

**F3. CI shape.** (a) *Recommended, identical on both forges:* `Verify` adds `npx playwright install --with-deps chromium` and `npm --prefix ui run test:e2e` after `task verify`, reusing its `bin/ateam` (about 2 minutes; stays under the pinned 15). A new job `adoption`, under the same draft guard and draft name (`Adoption`/`Adoption (draft, skipped)`), 25-minute timeout, installs Go, Task and Chromium, then runs `task adoption:check` with Node 22 and again after a second `setup-node` with Node 24. `required.needs: [verify, adoption]`. On failure both jobs upload `ui/test-results/` and the kept trees (`actions/upload-artifact`, pinned by SHA; the version Gitea accepts is checked in F4). Required context names are unchanged, so neither ruleset nor branch protection changes. Cost: one job, both workflows, the CI test's `ciJobNames`/`requiredNeeds`. (b) A Node matrix: parallel, but the job name needs `matrix.node`, not yet run on Gitea 28. (c) Everything in `Verify`: breaks the 15-minute pin. *Adopter seam:* none; adopters' CI is theirs.

**F4. Gitea evidence.** (a) *Recommended:* before review, push the implementation head to a throwaway local Gitea 28.x with `act_runner` (Docker, `ubuntu-24.04` label mapped to a Node-capable image), open a PR, and run `.gitea/workflows/ci.yml` as WIP (expect `(draft, skipped)` names) and ready (expect `Verify`, `Adoption`, `Required` pass). Record images, versions, run ids and outcomes in the PR and the docs matrix. If any step cannot complete (for example Chromium system libraries in the runner image), the matrix says "Gitea: unproved — <reason>" and an issue is opened in this milestone; a parity diff alone is never reported as a pass. Cost: about an hour of setup, nothing committed. (b) Parity only, labelled unproved: cheaper; the Gitea column carries no evidence.

**F5. Docs.** (a) *Recommended:* in `docs/adoption.md` § JavaScript, TypeScript and Svelte, a support matrix (layout × Node × forge, each cell naming its fixture and the run that proved it, or "unproved"), the fixture commands, troubleshooting (missing `typescript` message, Chromium's system libraries, Yarn PnP), and exclusions; `AGENTS.md` gains the `task adoption:check` line. (b) Leave the matrix to the PR body: adopters never see it.

## Risks / Trade-offs

- Lockfiles pin third-party versions; a future registry yank breaks `npm ci`. Mitigation: the failure names the tree; refresh is a normal PR.
- Gitea's `upload-artifact` support differs from GitHub's; F4 settles which pin works there, or records the gap.
- CI time rises by roughly 2 minutes in `Verify` and 8–12 in `Adoption` (parallel to `Verify`).

## Migration Plan

None for adopters. The ruleset keeps requiring `Required`, so open PRs pick up the new job at their next push.

## Open Questions

- **Owner ruling:** the issue's "benchmark self-tests pass" criterion has nothing to run since #646. Recommended: record it as not applicable in the PR and tick it with that note. Alternative: edit the issue to drop it.
- F1–F5 as above; approving accepts each recommendation.
