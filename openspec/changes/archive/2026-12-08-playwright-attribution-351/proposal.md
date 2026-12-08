# Proposal: playwright-attribution-351
Approved-by: cglusky (2026-12-08) sha256:e2767df668a6

## Track

`quick`: no design trigger applies. The design was ruled in #349 (`openspec/changes/archive/2026-12-08-svelte-js-ts-contract-349/design.md`, D5, approved at sha256:ec5060074125). This change modifies two existing `test-attribution` Requirements, touches one capability and no gate file, adds no exported surface, and is off every boot and durability path.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Playwright tests need citations** (D5, already approved in #349). A `test(...)` call with a title and a function, or its `only`, `skip`, `fixme` and `fail` forms, from `@playwright/test` (named, renamed or `* as` import) needs a spec citation, like a Vitest test. `describe`, hooks, `step`, `use` and condition-only `skip`/`fixme`/`fail`/`slow` calls are not tests and need none.
- **A fixtures file one step away counts** (D5, already approved). When a test file imports `test` from a file in the repository (`./fixtures`) whose exported `test` is the Playwright or Vitest `test` with `.extend(...)` applied, once or several times, its calls are tests too; the same holds for `.extend(...)` in the test file itself. Any other `test` or `it` imported from somewhere that is not Vitest or Playwright fails with "unsupported test wrapper", where today it passes silently.
- **That failure covers other test runners too** (new, recommended (a)). A `.test`/`.spec` file importing `test` or `it` from `node:test`, `@jest/globals`, `bun:test` or a package fails the same way. (b) Exempt named runner modules: their tests pass uncited, which is today's silent gap.
- **A fixtures file may hand on the plain Playwright `test` and the default import counts** (new, recommended (a)). `export { test } from '@playwright/test'` in a fixtures file, and `import test from '@playwright/test'`, are treated as `test`. (b) Fail closed on both: adopters rewrite a working, documented import.
- **Only relative paths are followed** (new, recommended (a)). `./fixtures`, `../fixtures.js` (also found as `.ts`) and folder `index` files are read; a path alias (`$lib/…`, `@/…`), a workspace package, `export *` or a second file further away fails closed. Cost of (b), following `tsconfig` `paths`: a config reader the scanner does not have.
- **Under `--base`, the wrapper failure follows the file** (new, recommended (a)). With `ateam test-spec --base <ref>`, "unsupported test wrapper" is reported only for a file with a changed line or an untracked file, so a brownfield repository full of Jest or `node:test` files can adopt the gate; without `--base` it always fails. (b) Report it everywhere, as parse errors are: such a repository fails until every file is migrated.

## Why

#351: Playwright `*.spec.ts` tests, and tests importing `test` from a local fixtures module, yield no declaration and no error today (probed in #349), so they pass `ateam test-spec` uncited.

## What Changes

1. `internal/testspec/vitest.mjs`: Playwright imports, declaration and non-test member rules, `.extend` bindings, one read of each relative module a test file imports, and the "unsupported test wrapper" record.
2. `internal/testspec/check.go`: diff-scope that record by file under `--base`.
3. Tests in `ui/scripts/testspec.test.js` and `internal/testspec/`, with mutation evidence.
4. Wording: the spec delta, `docs/test-attribution.md` (limits and migration), `docs/adoption.md`, `docs/brownfield.md`.

## Scope & Non-Goals

- **In-bounds:** the files above and this change.
- **Non-goals:** running Playwright or installing browsers; Playwright component testing (`@playwright/experimental-ct-*`, which fails closed); `mergeTests`; `tsconfig` path aliases; adoption fixture trees (#354).

## Definition of Done

- Tests with literal expected values for each import form, modifier, annotation, nested `describe`, same-file and one-hop `.extend`, re-export, Vitest `.extend`, helper calls and strings, each fail-closed case, and `--base` scoping; each new branch shown able to fail by mutation (`detection`).
- `task verify` and `ateam doctor --check` green; change archived per the Close rule.
