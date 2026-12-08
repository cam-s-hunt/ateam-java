# Proposal: svelte-js-ts-contract-349
Approved-by: cglusky (2026-12-08) sha256:ec5060074125

## Track

`design`: it sets the support contract that #350–#354 implement, which changes the `test-attribution` and `harness` capabilities, adopter-facing behaviour of `ateam test-spec`, and both forges' workflows (gate files). This change itself edits documents only. See `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Only npm is supported for JavaScript projects at first** (D1). Projects using npm, including npm workspaces, get a tested path; pnpm, Yarn, Bun and Deno users are told plainly that their setup is untested. Adding pnpm later costs one example project and a setup step in CI.
- **Node 22 and Node 24 are the tested versions** (D2). The example projects run on both, so a new project on today's Node works; the main check keeps running on 22.
- **The test checker finds TypeScript wherever the project installed it** (D3). A project with its code at the top level or in a workspace no longer needs a copy under `ui/`; when TypeScript is missing the error names the folder to install in. ATeam's own layout keeps working.
- **Every test file name the test runners accept is checked** (D4). Tests in `.mjs`, `.cjs`, `.mts` and `.cts` files start needing a spec citation instead of being skipped.
- **Playwright tests need spec citations, including tests that use a shared fixtures file** (D5). Today they pass the check uncited without notice; after this, an uncited one fails, and a test helper the checker cannot follow is refused with a message rather than ignored.
- **Each kind of test has one place** (D6). Logic and server-rendered components stay in Vitest; anything needing a real browser runs in Playwright against the built app, Chromium only.
- **Projects keep their own lint, type and build commands** (D7). The docs give a check recipe that calls a project's existing scripts; `ateam init` still writes no task file and changes no existing file.
- **Mutation evidence for JavaScript is the existing copy-and-checksum procedure** (D8), written out step by step, plus a table for teams that already use StrykerJS. A mutant that fails to type-check or build never counts as caught.
- **Example projects in the ATeam repository prove each supported row** (D9): a plain JS project, a TS workspace, a SvelteKit app and an existing project whose files must come through setup unchanged.

## Why

#349 asks for a supported adoption path for plain JS/TS and SvelteKit before the v0.5.0 milestone is built. Today the checker only finds TypeScript under `ui/`, and Playwright tests pass it uncited without notice (both shown in `design.md` § Context).

## What Changes

This change writes `design.md` and, after approval, reconciles the bodies of #350–#354 to the approved decisions. Code, workflows and docs change in those issues, not here.

## Scope & Non-Goals

- **In-bounds:** this change's documents; the text of #350–#354.
- **Non-goals:** any code, test, workflow, Taskfile or doc change; language detection in `ateam init`; a plugin framework; a JS `ateam mutate`; release versioning.

## Definition of Done

- `ateam state spec-check` passes; `proposal.md` ≤ 60 lines, `design.md` ≤ 120 lines.
- The owner's `Approved-by:` at the digest `ateam state spec-queue` prints; then #350–#354 edited to name the decisions they implement, and their `Depends on:` lines checked.
