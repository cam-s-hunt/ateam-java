# Proposal: gitea-required-needs-735
Approved-by: cglusky (2026-12-08) sha256:9e877f21fa1a

## Track

`design`: the change edits both forges' `ci.yml`, which are gate files, and modifies the `harness` Requirement *Merge gate and CI workflow enforcement* (protocol § 2 step 1).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **The required check names each job it waits on, on both forges** (recommended (a)). Today it collects every waited-on job's result in one expression that Gitea 28.4 leaves empty, so a Gitea repository protected on it can never merge. With (a) the check reads each job's result by name, labelled with the job, and fails when any label has no result; a unit test, which CI's own check job runs, fails when a job is added to the wait list and not read. (b) Change only the Gitea file: GitHub keeps today's form, the two files differ in one more place, and the test learns two forms. (c) Read the whole results object as JSON and parse it in the shell: it would catch an unread job at run time, but no Gitea run has shown that form works, and it adds a parser to the check.
- **Gitea is proved by a real run before review** (recommended (a)). A throwaway local Gitea 28.4 with its runner in Docker runs the new check twice, once with the waited-on job passing and once failing, and the pull request records both results and versions. The check job itself stays red there until #736 is fixed, so the run uses a copy of the workflow whose check job is a stub. (b) Rely on the diagnostic already in #735, which showed the single-job form evaluates on Gitea 28.4: cheaper, but the new step itself never ran there.

## Why

#735: on Gitea 28.4.0 with act_runner v0.6.1, `Required` prints `no needed jobs reported` and fails even when `Verify` succeeded, because `join(needs.*.result, ' ')` evaluates empty. Every Gitea repository protected on `CI / Required (pull_request)` is unmergeable. The spec and `TestCIWorkflowPinnedSensitivity` currently require that form.

## What Changes

1. `.github/workflows/ci.yml` and `.gitea/workflows/ci.yml`: the `Required` step reads `<job>=${{ needs.<job>.result }}` for each needed job and fails on any value other than `success`, empty included.
2. `internal/bootstrap/mergecheck_test.go`: the CI workflow test requires every needed job read by name exactly once, rejects `needs.*`, and runs the step with an empty result for one job as Gitea produces.
3. `openspec/specs/harness/spec.md`: the Requirement's `join(needs.*.result, ' ')` wording becomes the per-job read.

## Scope & Non-Goals

- **In-bounds:** the files above and this change.
- **Non-goals:** #736 (Go tests failing on the Gitea runner); other Gitea or act_runner versions; any change to required check names, branch protection or `merge-check.yml`.

## Definition of Done

- `TestCIWorkflowPinned`, its sensitivity cases and the Gitea twin test pass; a mutant that drops one job's read, or restores `join(needs.*.result)`, is detected.
- Gitea run recorded per the second decision; GitHub `Required` green at the head.
- `task verify` and `ateam doctor --check` green; review and the owner's gate-file approval at the live head recorded.
