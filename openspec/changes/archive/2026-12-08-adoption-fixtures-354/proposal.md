# Proposal: adoption-fixtures-354
Approved-by: cglusky (2026-12-08) sha256:8977bc47b1b5

## Track

`design`: the change adds a `harness` Requirement and edits both forges' CI workflows and `Taskfile.yml`, which are gate files (protocol § 2 step 1). The support contract was ruled in #349 (`openspec/changes/archive/2026-12-08-svelte-js-ts-contract-349/design.md`, approved at sha256:ec5060074125); this change implements its D1, D2 and D9, and `design.md` settles what they left open.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Four small example projects prove each claimed setup** (recommended (a)). A plain JavaScript project at the top of its repository, a TypeScript workspace in which one package uses the shared TypeScript and another installs its own, a SvelteKit app one folder down with a unit test and a browser test, and an existing project whose own instructions, scripts and lockfile must come through setup byte for byte. (b) Put the SvelteKit app at the top and skip the package with its own TypeScript: fewer files, but two layouts the support contract claims stay unproved.
- **One script runs every example and also checks it fails when it should** (recommended (a)). It copies each example to a temporary repository with no remote and no forge tokens, installs with the lockfile, runs setup and the example's own check task, then removes a test's spec citation, points a citation at a missing requirement and breaks the behaviour a test covers, and expects each to fail with its own message. (b) A Go test that does the same: it would need the network inside the offline unit tests.
- **CI runs the board's browser tests and the examples, and both count toward the required result** (recommended (a)). The existing check job also installs Chromium and runs the board's browser tests; a new job runs the examples on Node 22, then Node 24. Drafts still skip both, the required check names do not change, and a failure keeps its traces and logs for download. (b) Run the two Node versions as parallel jobs: faster, but relies on a job-naming feature not yet checked on Gitea.
- **Gitea gets a real run, or the docs say it was not proved** (recommended (a)). Before review, the Gitea workflow runs on a throwaway local Gitea with its runner in Docker, and the result, versions included, is written down; if it cannot complete, the docs and the pull request say Gitea is unproved and an issue is opened. (b) Only check that the two workflow files match, and say so: cheaper, and the Gitea column stays unproved.

- **The adoption guide shows what was proved and how** (recommended (a)). A table of each setup, Node version and forge names the example and the run that proved it, or says "unproved"; troubleshooting and exclusions follow. (b) Keep that table in the pull request only.
- **The issue's benchmark criterion is recorded as not applicable** (recommended (a)). The benchmark suite was removed in an earlier change, so nothing runs; the pull request says so. (b) Edit the issue to drop the line.

## Why

#354: the JavaScript support contract (#349) promised example projects that prove each claimed setup, and CI that runs them and the board's browser tests on both forges. Today the recipe runs were one-off (#353) and the board's browser tests (#352) run only by hand.

## What Changes

1. `testdata/adoption/{js-root,ts-workspace,sveltekit,brownfield}/`; `scripts/adoption-check.sh`; `Taskfile.yml` `adoption:check`.
2. `.github/workflows/ci.yml` and `.gitea/workflows/ci.yml`: browser steps in `Verify`, a new `Adoption` job, `Required` needs both; the CI workflow test learns the new job.
3. `docs/adoption.md`: support matrix with its evidence, troubleshooting, limits; `AGENTS.md` command line; the `harness` spec delta.

## Scope & Non-Goals

- **In-bounds:** the files above and this change.
- **Non-goals:** pnpm, Yarn, Bun, Deno, Firefox, WebKit; any scanner or `ateam init` change; new required check names or ruleset changes; a release version.

## Definition of Done

- `task adoption:check` passes on Node 22 and 24 locally and in GitHub CI; each negative case fails with its expected message; brownfield checksums match.
- A broken board journey fails `Verify` in CI with the trace kept; Gitea run recorded or marked unproved.
- `task verify` and `ateam doctor --check` green; review and the owner's gate-file approval at the live head recorded.
