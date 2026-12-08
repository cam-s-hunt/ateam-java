# Tasks: remove-required-checks-alias-347

## 1. Approval

- [x] 1.1 Owner approved `proposal.md`, `design.md` and the spec delta at sha256:d19cb11d81ca (2026-12-08), recommended options.

## 2. Implementation

- [x] 2.1 D1 (`internal/review/policy.go:20-23,128-135,139-146`): drop `DeprecatedRequiredChecks`, the fold and `PolicyUsesDeprecatedKeys`; drop `encoding/json` if unused. Accept: `TestReviewerChecksAlias` (`policy_test.go:292-332`) renamed `TestReviewerChecksKey`, asserting `reviewer_checks` parses, and `required_checks` alone or beside `reviewer_checks` fails with `unknown or duplicate field "required_checks"`; `task mutate:check` `detection` with the field restored (done: a mutant restoring the field and its fold failed on `"required_checks":["test"],: err = <nil>`, after-run passed; a field-only mutant also failed, on `reviewer_checks must not be empty`).
- [x] 2.2 D1 doctor (`internal/bootstrap/review.go:147-159`, `cmd/ateam/main.go:774`): delete `CheckDeprecatedPolicyKeys` and its call; delete `TestCheckDeprecatedPolicyKeys` (`review_test.go:369-400`). Accept: `go test ./internal/bootstrap ./cmd/ateam`.
- [x] 2.3 D2 docs (`docs/model-review.md:44`): replace the alias sentence with the removal note. PR body carries the release-note line. Accept: the `git grep` in the proposal's Definition of Done.
- [x] 2.4 Spec delta (this change's `specs/harness/spec.md`: REMOVED *Reviewer checks policy key*, ADDED *Reviewer checks policy field*); `task spec:check`; the renamed test cites the new title (resolved from this change until archive). The main spec takes the delta in the archive commit (3.1).
- [x] 2.5 `task verify`, `ateam doctor --check`; `scripts/gate-files.sh <pr> <sha>` output quoted in the handoff. Done at b6aefe2: `task verify` exit 0; `ateam doctor --check` (branch build) exit 0, no violations (warnings: unranked local codex model, stale MCP processes and hook binary, shared forge token).

## 3. Close

- [x] 3.1 After the approving review record: archive this change in a document-only commit, hand off `holding`; on the coordinator's message merge `main`, ask for the owner's `gate-change-approved` at the live head, and arm auto-merge when told. Archived after the approving record (codex (gpt-6-astra, medium), APPROVE at 59b5a73), with `main` merged first on the coordinator's release.
