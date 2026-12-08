# Design: playwright-board-352

Drafted by claude (opus, medium) with the design skill. Ruling is the owner's. D6 of #349 is settled (Vitest for modules and `svelte/server` renders, Playwright in `ui/e2e/` against the production build served by `ateam serve`, Chromium only, Vitest `test.include` narrowed); this design covers what D6 left open.

## Context

Opened in this run at `a1966c9`:

- Server: `ateam serve --addr` defaults to `127.0.0.1:8420` (`cmd/ateam/main.go:872-873`) and accepts any listen address (`:882`); it prints `ATeam PM Board listening on http://<addr>` on stdout once listening (`cmd/ateam/serve.go:25-26`), so `--addr 127.0.0.1:0` announces the kernel-chosen port. The repository is the nearest `.git` ancestor of the working directory (`main.go` `findRepoRoot`).
- Data: `/api/state` runs `state.Refresh` on the active repository and lists its tasks (`internal/web/server.go:318-333`); `ListTargets` needs the repository's own `Taskfile.yml` (`internal/taskrunner/taskrunner.go:28-30`). Card writes go to that repository's `.ateam/` cache (`server.go:517-586`); registered repositories come from `<repo>/.ateam/repos.json` (`server.go:236-253`). Forge detection reads `GITEA_URL` from the environment (`internal/review/forgedetect.go:46`) and tokens from `GITEA_TOKEN`/`GH_TOKEN` (`internal/state/token.go:23`), so an inherited environment can point a test server at a live forge.
- Failure on disk is not a failure: a cache that does not parse is preserved and the load continues empty (`internal/state/state.go:1665-1673`).
- Board UI: heading `Universal Agentic Harness & PM Board` (`ui/src/routes/+page.svelte:396`); state loads on mount (`:163-166`); a failed load shows `role="alert"` with the server's text and a `Reload state` button (`:449-450`); tabs are `aria-pressed` buttons (`:583-604`); `+ New Card` (`:647-648`) opens a `<dialog>` labelled `New board card` (`:1028`) with a required title, a column select and `Create Card` (`:1032-1085`); columns are `section`s labelled by column (`:659`); a card's drawer has a column select labelled `Move <id> to column` (`:1300`). Dialog focus containment and Escape come from `showModal`, focus is restored to the opener by `data-focus-key` (`ui/src/lib/modal.ts:1-27`).
- Tooling: `ui/package.json:6-12` has no browser runner; `ui/vite.config.ts:4-6` sets no `test.include`; Vitest tests live in `ui/src/lib/` and `ui/scripts/`. `Taskfile.yml:90-114` holds the `ui:*` targets; `ui:build` copies `ui/build` into `internal/web/dist` which the binary embeds (`server.go:110-127`), and `build` (`:116-122`) writes `bin/ateam`. `.gitignore:9-13` ignores UI build output but not Playwright's `test-results/` or `playwright-report/`.
- Attribution: `ateam test-spec` accepts Playwright `test(...)` from `@playwright/test` and one-hop `.extend` fixtures (#351, `openspec/specs/test-attribution/spec.md`). The board requirement `harness/spec.md` § *Board state and authenticated API access* already states load-failure errors, dialog focus/Escape and card create/move.
- Playwright: `@playwright/test` 1.65.1 (2026-11-13) is the newest release older than two weeks; Node here is 22.23.2.

## Goals / Non-Goals

**Goals:** prove the built board hydrates and works in Chromium through the Go server; isolate every test from the user's repositories, forge credentials and ports; bounded, diagnosable startup; a caught deliberate regression.

**Non-goals:** CI wiring (#354); Firefox/WebKit; visual snapshots; changes to board or server code.

## Decisions

**E1. Server and data per test.** (a) *Recommended:* a test-scoped Playwright fixture in `ui/e2e/fixtures.ts` (`test = base.extend(...)`, the one-hop form #351 attributes) copies `ui/e2e/repo/` (an `AGENTS.md` and a two-target `Taskfile.yml`) to `mkdtemp`, runs `git init` and one commit with a fixed identity and no remote, then spawns `../bin/ateam serve --addr 127.0.0.1:0` there with an environment of only `PATH`, `HOME=<tmp>` and `GIT_CONFIG_NOSYSTEM=1`. It waits for the announce line with a 10 s bound, attaching stdout/stderr to the failure; teardown sends SIGTERM, waits 5 s, then SIGKILL, and removes the directory. Cost: about 70 lines; a Go server start is well under a second. (b) Playwright `webServer` with one server and one repository: fixed port, shared cards between tests, startup diagnostics only on stdout. (c) Worker-scoped server: cheaper, but card state leaks between tests in a worker. *Adopter seam:* none; these are ATeam's own tests. Doing nothing about the environment lets a developer's `GITEA_URL`/`GH_TOKEN` reach a live forge from a test.

**E2. Journeys.** (a) *Recommended, four specs in `ui/e2e/board.spec.ts`:* **load** — heading and all six column regions visible, then clicking the `Table` tab sets `aria-pressed` (only a hydrated page responds); **create and move** — create a card through the dialog, see it in `Backlog`, move it with the drawer select, reload, see it in the new column (persisted by the server); **failure and recovery** — E3; **keyboard** — Tab to `+ New Card`, Enter opens the dialog with focus inside, Tab stays inside, Escape closes it and focus returns to the button. (b) Also the settings dialog, table editing and the OpenSpec tab: more upkeep before any CI runs them. *Adopter seam:* none.

**E3. Failure injection.** (a) *Recommended:* `page.route('**/api/state')` fulfils the first request with 500 and `{"error":"e2e: injected state failure"}`, then falls through to the server; the test asserts that text in `role="alert"`, clicks `Reload state`, and asserts the alert is gone and the columns render. (b) Corrupt or `chmod 000` the cache: the load recovers from corruption (`state.go:1665-1673`) and root ignores file modes, which CI containers often run as. (c) A test-only failure switch in the server: production code that exists for a test. *Adopter seam:* none.

**E4. Command and gate placement.** (a) *Recommended:* `task ui:e2e` runs `task build`, then `npx playwright install chromium` (a no-op once cached; a ~150 MB download the first time) and `npm run test:e2e` in `ui/`. It stays out of `verify` and CI until #354. Failures keep a trace and screenshot (`trace: 'retain-on-failure'`, `screenshot: 'only-on-failure'`); `retries: 0`, so a flake is a failure. (b) Add it to `verify` now: every local verify needs Chromium, and CI's `Required` would fail until #354 installs it. (c) Leave the browser install to the developer: one more undocumented step. *Adopter seam:* a contributor who never runs `task ui:e2e` sees no change.

**E5. Spec text.** (a) *Recommended:* none; each test cites `openspec/specs/harness/spec.md#Requirement: Board state and authenticated API access`, whose scenarios state the checked behaviour. (b) A MODIFIED delta adding a browser-journey scenario: repeats existing text and widens the digest. *Adopter seam:* none.

## Risks / Trade-offs

- A test that waits on text the board renders after hydration can pass on server HTML; E2's load journey asserts a click result, not only text.
- `page.route` proves the board's handling of a failure the server would send, not that the server sends it; Go tests in `internal/web/server_test.go` own that.
- First run downloads Chromium; offline runs fail at install with Playwright's own message.

## Migration Plan

None: new files and one new target; existing commands are unchanged.

## Open Questions

All need an owner ruling; approving accepts each recommendation. E1 (per-test server) and E4 (outside `verify`) set run cost; E2 sets what "main board interaction" means for this issue.
