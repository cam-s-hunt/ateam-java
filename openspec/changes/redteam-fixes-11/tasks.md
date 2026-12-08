# Tasks: redteam-fixes-11

## 1. Approval

- [x] 1.1 Owner approved `proposal.md`, `design.md` and the spec deltas at sha256:1b0b5a422fab (2026-12-08), recommended options: "approve redteam-fixes-11 at sha256:1b0b5a422fab".

## 2. Implementation

- [x] 2.1 D1 (`internal/testspec/check.go:80`, `internal/state/shortcut.go:77`) `Submodules` keeps only in-root paths holding `.git`. Accept: test-attribution scenarios *Listed folder that is not a checkout*, *Checked-out submodule*, *Listed path outside the repository*; the existing submodule scenario and debt-scan test still pass with a `.git` file added to their fixture; `ateam mutate` dropping the `.git` check: `detection`. Done: `TestSubmoduleExclusionNeedsCheckout` (listed folder, root `.`, `../other`, `/tmp`, `dep/../lib2`); fixtures gained `.git` entries; mutants dropping the `.git` check and the root/escape guard: `detection` (the guard survived until the fixture gave the root a `.git`).
- [x] 2.2 D2 Java lexer (`internal/testspec/java.go:304,316,351`): CR ends a line comment and counts a line; ignorable runes dropped from identifiers. Accept: the two new scenarios; mutation of each rule: `detection`. Done: `TestJavaLineTerminatorsAndIgnorables`, plus a lone CR inside a string fails closed; mutants on comment end, ignorables, line count and quoted CR: `detection`.
- [x] 2.3 Finding 4 (`internal/testspec/java.go:116`): comment attachment is linear. Accept: existing Java attachment tests pass; a 16,000-comment fixture scans without the quadratic copy. Done: append then `slices.Reverse`; `TestJavaLongCommentRunKeepsOrder` (16,000 comments, order checked); mutant without the reverse: `detection`.
- [x] 2.4 Finding 6 (`internal/testspec/java_test.go:120,146`): `FuzzJavaLexer`/`TestJavaFailsClosed` gain an independent oracle and count assertions. Accept: the adversarial review's surviving mutant (newline accepted inside a quoted literal) now gives `detection`. Done: cases that close on the next line, and a fuzz property that an appended test method is found or the scan fails closed (16.6M execs, no failure); the surviving mutant now gives `detection`.
- [x] 2.5 D3 (`cmd/ateam/reviewlaunch.go:250,260,562`) `return_to` checked on every request; `sessionID` rejects a leading `-`. Accept: model-review scenarios; `TestReviewRequest*` rows for env and flag sources; mutation removing the check: `detection`. Done: `TestReviewRequestChecksReturnTarget` (flag and T3 env, space and leading `-`, valid ids); notify row `return-to-option-like`; `TestReviewRequest` now uses `conv-9`; mutants removing the check and restoring the old grammar: `detection`.
- [x] 2.6 D4 (`internal/bootstrap/profiles.go:62,132`) doctor reports leftover profile skills. Accept: harness scenario *Profile dropped, skills left*; mutation: `detection`. Done: `checkProfileSkills` in `CheckParity`; subtest *doctor reports skills left after the profile is dropped* (9 violations, files unchanged); mutants: `detection`.
- [x] 2.7 D5 (`internal/hook/hook.go:318,463`) Claude pre-compact prints the empty output. Accept: harness scenario *Claude pre-compact*; the existing test that expected `hookSpecificOutput` is updated; mutation: `detection`. Done: `TestClaudePreCompactSavesAndPrintsNothing`; two upstream tests that asserted the old Claude output now check state and Gemini; mutant: `detection`; the built binary prints 0 bytes for Claude and saves `.ateam/state.json`. `docs/hook-flow.md` updated.
- [x] 2.8 Finding 7 (`internal/bootstrap/templates.go:180,290,335`, `docs/adoption.md`): the generated Java link is a full URL to this fork's adoption guide, and the supported-language summary names Java. Accept: init output contains no bare `#java-repositories`; `ateam doctor --check` parity. Done: `TestGeneratedJavaGuidance`; mutant restoring the old template: `detection`.
- [x] 2.9 `task verify`, `ateam doctor --check`. Done at f507c1e: `task verify` exit 0 on a clean tree; doctor 0 violations.

## 3. Close

- [ ] 3.1 After the approving review record: archive this change in a document-only commit, ask for the owner's `gate-change-approved` at the live head if a gate file is touched, and arm auto-merge.
