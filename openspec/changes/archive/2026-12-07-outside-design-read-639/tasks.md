# Tasks: outside-design-read-639

## 1. Approval

- [x] 1.1 Owner approves the proposal. Approved under hold-my-beer by judge codex (gpt-6-astra, medium), PR #716 comment 7504764737, committed in 2d45cc3.

## 2. Implementation

- [x] 2.1 D1: `roundsStop` adds one stderr line offering an outside design read by an architect run (premise: `cmd/ateam/reviewlaunch.go:406`, which offers only the continue line at `:412`). Accept: the third-rejection test at `cmd/ateam/reviewlaunch_test.go:933` asserts the line; a mutant dropping it gives `detection` under `task mutate:check`.
- [x] 2.2 D1, D4: coordinator contract and skill list the outside read as the first of three options in the owner message at the third rejection; on the owner's or judge's pick the coordinator starts an architect run (premises: `.agents/contracts/coordinator.md:7`, `:9`; `.agents/skills/coordinate/SKILL.md:22`, `:34`). Accept: `internal/bootstrap/coordinator_test.go:155-158` pins updated and passing.
- [x] 2.3 D1: judge contract may rule "outside design read" instead of a continue line (premise: `.agents/contracts/judge.md:13`). Accept: `coordinator_test.go:156` pin passes.
- [x] 2.4 D2, D3: architect contract gains the round-limit read: inputs (review records, design, base), the three questions answered in `design.md`, model choice (premise: `.agents/contracts/architect.md:3`, which works only on a change Clarify put on `design`). Accept: `ateam doctor --check` green.
- [x] 2.5 Docs: `docs/daily-use.md:85`, `docs/model-review.md:160-167`, `docs/adr/0003-roles-and-routes.md:31` one clause each. Accept: `task verify`.
- [x] 2.6 Spec delta applied; `task verify` and `ateam doctor --check` green; evidence recorded here. Generated checks: not needed (one fixed line of text, no input grammar).
  Evidence at dc47049: `task verify` exit 0 on a clean tree (after `npm ci` in `ui/`); `go run ./cmd/ateam doctor --check` exit 0 (the installed v0.4.17 binary reports drift against its own older embedded contracts). Mutation (drop the outside-read line from `roundsStop`): `task mutate:check -- -pkg ./cmd/ateam -test TestReviewRequestRoundsStop -file cmd/ateam/reviewlaunch.go -mutant <m> -expect-text 'want an outside design read'` gave `detection` (reviewlaunch_test.go:994). Shipped-text pins added in `TestInitShipsRoundsContinueRule`; `TestInitShipsHostCapacityCheck` pins updated for the `arch-` session name. Beyond the premises: the coordinate skill's Host Capacity steps now count and close architect sessions (`arch-`), since #656 added capacity counting by name after this design was drafted; the ADR 0003 edit went to the catalog row (`:25`) and status line, not `:31`.

## 3. Close

- [x] 3.1 After the approving review record: apply the spec delta to `openspec/specs/model-review/spec.md`, archive this change in a document-only commit, and arm auto-merge when the coordinator says so.
