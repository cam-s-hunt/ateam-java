# Design: remove-required-checks-alias-347

## Context

Opened in this run at `2b0c000`; `git log -S DeprecatedRequiredChecks` shows only `cf49651` (#346), which added the alias.

- `internal/review/policy.go:20-23` `DeprecatedRequiredChecks` (tag `required_checks`) with the `// shortcut:` naming v0.5.0; `:128-135` the fold in `ParsePolicy` and the both-keys error; `:139-146` `PolicyUsesDeprecatedKeys`.
- `internal/review/json.go:84-86`: the strict decoder rejects a key with no struct field as `unknown or duplicate field %q`, so deleting the field is the whole rejection.
- `internal/bootstrap/review.go:147-159` `CheckDeprecatedPolicyKeys`, the only caller of `PolicyUsesDeprecatedKeys`; called once at `cmd/ateam/main.go:774` (doctor warnings).
- Tests: `internal/review/policy_test.go:292-332` `TestReviewerChecksAlias`; `internal/bootstrap/review_test.go:369-400` `TestCheckDeprecatedPolicyKeys`. `internal/state/settings_test.go:68` uses `required_checks` as an unknown key of `.agents/ateam.json`, unrelated.
- `ParsePolicy` callers (`git grep 'ParsePolicy('`): `internal/review/gate.go:722` (merge check: a parse error exits 2, undecided), `cmd/ateam/review.go:135,243,311`, `cmd/ateam/reviewlaunch.go:192`, `internal/bootstrap/{modeltiers.go:44,review.go:37,review.go:172,reviewrecord.go:115}`, `internal/state/{approval.go:177,designpaths.go:36,forge.go:156}`, `internal/web/routing.go:51`. None reads `DeprecatedRequiredChecks`.
- `ValidatePolicy` rejects `reviewer_checks` without `models` (`policy_test.go:328-331`), so only a policy on the dormant route path could ever carry the old key. This repository's `.agents/review-policy.json` sets neither key.
- Spec: `openspec/specs/harness/spec.md:1472-1490` *Reviewer checks policy key*. Docs: `docs/model-review.md:44`; `docs/adr/0002-model-tiers-and-effort-bands.md:13,71` (historical, unchanged).

## Goals / Non-Goals

**Goals:** the alias, its fold, its doctor warning and their tests are gone; `required_checks` is rejected like any unknown key.

**Non-goals:** `ATEAM_REQUIRED_CHECKS`; ADR text; a migration tool.

## Decisions

**D1. How the old key fails.** (a) *Recommended:* delete the field; the strict decoder rejects it as `unknown or duplicate field "required_checks"` (`json.go:86`). Cost: about 50 deleted lines, no new code. Forecloses nothing. (b) Keep a dedicated check that fails with "`required_checks` was renamed to `reviewer_checks` in v0.5.0". Cost: a field or raw-key probe kept forever in a gate directory, for a key only dormant-path policies could carry. (c) Keep the alias another release: contradicts the #336 ruling. *Adopter seam:* a repository whose policy still sets `required_checks` gets every policy-reading command failing, and its `Merge check` exits 2 (undecided) until the key is renamed. It has had a doctor warning since #346.

**D2. How adopters hear of it.** (a) *Recommended:* the v0.5.0 release notes list it under "Behaviour changes to check before upgrading", and `docs/model-review.md:44` says the old name was removed. Cost: two lines. (b) Also keep the doctor warning one more release, reworded as an error: duplicates what the parse failure already reports. *Adopter seam:* doing nothing still yields a clear unknown-field error naming the key.

## Risks / Trade-offs

- An adopter on the dormant route path who ignored the doctor warning loses merges until they rename one key. Narrow: only policies with `models` could set it.

## Migration Plan

Single PR. Adopters rename `required_checks` to `reviewer_checks` in `.agents/review-policy.json` before or on upgrading.

## Open Questions

None beyond D1–D2; each is answered by its recommended option unless the owner names another.
