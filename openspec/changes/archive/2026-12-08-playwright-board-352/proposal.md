# Proposal: playwright-board-352
Approved-by: cglusky (2026-12-08) sha256:bf61cd0cf8b9

## Track

`design`: the change adds a `ui:e2e` target to `Taskfile.yml`, a gate file (protocol § 2 step 1). The test layering itself was ruled in #349 (`openspec/changes/archive/2026-12-08-svelte-js-ts-contract-349/design.md`, D6, approved at sha256:ec5060074125); `design.md` settles what D6 left open.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Each browser test gets its own throwaway repository and its own server** (recommended (a)). A test copies a small committed folder to a temporary directory, makes it a git repository with no remote, and starts the built `ateam` binary there on a free port with a cleaned environment, so no forge token, no fixed port and none of your repositories is ever touched. The server is stopped and the folder removed when the test ends; a server that does not announce itself within ten seconds fails the test with its output attached. (b) One shared server for the whole run, which is faster but lets tests see each other's cards.
- **Four journeys, no screenshot comparisons** (recommended (a)). The board loads and responds to a click; a card is created and moved and is still there after a reload; a failed state load shows the server's error and recovers on "Reload state"; the new-card dialog opens from the keyboard, keeps focus inside, closes on Escape and returns focus to its button. (b) Add the settings dialog, the table view and the OpenSpec tab now; more coverage, more upkeep before CI runs any of it.
- **The failure is injected in the browser, not the server** (recommended (a)). The test answers one state request with an error, then lets the real server answer the reload. (b) Break the server's cache file on disk: it already recovers from a corrupt file, and an unreadable file does not stop a root user, which CI often is. (c) A test-only failure switch in the server: new production code for a test.
- **The browser run is its own command, outside `task verify` for now** (recommended (a)). `task ui:e2e` builds the binary, installs Chromium if missing (a download on first run) and runs the tests. `task verify` and CI are unchanged; #354 adds the CI run. (b) Add it to `task verify` now: every local verify needs a browser download, and CI would fail until #354 installs one.
- **No new spec text** (recommended (a)). The tests cite the board's existing requirement, whose scenarios already state the behaviour they check. (b) Add a scenario naming the browser journeys: a second statement of the same behaviour.

## Why

#352: the board is only tested as server-rendered HTML and helper functions (`ui/src/lib/*.test.ts`); nothing proves the built assets hydrate and work in a browser when served by Go.

## What Changes

1. `ui/package.json` and lockfile: `@playwright/test` and a `test:e2e` script; `ui/playwright.config.ts`; `ui/e2e/` with one fixture module, the fixture repository and the journey specs.
2. `ui/vite.config.ts`: Vitest `test.include` limited to `src/` and `scripts/`, so Vitest never collects `e2e/`.
3. `Taskfile.yml`: `ui:e2e`. `.gitignore`: Playwright's output folders. `AGENTS.md`: the command line.

## Scope & Non-Goals

- **In-bounds:** the files above and this change.
- **Non-goals:** CI (#354); Firefox and WebKit; screenshot or visual comparison suites; any change to the board or server code.

## Definition of Done

- `task ui:check`, `task ui:test`, `task ui:build` and `task ui:e2e` pass; `task verify` and `ateam doctor --check` green.
- A deliberate behaviour change to the board is caught by the matching journey, with the `cp` + SHA-256 record (protocol § 3).
- Browser and runtime versions and the remaining coverage limits recorded in the PR.
