# Design: svelte-js-ts-contract-349

Drafted by claude (opus, medium) with the design skill. Ruling is the owner's; #350–#354 implement.

## Context

Opened in this run at `2b0c000`:

- Scanner discovery: `internal/testspec/check.go:113` accepts only `.test|.spec` + `ts|tsx|js|jsx`; `:98` skips `node_modules`, `.svelte-kit` and others at any depth, `:106` skips `ui/build`, `internal/web/dist`, `coverage`, `bin`, `.ateam` at the root only. Test files under `testdata` are scanned (`openspec/specs/test-attribution/spec.md:69`).
- TypeScript resolution is pinned to `ui/`: `internal/testspec/vitest.mjs:13` and `:125` call `createRequire(<root>/ui/package.json)('typescript')`; `check.go:149-153` tells the user to run `npm ci in ui/`. The spec states it (`test-attribution/spec.md:71`), as do `docs/test-attribution.md:18`, `docs/adoption.md:111` and the init template `internal/bootstrap/templates.go:330`. A root-package or workspace adopter cannot scan without a `ui/` copy.
- Framework detection is by import: only `'vitest'` imports bind `it`/`test` (`vitest.mjs:33`); an unbound global `test` also counts (`:49`). Probed in this run: a `*.spec.ts` importing `test` from `@playwright/test`, or from a local `./fixtures` module, yields **no declarations and no error**, so Playwright tests pass `ateam test-spec` uncited today.
- ATeam's own UI: `ui/package.json:6-12` (scripts `check`, `test:unit`, `build`; npm lockfile), Vitest only, no Playwright; `ui/vite.config.ts:4-6` sets no `test.include`, so Vitest's default would also pick up a future `e2e/*.spec.ts`. Component tests render through `svelte/server` (`ui/src/lib/ModelRoutingPanel.test.ts:2`): SSR HTML, no DOM, no hydration.
- Taskfile: `test:spec` (`Taskfile.yml:74-78`), `ui:install|check|test|build` (`:90-114`) all `npm` in `ui/`.
- CI: both forges run Node `22` with `npm ci` at root and in `ui/` (`.github/workflows/ci.yml:41-51`, `.gitea/workflows/ci.yml:41-50`). No browser install.
- Adoption: `docs/adoption.md:12` (adopter writes their own `Taskfile.yml` with `verify`; `ateam doctor --check` requires it), `:20` (init is language-blind), `:29` ("no Python or JavaScript recipe" for mutation), `:37-74` (the Rust section: the precedent shape for a partial-language claim). Non-Go mutation is the manual `cp` + SHA-256 procedure (`.agents/protocol.md:55`).

## Goals / Non-Goals

**Goals:** a written, testable support claim for plain JS, TS and SvelteKit adopters; the smallest scanner change that removes the `ui/` pin; Playwright tests either attributed or refused, never silently passed; recipes and fixtures that prove each claimed row.

**Non-goals:** language detection or a generated Taskfile in `ateam init`; a generic plugin or framework registry; a JS port of `ateam mutate`; ESLint/Prettier for ATeam's own `ui/`; overwriting any adopter file; visual snapshot suites.

## Decisions

**D1. Package managers.** (a) *Recommended:* npm only (npm workspaces included); pnpm, Yarn (any linker), Bun and Deno are documented as not claimed. Cost: none beyond today's CI. Forecloses nothing; a later issue adds a row with a fixture. (b) npm + pnpm: pnpm's `node_modules` symlinks resolve through Node's own lookup, so the scanner change is the same; cost is one fixture, a pnpm setup step in both forges' workflows (gate files) and docs. (c) Claim all: unproved rows, which #354 forbids. *Adopter seam:* a pnpm user with hoisted `typescript` likely works but is told it is unproved; Yarn PnP has no `node_modules` and fails with D3's actionable error.

**D2. Node versions.** (a) *Recommended:* Node 22 and 24 (the maintenance and active LTS lines), proved by running the adoption fixtures on both; the main `Verify` job stays on 22. Cost: a second fixture run per CI. (b) 22 only: what CI already runs, but 22 leaves maintenance in April 2027, and new adopters default to 24. (c) "Current LTS" with no CI proof. *Adopter seam:* other versions are not refused; the docs name the two proved lines.

**D3. Layouts and TypeScript resolution.** Claimed layouts: a package at the repository root; one nested package (ATeam's `ui/`); npm workspaces with `typescript` installed at the root or in the member. (a) *Recommended:* resolve `typescript` per test file with Node's own algorithm (`createRequire(<test file>)`), refusing a resolution outside the repository root. It replaces `vitest.mjs:13,125` and the `ui/` wording at `check.go:149-153`; a file with no `typescript` reachable fails exit 2 naming that file's nearest `package.json` directory. Cost: about 15 lines plus tests. (b) Root, then `ui/` fallback: two layouts, workspace members with their own `typescript` still fail. (c) A path in `.agents/ateam.json`: a new setting under the feature freeze, and wrong for mixed workspaces. *Adopter seam:* run your package manager's install before `ateam test-spec`; a Go-only or Rust repository still needs no Node (`spec.md:71` unchanged for them).

**D4. Discovered extensions.** (a) *Recommended:* match Vitest's and Playwright's default test globs, `.test|.spec` + `.?(c|m)[jt]s?(x)`, adding `.mjs .cjs .mts .cts` to `check.go:113`. Cost: one list and four fixture rows. (b) Keep today's four extensions and document the rest as unscanned: tests the runners execute stay silently uncited. *Adopter seam:* previously ignored `.mts`/`.mjs` tests start needing citations; `--base` limits that to changed tests.

**D5. Playwright attribution and fixture wrappers (#351).** Declarations: `test(title, fn)` and `.only/.skip/.fixme/.fail` with a title and a function, from `@playwright/test` by named, aliased or namespace import; `describe`, hooks, `step`, `use` and title-less `test.skip()`/`fixme()`/`slow()` annotations are not tests. (a) *Recommended:* also follow one static hop: a binding created in the same file, or imported from a repository-relative module, whose value is `<playwright test>.extend(...)` (chains of `.extend` included, bounded depth) counts as Playwright `test`; the same rule covers Vitest's `test.extend`. Any other `test`/`it` imported from a non-framework module fails closed: "unsupported test wrapper". Cost: the largest parser change in the milestone. (b) Direct imports only, every other `test` import fails closed: cheaper, but breaks the standard `fixtures.ts` pattern, so adopters must rewrite spec files. (c) Match any call named `test`: catches helpers, misses aliases. *Adopter seam:* Playwright tests that pass uncited today start failing; `--base` gates only changed ones; a dynamically built wrapper gets the fail-closed message and the docs' list of limits.

**D6. Test boundaries.** (a) *Recommended:* unit = Vitest on modules; component = Vitest with `svelte/server` render (today's pattern, no new dependency); browser = Playwright in `e2e/`, against the production build served by `ateam serve` (ATeam) or the adopter's own preview/server, with Vitest's `test.include` narrowed so the two never collide. Hydration and interaction are browser-only. Browser baseline: Chromium; Firefox and WebKit not claimed. (b) Add jsdom + Testing Library for component interaction: two dependencies and a second interaction layer that does not prove the built assets. *Adopter seam:* none forced; the recipe names where each kind goes.

**D7. Lint, type and build gates.** (a) *Recommended:* a documented `verify` recipe whose steps call the project's own package scripts (`npm run lint` if present, `npm run check` (`svelte-check` or `tsc --noEmit`), `npm test`, `npm run build`, optional `npm run test:e2e`) plus the three `ateam` lines, as the Rust section does; ATeam's own `ui/` gains no linter. (b) `ateam init` detects `package.json` and writes the Taskfile: new mechanism under the freeze, and it risks overwriting brownfield files. *Adopter seam:* doing nothing leaves `doctor --check` failing on the missing `verify`, as today.

**D8. Mutation evidence.** (a) *Recommended:* the existing manual procedure (`protocol.md:55`) as the claimed path for JS, TS and `.svelte`, with a worked recipe: checksum, mutate, run the named test, restore, checksum; a mutant that fails type-check or build is `invalid`, never `detection`. Docs also give a StrykerJS outcome table (`Killed`→detection, `Survived`→survivor, `NoCoverage`/`CompileError`/`RuntimeError`→invalid, `Timeout`→inconclusive) for adopters who install it, as `cargo-mutants` is for Rust; Svelte under Stryker is not claimed. (b) Extend `ateam mutate` to JS: Node has no `-overlay`, so it needs a tree copy; a new mechanism. *Adopter seam:* no tool to install; the recipe is copy-paste.

**D9. Acceptance fixtures (#354).** (a) *Recommended:* committed trees under `testdata/adoption/{js-root,ts-workspace,sveltekit,brownfield}/` with `package.json` and lockfile; their test sources carry a `.fixture` suffix so ATeam's own scan skips them, and one script copies a tree to a temp git repository, renames the sources, runs `npm ci`, `ateam init`, the D7 recipe and the expected-failure cases (uncited test, dangling citation, mutated behaviour). The brownfield tree's own `AGENTS.md`, scripts and lockfile are checksummed before and after `ateam init` (no `--force`). (b) Go tests writing trees from strings: no lockfiles, no real installs or browser. (c) A separate fixtures repository: realistic, but two places to change and gate. *Adopter seam:* none; fixtures are ATeam's evidence.

## Risks / Trade-offs

- D5's one-hop resolution is the riskiest parser work; #351 owns its mutation evidence and the documented limits.
- D3 runs adopter-installed `typescript` from inside the repository root; refusing outside resolution keeps a stray `~/node_modules` out.
- Gitea runners may lack Chromium's system libraries; #354 records the run or marks it unproved.

## Migration Plan

Adopters upgrading see Playwright and `.mts`/`.mjs` tests start needing citations (D4, D5): run `ateam test-spec --base <ref>` while citing them. Repositories with `ui/node_modules/typescript` keep working under D3. No file is rewritten.

## Open Questions

All need an owner ruling; approving accepts each recommendation. D1 (npm only vs npm + pnpm) and D2 (22 + 24 vs 22 only) set CI cost; D5 sets #351's size.
