# Tasks: ts-resolution-350

## 1. Approval

- [x] 1.1 Owner approves the proposal: judged under hold-my-beer by codex (gpt-6-astra, medium) at sha256:c3569a8c3562, recommended options including (a) (PR #726 ruling comment 7524664777).

## 2. Implementation

- [x] 2.1 D3: replace `createRequire(<root>/ui/package.json)('typescript')` (premise `internal/testspec/vitest.mjs:13,125`) with a lookup of `<dir>/node_modules/typescript` from each test file's directory up to the root, loaded once per install; outside-root locations, `NODE_PATH` and global folders are never consulted; a symlinked `node_modules` inside the root is used as written. Accept: root-package, `ui/`-package, workspace-root and workspace-member trees scan with no `ui/` copy; a tree whose only `typescript` sits above the root exits 2; mutation widening the walk past the root gives `detection`.
- [x] 2.2 Missing TypeScript and Node: a file with no reachable `typescript` exits 2 naming its nearest `package.json` directory (`.` at the root) and `npm ci` there (premise `check.go:146-154`); no `node` on PATH exits 2 with "node is not on PATH". Accept: literal messages asserted; mutation naming the wrong directory gives `detection`.
- [x] 2.3 D4: add `mjs cjs mts cts` to the discovered extensions (premise `check.go:113`). Accept: an uncited `x.test.mts` and `x.spec.cjs` are reported; mutation dropping one gives `detection`.
- [x] 2.4 Wording: spec delta, `docs/test-attribution.md:18`, `docs/adoption.md:111`, `internal/bootstrap/templates.go:330`; generated-check decision recorded; `task verify` and `ateam doctor --check` green; evidence recorded here.
  Evidence (implementation commit): `TestTypeScriptResolution` (root package, `ui/` package, workspace with `typescript` at root and in member, sibling-member-only refusal, above-root refusal), `TestModuleTestExtensions`, `TestMissingNode`, `TestVitestIntegration` (exact missing-TypeScript message) pass; `ui/scripts/testspec.test.js` passes with `scanSource(file, source, ts)`. Mutations on `vitest.mjs` by `cp` + SHA-256 (restored hash `87d3dbea…ae797` matched): walk past the root → `detection` ("typescript only above the root": err nil); always naming `.` → `detection` ("sibling member only"); exit 1 for exit 3 → `detection`; the old `ui/` pin restored → `detection` (root package and both workspace rows fail). On `check.go` by `task mutate:check`: `mts` dropped → `detection` (TestModuleTestExtensions); `cmd.Err` node check removed → `detection` (TestMissingNode). Generated checks: not used. The lookup is a bounded walk with one stopping rule; examples place the install at the file's own package, an ancestor package, the root, a sibling (unreachable) and above the root, with tests one to three directories deep, which covers each side of the root boundary and the nearest-`package.json` naming. Not covered: Windows path separators (CI is macOS/Linux).

## 3. Close

- [x] 3.1 After the approving review record (review-pr-726, codex (gpt-6-astra, medium), APPROVE at 70c68da): apply the spec delta to `openspec/specs/test-attribution/spec.md`, archive this change in a document-only commit, and arm auto-merge when the coordinator says so.
