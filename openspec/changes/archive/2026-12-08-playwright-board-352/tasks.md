# Tasks: playwright-board-352

## 1. Approval

- [x] 1.1 Owner approved `proposal.md` and `design.md` at sha256:bf61cd0cf8b9 (2026-12-08), recommended options.

## 2. Tooling

- [x] 2.1 Add `@playwright/test` 1.65.1 and a `test:e2e` script (premise `ui/package.json:6-12`). Accept: `npm ci` in `ui/` reproduces the lockfile.
- [x] 2.2 Narrow Vitest `test.include` to `src/**/*.test.ts` and `scripts/**/*.test.js` (premise `ui/vite.config.ts:4-6`). Accept: `task ui:test` collects the same files as before and none under `e2e/`.
- [x] 2.3 Add `ui/playwright.config.ts`: Chromium project, `testDir: 'e2e'`, `retries: 0`, trace and screenshot kept on failure (E4). Accept: `npx playwright test --list` lists only `e2e/` specs.
- [x] 2.4 Add `ui:e2e` to `Taskfile.yml` (gate file; premise `Taskfile.yml:108-122`), Playwright output folders to `.gitignore` (premise `.gitignore:9-13`), and the command line to `AGENTS.md`. Accept: `task ui:e2e` runs from a clean checkout after `task ui:install`; `ateam doctor --check` green.

## 3. Fixture and journeys

- [x] 3.1 `ui/e2e/fixtures.ts` and `ui/e2e/repo/` per E1 (premise `cmd/ateam/main.go:872-882`, `serve.go:25-26`, `forgedetect.go:46`). Accept: a server given a bad binary path fails within 10 s with its output attached; no file outside the temp directory changes (checksum of `ui/e2e/repo/` before and after).
- [x] 3.2 `ui/e2e/board.spec.ts` with the four E2 journeys and the E3 injection, each citing the board requirement (premise `+page.svelte:396,449-450,583-604,647-648,659,1028,1300`, `modal.ts:1-27`). Accept: `task ui:e2e` passes; `task test:spec` passes.
- [x] 3.3 Mutation evidence (protocol § 3, `cp` + SHA-256): one board change per journey (e.g. drop the `Reload state` handler, skip focus restore), each run reported as `detection`/`survivor`/`invalid`/`inconclusive`, file restored and checksum matched. Done: four `detection`s (Table click no-op, move to same column, Reload state no-op, `show()` for `showModal()`); records in PR #731.

## 4. Close

- [x] 4.1 Record Chromium and Node versions and remaining coverage limits in the PR; `task verify` green. Done: PR #731 description, verify green at 2ddf769.
- [x] 4.2 After the approving review record, archive this change in a document-only commit and hand off `holding`. Archived after the approving record (codex (gpt-6-astra, medium), APPROVE at 9c363ca).
