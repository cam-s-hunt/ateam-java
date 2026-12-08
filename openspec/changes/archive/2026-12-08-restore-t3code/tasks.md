# Tasks: restore-t3code

## 1. Approval

- [x] 1.1 Owner approved `proposal.md`, `design.md` and the spec deltas at sha256:e07aa4e673d1 (2026-12-08), recommended options: "approve restore-t3code at sha256:e07aa4e673d1".

## 2. Implementation

- [x] 2.1 D1: `git revert --no-commit 602595a`, keeping `openspec/changes/archive/2026-12-08-remove-t3code-575/` and leaving `openspec/specs/` to the archive step. Accept: `go test ./cmd/ateam ./internal/bootstrap ./internal/state`.
- [x] 2.2 `docs/hosts.md`: keep upstream's support table and the Enjoy agy note, restore the T3 mentions, and add a T3 Code row. Accept: no conflict markers; the Definition of Done diff check.
- [x] 2.3 Detection mutation (`cmd/ateam/reviewlaunch.go:66`): `task mutate:check` with the `T3CODE_THREAD_ID` case removed. Accept: `detection`. Done: `TestDetectHost/t3code` and `t3code-over-herdr-cli` failed on the mutant, after-run passed.
- [x] 2.4 Spec deltas (`specs/harness/spec.md`, `specs/model-review/spec.md`) taken from the reverted main specs; the T3 card tests cite `harness / T3 Code in-thread confidence card`, which resolves in this change now and in the main spec after archive. Accept: `task spec:check`, `task test:spec`.
- [x] 2.5 `task verify` and `ateam doctor --check`. Done at 72ee7db: `task verify` exit 0; doctor 0 violations (warnings: stale local binary and MCP process, shared forge token). Definition of Done diff vs `602595a^`: only README/adoption lines from upstream #719/#720 and #4, the #4 Tool Search lines in `internal/bootstrap/templates.go`, the support table plus T3 row, and the 2.4 citation change.
- [x] 2.6 Review round 1 (REQUEST CHANGES at dd817d8): `.agents/hosts/t3code.toml:19` describes `modelSelection.options` as an object (`{effort: <e>}` for claude, `{reasoningEffort: <e>}` for codex), matching the current `t3_thread_launch` input schema, and `docs/hosts.md:81` says the same. Accept: `TestLoadHostManifest/shipped-t3code-options-object`; mutation via `cp` + SHA-256 with the array form restored: `detection` (both object assertions failed, file restored and hash verified, after-run passed).

## 3. Close

- [x] 3.1 After the approving review record: archive this change in a document-only commit, ask for the owner's `gate-change-approved` at the live head, and arm auto-merge. Archived after the approving record (codex (gpt-6-astra, high), APPROVE at e769978, round 3 after the main merge; round 1 REQUEST CHANGES at dd817d8 fixed in eb7e7c4, round 2 APPROVE).
