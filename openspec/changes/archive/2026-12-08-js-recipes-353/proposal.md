# Proposal: js-recipes-353
Approved-by:
Judged-by: codex (gpt-6-astra, medium) sha256:d29099a7cdaa

## Track

`quick`: no design trigger applies. The design was ruled in #349 (`openspec/changes/archive/2026-12-08-svelte-js-ts-contract-349/design.md`, D1, D2, D7 and D8, approved at sha256:ec5060074125). This change adds one Scenario to one existing `harness` Requirement, touches one capability and no gate file (`Taskfile.yml` and the workflows stay as they are), adds no exported surface, and is off every boot and durability path. It changes documents and generated instruction text only.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **JavaScript projects get a written check recipe that calls their own scripts** (D7, already approved). A new section of the adoption guide, shaped like the Rust one, gives a `verify` task running `npm run lint` (if the project has it), `npm run check`, `npm test`, `npm run build`, optionally `npm run test:e2e`, then the three `ateam` lines. Only npm on Node 22 and 24 is claimed (D1, D2); pnpm, Yarn, Bun and Deno are named as untested. It says `ateam init` writes no task file and keeps existing scripts, lockfiles and instructions, adding only missing `.gitignore` lines.
- **Mutation evidence for JS, TS and Svelte is the copy-and-checksum procedure, written out** (D8, already approved), plus a StrykerJS outcome table checked against Stryker's current docs. Svelte under Stryker is named as untested.
- **A mutant is type-checked before its test counts** (new, recommended (a)). Vitest strips types without checking them, so a mutant that breaks the types can still run and fail a test. (a) The recipe runs `npm run check` on the mutant first; if that fails the outcome is `invalid` and the test result is not counted. (b) Run only the test and ask the reporter to judge: cheaper, but lets a type error pass as `detection`.
- **Proof runs in throwaway projects now; committed example projects come in #354** (new, recommended (a)). (a) This change runs the recipe in a plain JS, a TS and a SvelteKit project created in a temporary folder on Node 22 and 24, and records the commands, versions and exit codes here. The two worked mutation examples (a TS logic fault and a Svelte behaviour fault) use ATeam's own `ui/` code and tests, so anyone can repeat them. #354 then commits fixture projects and runs them in CI. (b) Commit fixture projects here: it duplicates #354's four trees (D9) and its CI work.
- **Generated instructions point JS adopters at the recipe.** The language paragraph `ateam init` writes (and its copy in `docs/adoption.md`) adds JS/TS/Svelte next to the Rust pointer. The protocol text is unchanged: its non-Go procedure and its `invalid` rule already cover this.

## Why

#353: `docs/adoption.md:29` says there is no JavaScript mutation recipe, and `:12` tells non-Go adopters only to write their own `verify`. JS/TS and Svelte adopters need runnable checks and honest mutation evidence without copying ATeam's Go Taskfile.

## What Changes

1. `docs/adoption.md`: new § JavaScript, TypeScript and Svelte repositories; the `ateam mutate` row and line 3 point to it.
2. `internal/bootstrap/templates.go` (both copies of the language paragraph) and the matching sentence in `docs/adoption.md:20`.
3. The spec delta (one Scenario).

## Scope & Non-Goals

- **In-bounds:** the files above and this change.
- **Non-goals:** TypeScript resolution (#350), Playwright attribution (#351), ATeam's board browser tests (#352), committed fixtures and CI (#354), a JS `ateam mutate`, any linter for ATeam's `ui/`, any Taskfile or workflow change.

## Definition of Done

- Recipe runs recorded in `tasks.md` (command, Node and npm versions, exit status) for plain JS, TS and SvelteKit on Node 22 and 24; two worked mutations reported `detection` with restored checksums matching; one type-breaking mutant reported `invalid`.
- `task verify` and `ateam doctor --check` green; change archived per the Close rule.
