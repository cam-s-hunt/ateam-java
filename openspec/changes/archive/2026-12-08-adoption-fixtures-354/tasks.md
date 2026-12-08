# Tasks: adoption-fixtures-354

## 1. Approval

- [x] 1.1 Owner approved `proposal.md` and `design.md` at sha256:8977bc47b1b5 (2026-12-08), recommended options; the benchmark criterion is not applicable.

## 2. Fixtures and runner

- [x] 2.1 `testdata/adoption/{js-root,ts-workspace,sveltekit,brownfield}/` per F1, each with `package.json`, npm lockfile, `Taskfile.yml` (#353 recipe, premise `docs/adoption.md:90-103`), `openspec/specs/` and `.fixture`-suffixed tests (premise `test-attribution/spec.md:89`). Accept: `task test:spec` at the ATeam root is unchanged; `ateam state debt` count unchanged. Done: ts-workspace `legacy` pins typescript 4.9.5 (root 5.9.3); `task test:spec` and `task verify` green at 8d55e99.
- [x] 2.2 `scripts/adoption-check.sh` per F2 and `Taskfile.yml` `adoption:check` (gate file; premise `Taskfile.yml:116-121`). Accept: passes on Node 22 and 24 locally; each negative case fails with its expected message; brownfield checksums match; no file under `testdata/adoption/` changes (checksum before and after). Done: all four pass on Node 22.23.2 and 24.23.0 locally, 22.23.5 and 24.23.0 on Gitea; tree clean after the run (`git status --porcelain` empty).
- [x] 2.3 Mutation evidence for the runner (`cp` + SHA-256): disable one negative-case assertion in the script and break one fixture behaviour without its expectation; each reported `detection`/`survivor`/`invalid`/`inconclusive`, restored and checksummed. Done: no-op js-root mutant → script fails "npm test passed; it must fail" (`detection`); `.gitignore` added to the brownfield checksum list → "ateam init changed the project's own files" (`detection`); script restored at sha256 4327c7f1….

## 3. CI

- [x] 3.1 Both `ci.yml` per F3 (gate files; premise `.github/workflows/ci.yml:26-94`, `.gitea/workflows/ci.yml:26-100`); `internal/bootstrap/mergecheck_test.go:977,1289-1360` learn `adoption`. Accept: `TestCIWorkflowPinned` and its sensitivity cases pass, including one that drops `adoption` from `required.needs`. Done: both workflows; `requiredNeeds`/`ciJobNames` learn `adoption`, three new sensitivity cases; dropping `adoption` from `requiredNeeds` or `ciJobNames` fails them (`detection` ×2, cp + SHA-256).
- [x] 3.2 GitHub run at the head: `Verify`, `Adoption` and `Required` pass; a pushed-then-reverted broken board journey fails `Verify` with its trace uploaded (run ids recorded). Done: run 48148460676 at 401e8f6 green (Verify 3m29s, Adoption 2m55s); run 48149226222 at bd7a8aa (Reload state handler made a no-op) failed Verify on that journey with `playwright-board` uploaded (`detection`), reverted in e1cdd33.
- [x] 3.3 Gitea run per F4, or the unproved record and its issue. Done: local Gitea 28.4.0 + act_runner v0.6.1: WIP run skipped under `(draft, skipped)` names; `Adoption` passed; board journeys passed; `Required` fails at main too (#735); Go tests fail on that runner at main too (#736).

## 4. Docs

- [x] 4.1 `docs/adoption.md` support matrix, commands, troubleshooting, exclusions per F5; `AGENTS.md` command line. Accept: `ateam doctor --check` green; matrix cells match the runs in 3.2 and 3.3. Done: matrix, local commands, troubleshooting, Not claimed.

## 5. Review round 1

- [x] 5.1 R1 (review record 7529877739 at 76950d1): brownfield lacked a `Taskfile.yml` and spec, and `run_brownfield` (premise `scripts/adoption-check.sh:191-211`) ran no `task verify`, citation faults or behaviour fault. Done: brownfield `Taskfile.yml` (lint, test, `spec-check`, `test-spec --base main`; no `doctor --check` before the instruction merge, asserted instead), `openspec/specs/greeting/`, a cited `greet-name` test; the run checksums `Taskfile.yml` too, then runs verify, both citation faults (`--base main`), a behaviour fault and the new-uncited case. Passes on Node 22.23.2 and 24.23.0; dropping `--base main` from its verify fails it on the old uncited test, and a no-op behaviour fault fails the run (`detection` ×2, cp + SHA-256).

## 6. Close

- [x] 6.1 PR records Node, npm, Chromium, Gitea and runner versions, run ids, the benchmark criterion as not applicable, and remaining limits; `task verify` green. Done: PR #734 description; `task verify` green locally at 8d55e99 and in CI.
- [x] 6.2 After the approving review record, archive this change in a document-only commit and hand off `holding`; gate-file approval asked last at the live head. Archived after the approving record (codex (gpt-6-astra, medium), APPROVE at a6462f1).
