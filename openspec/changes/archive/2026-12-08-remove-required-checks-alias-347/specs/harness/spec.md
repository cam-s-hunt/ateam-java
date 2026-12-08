## ADDED Requirements

### Requirement: Reviewer checks policy field

`.agents/review-policy.json` SHALL name the checks a reviewer must run and pass at the current head under `reviewer_checks`. The pre-v0.5.0 name `required_checks` SHALL be rejected as an unknown field. `reviewer_checks` is unrelated to `ATEAM_REQUIRED_CHECKS`, which names the forge status contexts the merge gate requires.

#### Scenario: Reviewer checks are enforced

- **WHEN** a policy with models sets `reviewer_checks: ["task verify"]`
- **THEN** `ParsePolicy` returns `ReviewerChecks` `["task verify"]`, and a review record lacking reviewer-sourced passing evidence for `task verify` at the current head is rejected with `reviewer check "task verify" lacks reviewer-executed passing evidence at current head`

#### Scenario: The removed name is rejected

- **WHEN** a policy sets `required_checks`, alone or beside `reviewer_checks`
- **THEN** `ParsePolicy` fails with `unknown or duplicate field "required_checks"`

## REMOVED Requirements

### Requirement: Reviewer checks policy key
**Reason**: Owner ruling on #336 (2026-11-09) accepted `required_checks` as an alias through v0.4.x only; #347 removes it in v0.5.0, together with the doctor warning.
**Migration**: Rename `required_checks` to `reviewer_checks` in `.agents/review-policy.json`; *Reviewer checks policy field* replaces this Requirement.
