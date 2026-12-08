# Proposal: remove-required-checks-alias-347
Approved-by: cglusky (2026-12-08) sha256:d19cb11d81ca

## Track

`design`: it changes the gate directory `internal/review/` and a `harness` Requirement. See `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **The old name for the reviewer's own checks stops working** (D1). A review policy that still uses the old name is refused with the ordinary "unknown field" error, which names the key; nothing translates it any more. Every command that reads the policy, the merge check included, fails closed for that repository until the key is renamed. The doctor warning about the old name goes away with it.
- **Adopters learn of it from the release notes, not from a new message** (D2). The release that ships this lists the break under "Behaviour changes to check before upgrading" with the one-word rename; no special error text is kept for the old name.

## Why

Owner ruling on #336 (2026-11-09): accept `required_checks` through v0.4.x and remove it in v0.5.0. #347 is that removal; `internal/review/policy.go:20-23` carries the `// shortcut:` that names it. `ateam doctor` has warned on the old key since #346.

## What Changes

1. `internal/review/policy.go`: drop `DeprecatedRequiredChecks`, the fold in `ParsePolicy` and `PolicyUsesDeprecatedKeys`.
2. `internal/bootstrap/review.go`: drop `CheckDeprecatedPolicyKeys`; `cmd/ateam/main.go` drops its call.
3. Tests: `TestReviewerChecksAlias` flips to assert `required_checks` is rejected as an unknown field; `TestCheckDeprecatedPolicyKeys` is deleted.
4. Spec delta: *Reviewer checks policy key* is replaced by *Reviewer checks policy field*, which drops the alias, both-keys and doctor scenarios and adds a rejection scenario (OpenSpec refuses a MODIFIED block that drops scenarios).
5. `docs/model-review.md:44`: the alias sentence becomes "the old name `required_checks` was removed in v0.5.0; rename it".
6. The PR body carries a release-note line for the v0.5.0 notes.

## Scope & Non-Goals

- **In-bounds:** the files above.
- **Non-goals:** `ATEAM_REQUIRED_CHECKS` (forge status contexts, unrelated); ADR 0002's historical mention; archived OpenSpec changes; a migration command or auto-rename.

## Definition of Done

- `git grep -n -e required_checks -e DeprecatedRequiredChecks -e PolicyUsesDeprecatedKeys -e CheckDeprecatedPolicyKeys` outside `openspec/changes/` and `docs/adr/` matches only the removal note in `docs/model-review.md` and the test asserting rejection (plus `internal/state/settings_test.go:68`, an unrelated settings-file test).
- `TestReviewerChecksAlias` (renamed `TestReviewerChecksKey`, citing the new Requirement): `required_checks` alone, and with `reviewer_checks`, fails with `unknown or duplicate field "required_checks"`; `task mutate:check` `detection` with the field restored.
- `task verify`, `ateam doctor --check` green; the owner's `gate-change-approved` at the final head; change archived per the Close rule.
