# Proposal: ts-resolution-350
Approved-by:
Judged-by: codex (gpt-6-astra, medium) sha256:c3569a8c3562

## Track

`quick`: no design trigger applies. The design was ruled in #349 (`openspec/changes/archive/2026-12-08-svelte-js-ts-contract-349/design.md`, D3 and D4, approved at sha256:ec5060074125). This change modifies two existing `test-attribution` Requirements, touches one capability and no gate file, adds no exported surface, and is off every boot and durability path.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **The test checker finds TypeScript wherever the project installed it** (D3, already approved in #349). For each JS/TS test file it looks for `node_modules/typescript` in the file's folder, then each parent folder, stopping at the repository root. A project at the top level, ATeam's `ui/`, or an npm workspace with `typescript` at the root or in the member scans with no copy under `ui/`. When a file has none in reach, `ateam test-spec` exits 2 naming the folder of that file's nearest `package.json` and telling the user to run `npm ci` there. Node's other lookup places (`NODE_PATH`, `~/.node_modules`, folders above the repository) are never used, so a stray install outside the project cannot run.
- **A `node_modules` that is a symlink inside the repository still counts** (new, recommended (a)). The root boundary is checked on the path as written, so a worktree whose `ui/node_modules` links to another checkout's keeps working, as ATeam's own tests already do. Option (b): resolve symlinks and refuse anything whose real location is outside the root; safer against a deliberately planted link, but it breaks that existing worktree pattern and ATeam's own Vitest tests, which then need a 20 MB copy of TypeScript per run.
- **Every test file name the runners accept is checked** (D4, already approved in #349). `.mjs`, `.cjs`, `.mts` and `.cts` test files start needing a spec citation; `ateam test-spec --base <ref>` limits that to changed tests.
- **Missing Node is named plainly**. A repository with JS/TS tests and no `node` on the PATH exits 2 with "node is not on PATH", not a bare exec error. Go-only and Rust repositories still need no Node.

## Why

#350: `internal/testspec/vitest.mjs:13,125` load `typescript` only from `<root>/ui/`, so a root-package or workspace adopter cannot scan without a `ui/` copy; `check.go:113` skips the `.mjs .cjs .mts .cts` tests Vitest and Playwright run.

## What Changes

1. `internal/testspec/vitest.mjs`: per-file, root-bounded `typescript` lookup; one load per distinct install; a file with none reachable becomes a scan-infrastructure failure naming its nearest `package.json` folder.
2. `internal/testspec/check.go`: the four added extensions; diagnostics for missing Node and missing TypeScript that no longer name `ui/`.
3. Tests in `internal/testspec/` for each layout and refusal; mutation evidence.
4. Wording: the spec delta, `docs/test-attribution.md`, `docs/adoption.md`, the init template `internal/bootstrap/templates.go`.

## Scope & Non-Goals

- **In-bounds:** the files above and this change.
- **Non-goals:** Playwright attribution (#351), pnpm/Yarn/Bun/Deno claims (D1: documented as not claimed, here only by naming npm), adoption fixture trees and CI (#354), installing packages or running package scripts during attribution.

## Definition of Done

- Tests with literal expected values for root package, `ui/` package, workspace (root and member `typescript`), missing TypeScript, outside-root refusal, missing Node and the new extensions; each new branch shown able to fail by mutation (`detection`).
- `task verify` and `ateam doctor --check` green; change archived per the Close rule.
