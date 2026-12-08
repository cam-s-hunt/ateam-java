# Design: gitea-required-needs-735

Drafted by claude (opus, medium) as the developer run, using the design skill; the owner rules.

## Context

- `.github/workflows/ci.yml:79-94` and `.gitea/workflows/ci.yml:81-96`: `required` needs `[verify]` and its one step reads `RESULTS: ${{ join(needs.*.result, ' ') }}`, fails when `RESULTS` is empty (`no needed jobs reported`), and fails on any word other than `success`.
- #735 (issue body): on Gitea 28.4.0 + act_runner v0.6.1 that expression evaluates empty while `${{ needs.verify.result }}` evaluates `success`; it reproduces at `main` 0b51c66. GitHub evaluates it (every `main` run).
- `internal/bootstrap/mergecheck_test.go:921`: `requiredNeeds = []string{"verify"}`; `:1448-1462` `requiredResultSets` (all success, one job failure/cancelled/skipped, and `nil` = no results); `:1466-1467` `joinNeedsResults` and `oneNeedResult`, both evaluated by `evalNeedsExpression`; `:1528-1541` sets `readsAll` only on `join(needs.*.result)` and reports "does not take its results from needs.*.result" otherwise; `:1089` sensitivity case "step reads verify alone" asserts that a `needs.verify.result` read is a violation.
- `internal/bootstrap/gatefiles_test.go:281-347` `TestGiteaWorkflowsTwinGitHub`: the Gitea `ci.yml` must equal the GitHub one with the two swaps at `:292-296` (the `edited` type and one comment block), then pass `ciWorkflowViolations`.
- `openspec/specs/harness/spec.md:704` (Scenario *Complete workflow and merge-check contract*) names `reading join(needs.*.result, ' ')`; `:757` requires `Required` to fail on any needed result other than `success`; `:758` covers the Gitea twin.
- `git log -S'join(needs.*.result'`: introduced in e37563b (#57), carried to Gitea in 196465d (#156). No adopter template generates `ci.yml` (`grep -rn 'needs\.\*'` finds only the two workflows, the test and the spec).
- PR #734 (#354, ahead of this in the milestone order) adds an `adoption` job to `required.needs` and to `requiredNeeds`; whichever merges second reads both jobs.

## Goals / Non-Goals

- **Goal:** `Required` passes on Gitea 28.4 when every needed job succeeded and still fails closed on any other result, an empty one included, and when a needed job is not read.
- **Non-goals:** #736; Gitea/act_runner versions other than 28.4.0/v0.6.1; required check names; `merge-check.yml`.

## Decisions

### D1. How `Required` reads its needed jobs

- **(a) Recommended: one labelled read per needed job, both forges.** `RESULTS: verify=${{ needs.verify.result }}` (space-separated `job=result` pairs, one per entry in `needs:`); the step fails on any pair whose value is not `success`, so an empty evaluation prints `verify=` and fails. The test requires each `needs` entry read exactly once as `<job>=${{ needs.<job>.result }}`, rejects `needs.*`, and adds an "evaluates empty" result set. Cost: ~10 lines of workflow, ~30 of test. Blast radius: both `ci.yml` (gate files) and one test file. Forecloses: run-time detection of an unread job; that moves to `TestCIWorkflowPinned`, which `Verify` runs through `task verify`, so a pull request adding a need without its read fails `Verify` and therefore `Required`.
- **(b) Gitea only.** Keep `join` on GitHub, add a third swap to `TestGiteaWorkflowsTwinGitHub`, and teach the test both forms. Cost: similar test work, more surface (two accepted forms). Forecloses nothing on GitHub but leaves the files diverging in their one safety-critical step.
- **(c) `toJSON(needs)` parsed in the step.** Catches an unread job at run time. Cost: a JSON parser (`jq` or shell) in the gate step, and the test must evaluate `toJSON`. Unproved on Gitea: #735 showed only `needs.<job>.result` evaluates; whether `toJSON(needs)` does is unknown.

**Adopter seam:** repositories that copied ateam's `ci.yml` keep working on GitHub; on Gitea 28.4 their `Required` stays red until they copy the new step. A developer adding a CI job to `required.needs` must also add its `job=${{ needs.job.result }}` pair; if they do not, `TestCIWorkflowPinned` names the missing read.

### D2. Gitea evidence

- **(a) Recommended: a real run on a throwaway Gitea.** `gitea/gitea:28.4.0` and `gitea/act_runner:0.6.1` in Docker (the setup #734 used), a scratch repository holding the new `.gitea/workflows/ci.yml` with `verify`'s steps replaced by one `run: true` step (then `run: false`), since `Verify` itself fails there until #736. Record both `Required` results, the printed `needed job results:` lines and versions in the PR. Cost: ~30 minutes. Forecloses nothing; containers removed afterwards.
- **(b) The issue's diagnostic only.** `needs.verify.result` already evaluated `success` there. Cheaper; the new step itself is unproved on Gitea.

## Risks / Trade-offs

- An unread needed job is caught by the unit test, not by the workflow at run time (D1a). The test runs in `Verify` on every non-draft revision, and the workflow is a gate file, so a weakened test also needs the owner's approval.
- A merge conflict with #734 in the same two lines and `requiredNeeds`; resolved by reading both jobs.

## Migration Plan

Merge after #734 (milestone order). No ruleset, branch protection or check-name change. Adopters with a copied `ci.yml` copy the step; `docs/adoption.md` needs no change (it does not quote the step).

## Open Questions

None beyond D1 and D2, which the owner rules by approving.
