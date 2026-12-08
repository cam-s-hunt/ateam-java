# Tasks: js-recipes-353

## 1. Approval

- [x] 1.1 Owner approves the proposal. Judged under hold-my-beer: codex (gpt-6-astra, medium) at sha256:d29099a7cdaa, option (a) on both new decisions (PR #727 comment 7524725996).

## 2. Implementation

- [x] 2.1 D7 recipe: add `docs/adoption.md` § JavaScript, TypeScript and Svelte repositories (premise `docs/adoption.md:12,37-74`): what works unchanged, npm only (workspaces included) on Node 22 and 24, pnpm/Yarn/Bun/Deno not claimed, the `verify` task calling project scripts plus the three `ateam` lines, brownfield merge steps (keep scripts, lockfile and instructions; `ateam init` without `--force` appends only missing `.gitignore` entries, `internal/bootstrap/bootstrap.go:203-241`), runtime dependencies (Node and npm for the recipe; Go-only hooks need none). Accept: no sentence claims init changes no existing file.
- [x] 2.2 D8 mutation: the checksum, mutate, type-check, test, restore, checksum recipe for `.js`, `.ts` and `.svelte` (premise `.agents/protocol.md:55`), with a type-check or build failure reported `invalid`; the StrykerJS table verified against Stryker's current docs (link and date recorded); Svelte under Stryker not claimed. Accept: the `ateam mutate` row (`docs/adoption.md:29`) no longer says there is no JavaScript recipe.
- [x] 2.3 Worked examples on ATeam's `ui/`: a TS logic fault in a `ui/src/lib/*.ts` function caught by its Vitest test, and a Svelte behaviour fault in `ModelRoutingPanel.svelte` caught by its render test, each with the stated correct and wrong behaviour, the independent oracle, and the generated-check decision; plus one type-breaking mutant reported `invalid`. Accept: baseline, mutant and restored runs and SHA-256 before and after recorded here.
- [x] 2.4 Recipe runs: plain JS, TS and SvelteKit projects created in a temp folder, `ateam init`, the D7 `verify`, on Node 22 and 24. Accept: commands, versions and exit codes recorded here.
- [x] 2.5 Generated text: `internal/bootstrap/templates.go:177,287` and `docs/adoption.md:3,20` name the JS/TS/Svelte section beside the Rust pointer; spec delta applied wording checked; `task verify` and `ateam doctor --check` green.

## 2a. Review round 1 (REQUEST CHANGES, codex (gpt-6-astra, medium) at 9000c52)

- [x] 2a.1 P2: the recipe's step 4 said "stop here" on an `invalid` mutant before step 6's restore, leaving the mutant in the tree (premise `docs/adoption.md:110-112` at 9000c52). Fix: step 4 skips step 5 and goes to step 6; step 6 runs for every outcome, checks the checksum and reruns the baseline; step 2 now checks the baseline's check and test exits and stops before mutating when either fails (`inconclusive`); a failed restore is copied again and reported `inconclusive`. Accept: followed literally on `ui/src/lib/modal.ts` with `returnFocus(opener, 42)`: step 1 sha256 `d8301167…c505`; step 2 check 0, test 0; step 4 check 1 (`invalid`), step 5 skipped; step 6 checksum matched, rerun check 0, test 0; tree clean.


Recipe runs (task 2.4), 2026-12-08, `ateam` built from this branch at a9e32ab, Task 3.53.1. Projects created in a temp folder, each a git repository with one `openspec/specs/demo/spec.md` and the `docs/adoption.md` `Taskfile.yml`, committed, then `ateam init` (no `--force`):

- `js-root`: `npm init -y`; `npm i -D vitest@3 typescript@5` (resolved vitest 3.2.7, typescript 5.9.3); `src/sum.js` + cited `src/sum.test.js`; scripts: `test`.
- `ts-root`: same plus `tsconfig.json`; scripts `check` (`tsc --noEmit`), `test`, `build` (`tsc`).
- `sveltekit`: `npx sv@1.7.1 create sveltekit --template minimal --types ts --add "vitest=usages:unit" --install npm` (resolved @sveltejs/kit 3.5.2, svelte 5.60.2, svelte-check 4.7.9, typescript 6.0.3, vite 8.4.2, vitest 5.1.2); cited `greet.spec.ts` and a `Greeting.svelte` + `Greeting.test.ts` rendered through `svelte/server`.

`ateam init`: `package.json` and `package-lock.json` digests unchanged in all three; the only tracked change was 3 lines appended to `.gitignore`.

Each step run separately, then `task verify`, on Node 22.23.2 (Homebrew) and 24.23.0 (`npx -p node@24`), npm 10.9.8: `npm ci`, `npm run lint --if-present`, `npm run check --if-present`, `npm test`, `npm run build --if-present`, `ateam state spec-check`, `ateam test-spec`, `ateam doctor --check`, `task verify`: exit 0 on every step, all 6 project/version pairs, tree clean after. Negative: removing the citation in `js-root` and `sveltekit` made `ateam test-spec` exit 1 and `task verify` exit 201; restored. Found on the way: without `typescript` installed, `js-root`'s `ateam test-spec` exited 2 ("typescript is not installed for ui/"), so the docs tell plain JS projects to add it; the message wording is #350's.

Mutation (task 2.3), ATeam `ui/` at a9e32ab, Node 22.23.2, `npm ci` in `ui/`; script: checksum and `cp` backup, baseline `npx vitest run <test>`, `perl` edit, `npm run check`, test only if check passed, `cp` restore, checksum, rerun:

- TS logic: correct, the dialog's focus returns to the first element whose `data-focus-key` equals the opener's; wrong, the first whose key differs. `modal.ts` `el.dataset.focusKey === key` → `!==`. Baseline 0; check 0; test 1, `focuses the keyed replacement when the opener was re-rendered (a card moved column)`: "expected "spy" to be called once, but got 0 times"; sha256 `d8301167…c505` before and after; restored 0. Oracle: literal stub elements. `detection`.
- Svelte behaviour: correct, absent routing data shows the "server that supports routing" note; wrong, the note shows only for `unconfigured`. `ModelRoutingPanel.svelte` `{:else if status === 'unavailable'}` → `'unconfigured'`. Baseline 0; check 0; test 1, `treats absent metadata as unavailable rather than unconfigured or eligible`: "expected '<!--[--><section class="routing-panel…' to contain 'server that supports routing'"; sha256 `15e09dd7…71b4` before and after; restored 0. Oracle: literal strings. `detection`.
- Type break: `modal.ts` `returnFocus(opener, key)` → `returnFocus(opener, 42)`. Check 1: "Argument of type 'number' is not assignable to parameter of type 'string'." (`modal.ts` 11:24); test not counted, though run alone it failed `focuses the keyed replacement…`. Checksum matched; restored 0. `invalid`.

Generated checks: not needed. This change adds documents and generated text only, no new logic; the worked examples exercise existing tests, which check single literal cases with no stated law, grammar or history.

StrykerJS states read 2026-12-08 at https://stryker-mutator.io/docs/mutation-testing-elements/mutant-states-and-metrics/ (Pending, Killed, Survived, No coverage, Timeout, Runtime error, Compile error, Ignored; Stryker counts Timeout as detected, mapped here to `inconclusive` per D8). https://stryker-mutator.io/docs/stryker-js/introduction/ lists Svelte as supported; not claimed here.

## 3. Close

- [x] 3.1 After the approving review record: apply the spec delta to `openspec/specs/harness/spec.md`, archive this change in a document-only commit, and arm auto-merge when the coordinator says so.
