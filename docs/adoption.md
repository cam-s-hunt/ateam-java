# Adopting ATeam in a repository

ATeam is an opinionated, Go-first agent harness, with partial Rust and Java support ([Rust repositories](#rust-repositories), [Java repositories](#java-repositories)) and partial JavaScript, TypeScript and Svelte support ([JavaScript, TypeScript and Svelte repositories](#javascript-typescript-and-svelte-repositories)). Its portable coordination mechanisms can be useful in other projects, but it does not provide a validated end-to-end workflow for every language. Choose its workflow intentionally: the generated instructions favor Ponytail’s smallest-complete-change discipline, OpenSpec, worktrees, issue-linked draft PRs, and explicit handoffs.

See [bringing ateam into an existing repository](brownfield.md) for a worked path through `init` and `doctor`, and [how the harness runs](hook-flow.md) for the hook lifecycle and which workflow rules rely on agent cooperation.

## Adoption steps

1. Build/install ATeam and make the executable available to your agents. Building ATeam is separate from building the project you want agents to edit.
2. Review your existing agent instructions and settings. Run `ateam init` in the intended repository without `--force` and merge what `ateam doctor --check` lists, as in the [brownfield guide](brownfield.md); `--force` is not the migration path. It overwrites generated documents/adapters but preserves client settings. Before it replaces any file whose bytes differ from the template (`AGENTS.md`, a contract, a skill, `openspec/config.yaml` and the rest), it copies the old bytes to `<name>.ateam-backup-<YYYYMMDD-HHMMSS>` beside the file and lists those paths under `backed_up` in its JSON output; move your own rules back from there. Follow the [MCP migration guide](mcp.md#migrating-existing-configurations) to merge registration into existing files.
3. Adapt the instructions to your language and actual delivery policy. Generated references to Go tooling, mutation checks, and verification targets are not automatic implementations of those checks. Keep canonical instructions and adapter/rule-index parity consistent.
4. Create a `Taskfile.yml` exposing your project's checks, including a `verify` target: `ateam doctor --check` fails without one, because the shipped skills and protocol run `task verify`. For example, a Python project's `verify` task could run its existing lint/type/test commands. Do not copy ATeam's own Taskfile unchanged: it expects this repository's `cmd/`, `internal/`, `go.mod`, and Svelte `ui/` layout.
5. Run `ateam doctor --check`, inspect `ateam task list`, and execute the project checks. Separately verify that your installed agent versions actually load the intended instructions, hooks, and MCP settings. A parity pass is not an integration certification.
6. Use pickup and handoff for continuity. Handoff can post to the open PR; use `--no-post` for a local-only checkpoint.

For non-Go mutation evidence, the shared protocol describes a manual backup/checksum approach, written out for JavaScript, TypeScript and Svelte in [their section](#javascript-typescript-and-svelte-repositories), and Rust adopters run `cargo-mutants` ([Rust repositories](#rust-repositories)). That is a workflow responsibility, not a built-in equivalent of `ateam mutate` for another language.

## Feature and language boundaries

ATeam is an opinionated harness primarily grounded in Go development. Initialization uses the same templates for all project languages; it does not detect language support or create a Taskfile. Review and adapt these instructions before adoption. ateam mutate checks only non-test .go source (Rust adopters use cargo-mutants; see [Rust repositories](#rust-repositories); Java adopters use PIT; see [Java repositories](#java-repositories); JavaScript, TypeScript and Svelte adopters use a copy-and-checksum recipe; see [JavaScript, TypeScript and Svelte repositories](#javascript-typescript-and-svelte-repositories)); verification targets belong to the adopting project. Shortcut scanning covers only .go, .ts, .js, .svelte, .sh, .yml, .yaml, .rs, .py, and .java files (excluding Go tests, .test.ts files, target, .venv, and `__pycache__` directories, Gradle and Maven build output, and submodule checkouts; Dockerfile and .toml are not scanned). Other languages are not validated as complete workflows. Ponytail modes change injected guidance, not model settings or guaranteed compliance. Use across the repositories that adopt it, not a built-in measurement, is the evidence for what works.

| Feature | Current behavior |
| --- | --- |
| `ateam init` | Writes the same templates regardless of language across Claude Code, Codex CLI, Gemini CLI, and Antigravity (`agy` via `.agents/hooks.json` and `.agents/plugins/ateam/`), including ~500k token context/auto-compaction defaults where supported (`.claude/settings.json`, `.codex/config.toml`, `.gemini/settings.json`). Without `--force`, leaves existing role contracts under `.agents/contracts/` in place; [link them to the base contracts](brownfield.md#existing-specialist-contracts). Does not inspect manifests to select a toolchain, create a Taskfile, install tools, or migrate existing configuration. Existing client configuration is always preserved, including with `--force`; that flag replaces generated documents and adapters, first copying each file that differs from its template to `<name>.ateam-backup-<YYYYMMDD-HHMMSS>`; missing files are added and ignore entries are appended. |
| Hooks, modes, pickup/handoff, forge state, board | Operate on repository/session metadata rather than a language compiler. This is architectural portability, not evidence of complete support for every project or agent version. |
| OpenSpec tracks (`spec-queue`, `spec-check`) | Language-independent workflow files under `openspec/`. Non-trivial changes declare `quick` (`proposal.md` + `tasks.md`, no `design.md`) or `design` (adds `design.md` via `/design` and `.agents/contracts/architect.md` when a Requirement, cross-capability change, adopter surface, boot/durability path, or gate file is in scope), gated on `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` in `proposal.md` (bound to the digest of `proposal.md`, `design.md` and the change's `specs/*/spec.md` deltas; `spec-check` fails once it is stale) and Task 1's `Hold: OPEN-Q proposal awaits owner approval`. `ateam state spec-check` enforces task-scoped `Hold:` placement in Go, warns without failing past 60 lines (`proposal.md`) or 120 lines (`design.md`), and runs `openspec validate --all --strict --no-interactive` when `node_modules/.bin/openspec` or `openspec` on `PATH` exists (printing a skip notice otherwise). `ateam init` writes `openspec/config.yaml` as `schema: spec-driven` plus the `rules: design:` that `.agents/skills/design/SKILL.md` also carries, so `openspec instructions design` shows them; an existing `openspec/config.yaml` is left untouched. Triggers are reviewed by humans/agents, not diff-parsed, and `ateam review gate` prints a non-blocking note when a code PR's OpenSpec change lacks `Approved-by:`. |
| `ateam test-spec` | Validates attached `// spec:` references on Go Test/Fuzz/executable Example, Vitest, Playwright, and Rust (`#[test]`-style attribute) declarations against exact OpenSpec requirement headings. This is syntactic attribution, not semantic coverage. A brownfield repository starts with `--base <ref>`, which gates only tests changed since `<ref>` ([brownfield guide](brownfield.md#5-gate-new-tests-first)). Other test frameworks/languages need project-owned enforcement; initialization does not create a Taskfile gate. See [the protocol](../.agents/protocol.md#test-to-spec-attribution). |
| `ateam review` | Optional project-approved model comparisons and independent review evidence. Requires explicit policy. `setup`, `route`, `check` and `compare` launch no models; `ateam review request` starts a reviewer only under `review_launch: agent` with a host manifest ([review launch hosts](hosts.md#optional-review-launch-hosts)). Enforces no runtime sandbox and installs no branch protection. See [model review](model-review.md). |
| `ateam mutate` | Requires a non-test `.go` target, an external mutant copy, and a working Go test environment. Rejects other source extensions before starting tests. Rust adopters run `cargo-mutants` instead ([Rust repositories](#rust-repositories)); Java adopters run PIT ([Java repositories](#java-repositories)); JavaScript, TypeScript and Svelte adopters follow the copy-and-checksum recipe ([JavaScript, TypeScript and Svelte repositories](#javascript-typescript-and-svelte-repositories)); there is no Python recipe. |
| `ateam state debt` | Scans only `.go`, `.ts`, `.js`, `.svelte`, `.sh`, `.yml`, `.yaml`, `.rs`, `.py`, `.java`. Skips `_test.go` and `.test.ts`, plus any directory with one of these names at any depth: `.git`, `.ateam`, `.agents`, `.claude`, `.codex`, `.gemini`, `.worktrees`, `.enjoy-logs`, `.svelte-kit`, `node_modules`, `dist`, `coverage`, `playwright-report`, `test-results`, `openspec`, `testdata`, `target`, `.venv`, and `__pycache__`; a `build` directory beside a Gradle build or settings script, any `.gradle` directory, and each path the root `.gitmodules` lists that holds a `.git` entry (a checked-out submodule) are skipped too; `vendor`, `build`, `bin`, `docs`, and `benchmarks` are skipped only at the repository root, so `internal/build/` and a Rust `src/bin/` are scanned. Lines of any length are read. Extensionless `Dockerfile` and `.toml` (`Cargo.toml`) are not scanned by decision (#383): keep build-file shortcuts in a scanned script or source file. JSX and TSX files are skipped, not diagnosed as unsupported. |
| Shortcut syntax | A line must begin with optional whitespace followed by `//`, `///`, `//!` (optionally followed by a nested `//`), `#`, or `--`, then `shortcut:`. The first comma outside `()` and `[]` separates the limit from its revisit trigger; when no comma is outside brackets (for example `a (b, c)` or an unclosed `(`), the first comma does. This is a text scan, not a language parser; trailing code comments and HTML comments are not recognized. |
| `ateam task` / `ateam_task` | Requires a project-owned `Taskfile.yml` and the Task executable to run targets. Target discovery asks `task --list-all --json`, so Task v3 `includes:` targets are listed and accepted (#206); when the Task executable is absent or fails, it falls back to two-space-indented top-level tasks in the root `Taskfile.yml`. Missing Taskfiles or unknown targets produce errors. |
| `ateam doctor` | Checks local file/configuration parity, schema budget, and measured hook latency (warns above the 10ms target, fails `--check` above 100ms; best of three warm runs). Plain `ateam doctor` prints the report and exits 0; only `ateam doctor --check` exits 1 on a violation, so a script or CI job that gates on doctor passes `--check` (#468). `AGENTS.md` and `.agents/rules-index.md` must agree with each other on numbered rule sections and table rows, and `.agents/protocol.md` must keep the phrases the harness depends on, but the rules themselves are yours (#158). Only the nine canonical skills (`pickup`, `handoff`, `preflight`, `ponytail`, `review-pr`, `design`, `coordinate`, `prepare`, `cleanup`) get strict checks; other skills are listed as `adopter_skills` and adapter aliases as `skill_aliases` (#159). It warns about completed but unarchived OpenSpec changes, duplicate `ateam serve` processes, and a running `ateam mcp` process that serves this repository and is older than the build it is compared with (`HEAD` in the ateam checkout, the on-disk `bin/ateam` elsewhere); processes serving other repositories are listed but not warned about, and the binary-versus-`HEAD` provenance check applies only in the ateam checkout (#150, #151). It fails `--check` when the root `Taskfile.yml` is missing or has no `verify` task, found the way `ateam task` lists targets (a `verify` alias does not count), because the shipped skills and protocol run `task verify` (#415). It warns, never fails, when `.agents/review-policy.json` ranks a model differently from ateam's built-in reference table or lacks one of its entries, and when a Claude, Codex or Gemini settings file or agent frontmatter names a model no tier ranks; `--models` also asks each provider with a key in the environment (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GEMINI_API_KEY` or `GOOGLE_API_KEY`) which models it serves, caching the IDs in `.ateam/models.json` for 24 hours, and reads the model lines on the last 20 merged pull requests (#505). It warns, never fails, when a `.agents/hosts/` manifest lacks a fix a release required ([review launch hosts](hosts.md#optional-review-launch-hosts), #536). Plain `ateam doctor` makes no network call. Does not validate your language toolchain, task coverage, or actual live-agent integration. |

Sources: [scanner](../internal/state/shortcut.go), [initialization](../internal/bootstrap/bootstrap.go), [task runner](../internal/taskrunner/taskrunner.go), [mutation runner](../internal/mutate/mutate.go), and [CLI](../cmd/ateam/main.go).

## Rust repositories

What a Cargo repository gets, as of v0.4.4. Owner rulings are on #385 and #386; the first adopter was a Cargo workspace with one crate excluded from it.

**Works unchanged.** Hooks, MCP, modes, pickup/handoff, forge state and the merge gate, OpenSpec tracks, and `ateam doctor` read repository and session metadata, not a compiler.

**Rust-aware.** `ateam state debt` scans `.rs`, including `src/bin/`, and skips `target/` at any depth (the full skip list is in the row above). `ateam test-spec` gates every function whose outer attribute path ends in `test` (`#[test]`, `#[tokio::test]`, `#[async_std::test]`), found by path whether or not its crate is a workspace member, with no Rust toolchain; macro-generated tests fail closed ([protocol](../.agents/protocol.md#test-to-spec-attribution)).

**Mutation evidence: `cargo-mutants`.** `ateam mutate` stays Go-only. Install `cargo-mutants` yourself and run it on the code a test covers, for example `cargo mutants --file src/frame.rs`. It mutates a copy of the tree, so the working tree stays untouched, and writes each outcome under `mutants.out/` (gitignore it). Report its outcomes in ateam's vocabulary:

| `cargo-mutants` | Report as |
| --- | --- |
| `caught` | `detection` |
| `missed` | `survivor` |
| `unviable` (does not build) | `invalid` |
| `timeout`, or the unmutated baseline fails | `inconclusive` |

A repository that builds only in Docker runs `cargo mutants` inside its build container; that is a documented limit, not a blocker.

**Worktrees and excluded crates.** The Claim rule puts worktrees under `.worktrees/` inside the repository. A crate listed in the root manifest's `exclude` then fails with "current package believes it's in a workspace when it's not": cargo skips the worktree's root manifest and walks up to the main checkout's. Add an empty `[workspace]` table to the excluded crate's `Cargo.toml`; member crates are unaffected. An excluded crate also keeps its own `Cargo.lock`; commit it, or `task verify` leaves the tree dirty.

**A `task verify` that passed:**

```yaml
verify:
  cmds:
    - cargo clippy --workspace -- -D warnings
    - cargo test --workspace
    - cargo check -p firmware-core --target thumbv7em-none-eabihf   # no_std crates on the embedded target
    - cargo check --manifest-path boards/pilot/Cargo.toml --features board-a   # excluded crate, per board feature
    - ateam state spec-check
    - ateam test-spec
    - ateam doctor --check
```

Docker-only: replace the `cargo` lines with `docker build --target test .` (a stage that runs clippy and tests) plus the container smoke tests, and keep the three `ateam` lines on the host.

**Generated instructions.** `ateam init` writes the same text for every language; tool names in it are labelled examples (Go: `gofmt`, `go vet`, `revive`, `testing.F`; Rust: `rustfmt`, `clippy`, `proptest`, `cargo-mutants`). Replace `.agents/rules-index.md` whole with your own rows, as the [brownfield guide](brownfield.md) describes. ateam ships no Rust developer or reviewer contract: add one as an [existing specialist contract](brownfield.md#existing-specialist-contracts) (for example `.agents/contracts/rust-reviewer.md`) that opens by pointing at the base contract.

## Java repositories

What a Gradle or Maven repository gets (#1). The first target is OpenSensorHub driver work; see *OpenSensorHub profile*
below.

**Works unchanged.** Hooks, MCP, modes, pickup/handoff, forge state and the merge gate, OpenSpec tracks, and
`ateam doctor` read repository and session metadata, not a compiler.

**Java-aware.** `ateam state debt` scans `.java`. It skips a `build` directory beside a Gradle build or settings
script, any `.gradle` directory, a `target` directory, and every path the root `.gitmodules` lists that is a checked-out
submodule (holds a `.git` entry; a listed ordinary folder is scanned). `ateam test-spec`
gates every method whose annotation stack holds `@Test`, `@ParameterizedTest`, `@RepeatedTest`, `@TestFactory` or
`@TestTemplate`, matched by the last name segment, so `@org.junit.Test` counts. Javadoc and other annotations may sit
between the `// spec:` line and the method. It needs no JDK, and it skips the same build output and submodules,
including a Maven `target` beside `pom.xml`. Two forms are not found: a test marked only by your own annotation that is
meta-annotated with `@Test`, and a JUnit 3 `testX()` method. Cite a plain `@Test` wrapper instead. An unterminated
comment, string, character literal or text block fails closed ([protocol](../.agents/protocol.md#test-to-spec-attribution)).
Unicode escapes such as `\u000a` inside comments are not decoded.

**Mutation evidence: PIT.** `ateam mutate` stays Go-only. PIT mutates bytecode in memory, so the working tree stays
untouched. With Gradle, add the `info.solidsoft.pitest` plugin (checked: 1.19.0, PIT 1.30.2) and run `./gradlew
pitest`. With Maven, run `mvn org.pitest:pitest-maven:mutationCoverage`. JUnit 4 works out of the box; JUnit 5 also
needs `pitest-junit5-plugin` (checked: 1.2.3). Limit the run to the code a test covers with `targetClasses`, and read
the outcomes from `build/reports/pitest/` (Maven: `target/pit-reports/`). Report them in ateam's vocabulary:

| PIT | Report as |
| --- | --- |
| `KILLED` | `detection` |
| `SURVIVED`, `NO_COVERAGE` | `survivor` |
| `NON_VIABLE` | `invalid` |
| `TIMED_OUT`, `MEMORY_ERROR`, `RUN_ERROR` | `inconclusive` |

**Worktrees and submodules.** Each git worktree has its own submodule checkouts. After the Claim step's `git worktree
add`, run `git submodule update --init` in the new worktree before the first build. A composite build
(`includeBuild 'include/osh-core'`) otherwise fails to find the included project.

**A `task verify` for Gradle:**

```yaml
verify:
  cmds:
    - git submodule update --init
    - ./gradlew build          # compiles, runs JUnit, and runs check tasks such as Spotless or Checkstyle
    - ateam state spec-check
    - ateam test-spec
    - ateam doctor --check
```

For Maven, replace the two Gradle lines with `mvn -B verify`. Record the exit status of the build command itself.
Piping it through `| tail` reports the exit status of `tail`, so a failing build reads as passing.

**Generated instructions.** `ateam init` writes the same text for every language; tool names in it are labelled
examples (Java: `./gradlew check`, `mvn verify`, PIT). Language-server and output-compression options for Java
(`jdtls-lsp`, rtk's `gradlew` and `mvn` filters) are in the [context tooling guide](context-tooling.md).

**OpenSensorHub profile.** A repository that builds OpenSensorHub drivers or nodes can add `"profiles": ["osh"]` to
`.agents/ateam.json`. `ateam init` then writes three skills, `osh-driver`, `osh-node` and `osh-consys`, with their
adapters, and `ateam doctor --check` checks them. Dropping the profile later leaves them in place, and doctor then fails naming
each one until you delete it or name the profile again. They pin `osh-core` to tag `v2.0.5` (Java 17, Gradle 8.10.2,
JUnit 4.13).

## JavaScript, TypeScript and Svelte repositories

What an npm project gets, plain JavaScript, TypeScript or SvelteKit. Owner rulings are in the #349 design (D1, D2, D7, D8).

**Claimed setup.** npm, npm workspaces included, on Node 22 or 24. pnpm, Yarn (any linker), Bun and Deno are not claimed: they may work, but nothing here proves them. Other Node versions are not refused; 22 and 24 are the ones run.

**Works unchanged.** Hooks, MCP, modes, pickup/handoff, forge state and the merge gate, OpenSpec tracks, and `ateam doctor` read repository and session metadata. The hooks are Go and need no Node.

**JS-aware.** `ateam state debt` scans `.ts`, `.js` and `.svelte` (limits in the table above). `ateam test-spec` gates Vitest tests and parses them with the project's own TypeScript, so a plain JavaScript project adds `typescript` as a dev dependency and runs `npm ci` before the check ([command dependencies](#command-dependencies)).

**Adopting into an existing project.** `ateam init` writes no Taskfile and leaves `package.json`, the lockfile and your existing scripts and configuration as they are; without `--force` it also leaves existing instruction files alone, and it appends only the missing entries to `.gitignore`. Merge ateam's instructions into yours as the [brownfield guide](brownfield.md) describes, and add a `Taskfile.yml` beside your scripts rather than moving them into it.

**A `task verify` that passed** in a plain JavaScript, a TypeScript and a SvelteKit project on Node 22 and 24. Each step calls a script the project already has; `--if-present` skips one it lacks:

```yaml
version: '3'
tasks:
  verify:
    cmds:
      - npm run lint --if-present
      - npm run check --if-present   # svelte-check, or tsc --noEmit
      - npm test
      - npm run build --if-present
      # - npm run test:e2e           # browser tests, if the project has them
      - ateam state spec-check
      - ateam test-spec
      - ateam doctor --check
```

**Mutation evidence: copy, check, test, restore.** `ateam mutate` stays Go-only. For a `.js`, `.ts` or `.svelte` file, use the protocol's non-Go procedure, run from the package directory:

1. `cp src/lib/modal.ts "${TMPDIR:-/tmp}/modal.ts.bak" && shasum -a 256 src/lib/modal.ts`
2. Baseline: `npm run check` and `npx vitest run src/lib/modal.test.ts` both exit 0. If either fails, the outcome is `inconclusive`: do not mutate.
3. Write the wrong behaviour into the file, one change, and state the assertion that should catch it.
4. `npm run check`. If it fails, the outcome is `invalid`: skip step 5 and go to step 6. Vitest strips types without checking them, so a mutant that only breaks the types can still fail a test, and that failure is not a detection. A build failure is `invalid` too.
5. `npx vitest run src/lib/modal.test.ts`. The named assertion fails: `detection`. Every test passes: `survivor`. The file fails to load or no test reaches the change: `invalid`. A timeout or an unrelated failure: `inconclusive`.
6. Always, whatever the outcome: `cp "${TMPDIR:-/tmp}/modal.ts.bak" src/lib/modal.ts`, check that `shasum -a 256 src/lib/modal.ts` prints the step 1 value, and rerun step 2: both commands exit 0. A different checksum or a failing rerun means the file is not restored: copy the backup again before doing anything else, and report the run `inconclusive`.

Never undo a mutant with `git checkout`, `git restore`, `git stash` or `git reset`. Worked runs on ATeam's own `ui/` (Node 22.23.2): `el.dataset.focusKey === key` turned to `!==` in `modal.ts` failed `focuses the keyed replacement…` (`detection`); `{:else if status === 'unavailable'}` turned to `'unconfigured'` in `ModelRoutingPanel.svelte` failed `treats absent metadata as unavailable…` through `svelte/server` rendering (`detection`); `returnFocus(opener, 42)` failed `npm run check` with "Argument of type 'number' is not assignable", so it is `invalid`, although Vitest alone failed the same test.

**StrykerJS.** Teams that already run StrykerJS report its mutant states ([Stryker's definitions](https://stryker-mutator.io/docs/mutation-testing-elements/mutant-states-and-metrics/), read 2026-12-08) in ateam's vocabulary:

| StrykerJS | Report as |
| --- | --- |
| Killed | `detection` |
| Survived | `survivor` |
| No coverage, Compile error, Runtime error | `invalid` |
| Timeout | `inconclusive` (Stryker counts it as detected; ateam does not) |
| Pending, Ignored | no outcome: the mutant was not run |

Stryker lists Svelte among its supported frameworks; ateam has not run it on `.svelte` files and does not claim it.

**What is proved, and how.** ATeam commits four example projects under `testdata/adoption/` (#354) and runs them in CI's `Adoption` job, which `Required` needs, on Node 22 and then 24. Each is copied to a temporary git repository with no remote and an environment holding no forge token, `GITEA_URL` or `~/.npmrc`; its `*.fixture` test files are renamed into place; then `npm ci`, `ateam init` and the project's own `task verify` (the recipe above) must pass, and three deliberate faults must each fail with their own message: a test's citation removed (`missing spec citation`), a citation to a missing Requirement (`requirement resolves 0 times`), and the covered behaviour broken (the named test fails). `CI`'s `Verify` job also runs ATeam's own board browser journeys in Chromium.

| Example | Layout | What it adds | GitHub, Node 22 and 24 | Gitea, Node 22 and 24 |
| --- | --- | --- | --- | --- |
| `js-root` | one package at the repository root | plain JavaScript, Vitest, `typescript` only for the checker | proved: `Adoption` on every PR run, first at PR #734 | proved once, locally (below) |
| `ts-workspace` | npm workspaces; `packages/core` uses the root's `typescript` 5, `packages/legacy` installs its own `typescript` 4 | `tsc --noEmit` per member; the run asserts `legacy` resolves its own copy | proved: `Adoption` on every PR run, first at PR #734 | proved once, locally (below) |
| `sveltekit` | one package in `app/`, no root `package.json` | `svelte-check`, Vitest with `svelte/server`, a Playwright journey against `vite preview`; the broken behaviour is caught only by the browser | proved: `Adoption` on every PR run, first at PR #734 | proved once, locally (below) |
| `brownfield` | an existing project with its own `AGENTS.md`, lint script, lockfile and `Taskfile.yml` | SHA-256 of those files and `package.json` match before and after `ateam init` (no `--force`); `ateam doctor --check` then names the unmerged `AGENTS.md` sections; its `verify` runs `ateam test-spec --base main`, so its old uncited test passes while the three faults on a cited test, and a new uncited test, fail | proved: `Adoption` on every PR run, first at PR #734 | proved once, locally (below) |

The Gitea column was run once, not continuously: ATeam's own CI runs on GitHub. On a throwaway local Gitea 28.4.0 with act_runner v0.6.1 (job image `ghcr.io/catthehacker/ubuntu:act-24.04`, running as root), `Adoption` passed all four on Node 22.23.5 and 24.23.0 at 8d55e99, a WIP pull request skipped every job under its `(draft, skipped)` name, and the board journeys passed in `Verify`. Gitea 28.4 evaluates `join(needs.*.result, ' ')` empty, so `Required` reads each needed job by name (`verify=${{ needs.verify.result }} adoption=${{ needs.adoption.result }}`; copy that step if your workflow predates it); on the same Gitea it failed when either job failed (#735). With the runner fixes for `task verify`, where `GITHUB_API_URL` points at Gitea and the job runs as root (#736), a push run of the whole workflow at 61e6232 passed `Verify`, `Adoption` (Node 22.23.5 and 24.23.0) and `Required`. `Merge check` and `Gate files` were not run on a Gitea pull request there, so the Gitea merge gate as a whole is still unproved.

Run them locally with `task adoption:check` (all four) or `task adoption:check -- sveltekit`; it needs Node, npm, Task, Git and network access for `npm ci`, and the `sveltekit` example downloads Chromium on first use. A failure prints the step and the last lines of its log and keeps the temporary repository; set `ADOPTION_KEEP_DIR` to copy it, without `node_modules`, somewhere you choose (CI uploads it as the `adoption-fixtures` artifact, and a failed board journey as `playwright-board`). The job's 30-minute timeout and Playwright's own timeouts bound a hang.

**Troubleshooting.**

- `typescript is not installed for <file>: run npm ci in <dir>`: `ateam test-spec` parses tests with the project's own TypeScript; install in the folder it names.
- Chromium fails to start on Linux with a missing shared library: run `npx playwright install --with-deps chromium`, which installs its system packages (root or sudo needed).
- Yarn Plug'n'Play has no `node_modules`, so the checker cannot find TypeScript; it is not claimed.

**Not claimed.** pnpm, Yarn, Bun and Deno; Node versions other than 22 and 24; Firefox and WebKit; Playwright component testing; StrykerJS on `.svelte` files.

## ateam and skill packs

A skill pack describes how one agent works on a task: the skills, prompts and checklists it loads and follows. ateam ships skills too (`.agents/skills/`), but its other layer enforces what holds in the repository whichever agent ran. The difference shows in one question: what happens when the agent ignores the rule?

| Rule | When the agent ignores it, with instructions alone | When the agent ignores it, in an ateam repository | Enforced by |
| --- | --- | --- | --- |
| Run the project's checks | The change can merge unchecked | The pull request cannot merge until `Required` passes | `task verify` in a CI job that the `main` ruleset (GitHub) or branch protection (Gitea) requires |
| Get an independent review | Self-review, or none, can pass | A code pull request cannot merge: `Merge check` stays absent or fails without `implemented-by:`, `reviewed-by:` and an approving record from a reviewer not weaker by model tier, then effort band, current under the forge's freshness rules (on GitHub, only documents-only commits and `main` merges touching none of the pull request's code files may follow it; on Gitea, no commit). A documents-only pull request passes without a record ([protocol § 4](../.agents/protocol.md#4-configured-model-routing--independent-review), [reviewer contract § Record](../.agents/contracts/reviewer.md#record)) | `ateam review gate` ([the merge gate](#the-merge-gate-on-github-and-gitea)) as a required check |
| Keep the approved proposal current | The proposal can change after approval | `Approved-by:` no longer matches the digest, so the check fails | `ateam state spec-check` in `task verify` |
| Cite a spec from every test | Tests can drift from the specs | A missing, malformed or dangling citation fails | `ateam test-spec` in `task verify` |
| Keep every agent's setup in step | One agent's adapters or hooks drift | `ateam doctor --check` fails | `ateam doctor --check` in a required CI job |
| Ask the owner before changing a gate file | The gate can be weakened in the same pull request | `Gate files` fails until the owner's approval names the head | `scripts/gate-files.sh` as a required check; ateam's own, not installed by `ateam init` |

Some rules stay instructions in ateam too: the decision ladder, a read-only reviewer, and working in your own worktree. Hooks inject the ladder and pickup state at session start but never block a tool ([how the harness runs](hook-flow.md#automatic-work-versus-explicit-work)); review, and the host's permissions ([what the host governs](#what-the-host-governs)), are the control there.

The two compose. A skill pack can be used inside an ateam repository: `ateam doctor` lists its skills as `adopter_skills` beside the canonical ones, and the hooks, `task verify` and the merge check still apply to whatever it produces. The checks hold only once they are wired: `ateam init` installs no CI workflow or ruleset, so until your CI runs `task verify` and `ateam review gate` as required checks, ateam is instructions too.

## What the host governs

ATeam does not govern what data leaves the machine, who can see the result, which tools a session may run, or what a session may spend. The host runtime (Claude Code, Codex CLI, Gemini CLI, Antigravity, or a wrapper such as Enjoy, herdr or T3 Code) owns these, and ateam cannot see the host's settings. Decide each one before work starts:

| Concern | What ateam does | Where to set it |
| --- | --- | --- |
| Egress | ATeam's own network calls go to the forge (sync, pickup, handoff comments, commit statuses, the merge gate). The agent's prompts, file contents and command output go to its model provider through the host. | The host's provider and telemetry settings, and your account or organization agreement with the model provider |
| Audience | Handoff comments, review records and commit statuses are written to the PR. On a public repository anyone can read them, and the PR body, branch names and commits too. | The repository's visibility on the forge. Keep private data out of a public repository's PRs |
| Effectful tools | Hooks run `ateam hook` and never block or grant a tool. The reviewer contract asks for a read-only review, but nothing in ateam enforces it. | The host's permission and sandbox settings, for example `permissions` in `.claude/settings.json` and `sandbox_mode` and `approval_policy` in `.codex/config.toml`, for both the implementing and the reviewing session |
| Spend | No bound. ateam sets no budget and records no tokens or cost; its engagement cost-accounting record is version-controlled timing and identity events only (turn boundaries, approvals, handoffs) in the project repository's `metrics/` directory — per-session files carrying no prompt text, committed by the project's normal workflow and readable by collection agents from the repo alone. The record turns off with `"metrics_off": true` in `.ateam/state.json` and rolls up with `ateam stats`. The record describes work; it is not evidence about harness effects. | The model provider's spend limits, or the host's own limit if it has one |

## Hooks outside the project settings

A project that pins its client settings file (for example a review manifest that hashes `.claude/settings.json`) can register ateam's hooks elsewhere and set `ATEAM_HOOK_SCOPE=user` in the environment that runs `ateam doctor`. `ateam hook` itself reads no settings file. With the knob set, a client whose project hook file lacks the hooks passes when one of its local or user-scope files carries them all (`.claude/settings.local.json` is project-local and untracked, not user scope):

| Client | Project file | Local and user-scope files doctor reads, in order |
| --- | --- | --- |
| Claude Code | `.claude/settings.json` | `.claude/settings.local.json`, `~/.claude/settings.json` |
| Codex CLI | `.codex/hooks.json` | `~/.codex/hooks.json` |
| Gemini CLI | `.gemini/settings.json` | `~/.gemini/settings.json` |
| Antigravity | `.agents/hooks.json` | none; doctor reports that `agy` has no user-scope hooks doctor reads |

The file must be valid JSON and carry every required `ateam hook --event <event>` command and the client's `--agent`, the same checks as the project file. Hooks split across files fail: each file is checked on its own, so a partial or malformed file never passes. Doctor's JSON names the file that satisfied each client under `hook_sources`. Unset, doctor reads only the project files, as before; any other value is a violation. `~` is the home directory from `os.UserHomeDir` (`$HOME` on Unix), and Codex's `$CODEX_HOME` is not read. Gemini's context file (the nested `context.fileName`; Gemini CLI ignores the top-level `contextFileName`) must be `AGENTS.md`: the project file's value wins when it sets one, as Gemini gives project settings precedence; only when it sets none and the knob is set does `~/.gemini/settings.json` decide, and the violation names the file whose value was checked. Doctor checks files, not whether the client loads them, with one exception. Codex runs project hooks only after you run `codex` in the checkout and approve them, and it records that approval per absolute `.codex/hooks.json` path in `$CODEX_HOME/config.toml` (`~/.codex/config.toml` when `CODEX_HOME` is unset). Codex 0.172.0 keys a linked git worktree to its main checkout's path, so approving the hooks once in the main checkout covers its worktrees (#529); each separate clone needs its own approval. Doctor reports `codex_hook_trust` (`trusted`, `untrusted`, or `not checked: <reason>`) and warns, without failing `--check`, when an event lacks an approval for this checkout or, in a linked worktree, for its main checkout. It checks only that an approval exists, not its hash, so an approval that an edit to the hooks revoked still reads `trusted`. `ateam review request` asks codex itself instead (below), so the two can disagree; the launch refusal then quotes codex's reason.

## Command dependencies

A single compiled executable does not mean every command works without external tools.

| Operation | Requirements |
| --- | --- |
| Install a release | Go only: `go install github.com/c360studio/ateam/cmd/ateam@<tag>` (no Node or Task). The board UI is not embedded in a module install. |
| Build ATeam from source | Go at the version in `go.mod` (currently 1.26.4), Node/npm for the embedded UI, and Task if following the Taskfile build path. Install UI dependencies first with `npm ci` in `ui/`. |
| Run hooks | The `ateam` executable the hook command names (a bare `ateam`, as `init` writes it, resolves on the agent's PATH), readable repository files, and writable local state for events that save it. No subprocesses or network calls in the hook handler. |
| Inspect live Git/worktree state | Git and a repository. Some hook paths read Git metadata directly; full reconciliation invokes Git. |
| Execute project tasks | Task plus the tools used by those tasks. Go is not required merely because a project task runs a Python or JavaScript test command. |
| Test-to-spec attribution | Go and Rust scanning use the compiled binary (Rust needs no toolchain; macro-generated, `rstest` and `test_case` tests are unsupported); Vitest and Playwright scanning also needs Node and TypeScript in `node_modules/typescript` at or above each test file's directory, within the repository (npm only is claimed). Supported test filenames, the one-hop fixtures rule and wrapper limitations are in [the test attribution reference](test-attribution.md). |
| Go mutation checks | Go toolchain and a usable build cache. `ateam mutate` spawns `go test`; offline means no model API calls, not that a toolchain can be absent. |
| Forge state/issue operations | Network access and suitable authentication; GitHub state operations use `gh`, while Gitea state operations use its REST API v1 with `GITEA_TOKEN`. Local-only work does not require forge access. |
| Review setup / route | Local files and the compiled binary; no network or model launch. The owner supplies approved model identities and comparisons. |
| Review evidence check | Git, a clean checkout matching the live PR head and containing the current default-branch base, plus network access to the forge API. GitHub accepts `GH_TOKEN`, then `GITHUB_TOKEN`, with optional `gh auth token --hostname github.com` fallback only for the default GitHub API. Gitea accepts `GITEA_TOKEN`, then `ATEAM_GITEA_TOKEN`; it does not use `tea` for review evidence. On either forge `ATEAM_TOKEN_READ` (else `ATEAM_TOKEN_WRITE`) is used first; forge writes (PR handoff comments, label bootstrap) use `ATEAM_TOKEN_WRITE` (else `ATEAM_TOKEN_READ`), and `ateam doctor` warns while one token serves both roles. Public readable evidence may work without authentication. |
| Serve the board | The compiled binary with embedded UI assets; Node is a build dependency, not a requirement to serve those assets. |
| herdr app (optional) | The herdr app (herdr-core, `hc`; checked with 0.1.23). Without it nothing changes: every herdr app behavior is gated on `HC_TERMINAL_ID`. |
| herdr CLI (optional) | The herdr terminal multiplexer (`herdr`, 0.9.5), for machines the app does not run on, such as Intel Macs. Install it from herdr, not a package manager: the release binary from github.com/herdrdev/herdr/releases or `herdr.dev/install.sh`. Without it nothing changes: every herdr CLI behavior is gated on `HERDR_ENV=1` with `HERDR_PANE_ID`. |

## Context and token tooling

`ateam init` pins MCP tool search on in the generated `.claude/settings.json`. Language-server plugins, Code Mode,
rtk and Context7 are opt-ins for each person or project, and some reviewed settings are not adopted. The
[context tooling guide](context-tooling.md) says where each one lives and why.

## Pinning a release per repository

The [README](../README.md#install-a-release-adopters) installs one `ateam` per machine. This section is for a repository that must run a specific release.

`go install` writes to `$(go env GOBIN)`, else `$(go env GOPATH)/bin`, which holds one `ateam`. When two repositories on one machine pin different releases, whichever installed last wins. Give each repository its own directory instead, for example a gitignored `.tools/bin`:

```bash
GOBIN="$PWD/.tools/bin" go install github.com/c360studio/ateam/cmd/ateam@v0.4.7
```

Hooks run the command written in the hook config, and `ateam init` writes a bare `ateam`, which resolves on the agent's `PATH`, not to the repository's pin. To run the pinned binary, change the hook commands to its path, for example `"$CLAUDE_PROJECT_DIR"/.tools/bin/ateam hook --event … --agent claude` in `.claude/settings.json`; `ateam doctor` accepts any hook command whose program ends in `/ateam`. In a linked worktree, `$CLAUDE_PROJECT_DIR` is that worktree, whose `.tools/bin` is empty unless you install there too. Either install into each worktree, or commit a small wrapper such as `scripts/ateam` that execs the main checkout's `.tools/bin/ateam` (found from the worktree's `.git` file, without forking `git`, to keep within the hook budget), and name the wrapper in the hook commands.

A program path with a slash, such as `scripts/ateam`, resolves against the hook's or MCP server's working directory, not `PATH`, so it exits 127 in a session started below the checkout root (for example in `ui/`). `ateam doctor` warns (without failing `--check`) when a hook command or an `ateam` MCP registration without `cwd` uses such a relative path (#378). No host was found to hand hooks the repository root (#339):

| Host | Hook working directory and variable | Wiring |
| --- | --- | --- |
| Claude Code | `$CLAUDE_PROJECT_DIR`, documented as the directory the session started in; not run live | `"$CLAUDE_PROJECT_DIR"/scripts/ateam hook …`; start the session at the checkout or worktree root |
| Gemini CLI 0.43 | Hooks run in the session's working directory, and `$GEMINI_PROJECT_DIR` (also exported as `$CLAUDE_PROJECT_DIR`) is that same directory (read from its source, not run live) | `"$GEMINI_PROJECT_DIR"/scripts/ateam hook …`; start the session at the root |
| Codex CLI | Unverified | Start the session at the root |
| Antigravity (`agy`) | Unverified | Start the session at the root |

The MCP server has the same constraint: it takes its repository from its working directory ([MCP guide](mcp.md)). A command that finds the root itself, such as `sh -c 'exec "$(git rev-parse --show-toplevel)/scripts/ateam" "$@"' ateam hook …`, works from any directory, but it forks `git` on every event: about 11 ms measured here, past the hook's 10 ms budget. A bare `ateam` on `PATH` works from any directory but runs the `PATH` binary, not the pin.

Declare the pin as `ateam_version` in [`.agents/ateam.json`](#team-settings), for example `{"version":1,"ateam_version":"v0.4.7"}`. The version then has one source, and both a Taskfile and CI can read it before ateam is installed: `ATEAM_VERSION: {sh: jq -r .ateam_version .agents/ateam.json}` in a Taskfile, or `go install github.com/c360studio/ateam/cmd/ateam@$(jq -r .ateam_version .agents/ateam.json)` in CI. The older one-line `.agents/ateam-version` file is deprecated and will be dropped in a later release. Until then it is read when the key is absent, and when both declare a pin and they differ, the key wins and doctor warns. With a pin declared, `ateam doctor` reports `pin` and fails when the running binary, or the `hook_binary` the Claude hook command resolves to, is not exactly that release, so a `v0.4.7-8-g<sha>` source build fails a `v0.4.7` pin. A hook binary that does not resolve, as on a CI runner, is reported without failing. Doctor reads only the Claude hook command, so check Codex and Gemini hooks name the same binary. Without a pin, nothing changes; in the ateam checkout itself the pin is ignored, because doctor compares the build with `HEAD` there.

## Forge tokens

Forge reads (board, sync, pickup, review evidence, the merge check) and writes (PR handoff comments, commit statuses, label bootstrap) can use separate tokens: `ATEAM_TOKEN_READ` for reads and `ATEAM_TOKEN_WRITE` for writes. Either one alone serves both roles. When neither is set, `ateam doctor` warns that reads and writes share one token, in CI too; the warning is intended and does not fail `--check`. The merge check treats the variables differently on each forge:

- **Gitea:** `ateam review gate` and `ateam review check` resolve `ATEAM_TOKEN_READ`, then `ATEAM_TOKEN_WRITE`, then `GITEA_TOKEN`, then `ATEAM_GITEA_TOKEN`.
- **GitHub:** the merge check ignores the role variables and uses `gh`'s own resolution (`GH_TOKEN`, `GITHUB_TOKEN`, then `gh auth`). `ateam review check` does honor them first.

CI sets neither role variable, so both gates run on the job token. A role token with less access makes the check fail rather than pass.

## The merge gate on GitHub and Gitea

Call the released binary from your own CI or `task verify`; do not copy ateam's workflows or `Taskfile.yml`. `ateam review gate [PR]` exits 0 on pass, 1 on a failed rule, and 2 when a read was unavailable (`scripts/merge-check.sh` is only a wrapper around it). It checks that main requires a status check with the up-to-date rule, that a non-draft code PR carries `implemented-by:` and `reviewed-by:` with an approving record that is current under the forge's freshness rules ([reviewer contract § Record](../.agents/contracts/reviewer.md#record)), and that no `class:flake` issue is open.

| Behavior | GitHub | Gitea |
| --- | --- | --- |
| Required check | An active ruleset on `main` requires a status check named `Required` with `strict_required_status_checks_policy`. | Branch protection on `main` requires the context `CI / Required (pull_request)`: workflow name `CI`, job name `Required`. Renaming either breaks the gate. |
| More required checks | Set `ATEAM_REQUIRED_CHECKS` to a comma-separated list, for example `Required,Merge check`, and the gate requires every name; unset, it requires `Required` alone. | The same, with full contexts, for example `CI / Required (pull_request),Merge check / Merge check (pull_request)`; unset, `CI / Required (pull_request)` alone. |
| Gate files | ateam's own check: `ateam init` installs neither `scripts/gate-files.sh` nor `gate-files.yml`, and a repository without the script has no gate files (shipped protocol § 4). To add one, adapt the script's `gate` list to your own gate files and make `Gate files` a required check. ateam's `gate-files.yml` runs on `pull_request`, because GitHub's default event policy blocks `pull_request_target` in public repositories from 2026-12-02. A copy still on `pull_request_target` then ends in `startup_failure`, and every PR blocks on the required `Gate files` check until it is switched (#360). The script runs from the PR's tree, so a PR that edits the gate's own files is judged by its copy; review is the control. Deleting or renaming the job leaves the required check missing, so the PR stays blocked. The check reads the PR's state through the API. A PR that keeps a job under that name can still pass itself, by weakening the script or by skipping the job, which GitHub counts as passing. The `Merge check` job checks out and builds from the base commit, so the script, policy and `ateam` binary judging a PR never come from it. | The same workflow on `pull_request`. Branch protection requires the context `Gate files / Gate files (pull_request)`; one that still lists `(pull_request_target)` blocks every PR. |
| Merge check trigger | In a private or internal repository, run the merge-check workflow on `pull_request_target` with the same `types`, so the workflow comes from the base branch and a PR that edits it is not judged by its own copy. Keep the base-commit checkout and never check out or run the PR's code: the job runs with the base repository's token. The check run still lands on the PR head, so the awaiting probe, the ruleset and `gh run list --branch <head-branch>` behave as under `pull_request` (checked live on a private repository, #402). In a public repository keep `pull_request`, because of the event policy above (#360), and rely on `Gate files` and review. | `pull_request` only. `ateam review gate` refuses `pull_request_target` on Gitea, whose status contexts carry the event name. |
| Awaiting probe | A job that runs `ateam review gate --awaiting` reads the head's `Merge check` check runs, so its token needs `checks: read` beside `contents`, `issues` and `pull-requests: read`. Without it the probe errors and prints no `awaiting=` line, and the full check runs, so a code PR still waiting for its review shows a red `Merge check` instead of the skipped one (#370). A probe job written before v0.4.0 lacks it. | It reads the head's commit statuses, which the job token's `contents: read` covers; no extra permission. |
| Transport | Reads go through the `gh` CLI. | HTTPS only; plain HTTP is refused except on a loopback address. |
| Token in CI | Whatever `gh` finds (`GH_TOKEN` or `GITHUB_TOKEN`). | The Actions job token only, passed as `GITEA_TOKEN`. It cannot read the up-to-date setting, so the gate prints `strict=unverified` and a warning; a local run with an admin token checks it fully. |
| Draft pull requests | Every job is skipped on a draft and renamed off its required name, so a draft reports no result. `Gate files` still runs when a label is removed. | A `WIP:` title marks a draft. Jobs are skipped on it and renamed off their required names, so rerunning a WIP run cannot pass a required check; `edited` (leaving `WIP:`, or any other edit) starts a fresh run. Needs **Gitea 28.x**: older Gitea evaluates neither the job-name expression nor the compound `always()` on `Required`, so keep the pre-#257 workflows there. |

Local forge selection: an exported `GITEA_URL` takes priority over a github.com `origin` (unless `ATEAM_FORGE=github`), so unset it when working on a GitHub repository. Without it, the API URL comes from the `origin` host: an `ssh://` remote's port is dropped because it is the SSH port, and an `http(s)://` remote's port is kept. A forge serving HTTPS on a non-default port behind an SSH remote needs `GITEA_URL`. Forge transport errors print the full request URL, host included, so do not paste gate output from a private Gitea instance into a public place.

## Decision records and retention

Three decision classes are consequential in this repository. The forge history is their only record, and it is kept for the life of the repository. ATeam keeps no other copy. The `.ateam/` cache and handoff text are not records.

| Decision | Who decides | Record |
| --- | --- | --- |
| Merge | The squash auto-merge, after the required check and the merge gate pass | The merged PR with its `implemented-by:`, `reviewed-by:`, review record comment and check runs, and the squash commit on `main` |
| Gate-change approval | The owner, by a yes naming the PR and its head sha; the developer run that claimed the PR posts the record on it | The `gate-change-approved` label event and the `gate-change-approved: <sha>` PR comment ([protocol § 4](../.agents/protocol.md)) |
| Proposal approval | The owner | The `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` line in the change's `proposal.md` and the commit that removed its `OPEN-Q` hold, kept under `openspec/changes/archive/` |

A record disappears when someone deletes a PR comment, removes a label, deletes the repository, or rewrites `main`. Under a shared forge login the record names the login, not the person who acted. An adopting repository declares its own classes and retention. Copy this table only if the forge history really is its record.

## Informational commit statuses

`ateam state sync` (or the MCP `ateam_state` sync action) and a posting handoff (`ateam state handoff` without `--no-post`, or the MCP `ateam_state` handoff without `post: false`) set three commit statuses on the open PR head, so GitHub, Gitea, and any client that shows a PR's checks list shows them too. Sync covers each open PR whose branch has a worktree on this machine; a handoff covers its own branch's PR. A reviewer's `ateam review notify --record` sets `ateam/review-record` alone, on the commit its record names, so the verdict shows even when auto-merge lands before the author's next sync (#414). They describe the PR; no gate reads them, none is a required check, and `task merge:check` is unchanged. Hooks, pickup, prune, board, the MCP pickup, and the UI never write them.

| Context | Condition (first match wins) | State and description |
| --- | --- | --- |
| `ateam/proposal` | the PR touches no `openspec/changes/` directory | not posted |
| `ateam/proposal` | a touched change has an empty `Approved-by:` or an open `OPEN-Q` hold at the head | `pending` `awaiting owner approval (OPEN-Q): <id>` |
| `ateam/proposal` | a touched change's `Approved-by:` digest no longer matches its `proposal.md`, `design.md` and spec deltas at the head | `pending` `approval stale: <id>` |
| `ateam/proposal` | every touched change is approved | `success` `approved by <name> (<YYYY-MM-DD>): <id>` |
| `ateam/handoff` | no handoff on the branch | not posted |
| `ateam/handoff` | the handoff checkpoint is not the PR head | `pending` `handoff stale: at <sha7>, head <sha7>` |
| `ateam/handoff` | the handoff tree was dirty | `pending` `handoff at <sha7> has uncommitted changes` |
| `ateam/handoff` | otherwise | `success` `handoff at <sha7>, <time UTC>` |
| `ateam/review-record` | no review record | not posted |
| `ateam/review-record` | on GitHub, every commit after the record's is a document-only commit or a merge of `main` touching none of the PR's code files, the commits `task merge:check` accepts | the verdict rows below, with `, current at head <sha7>` appended |
| `ateam/review-record` | the record names another commit | `pending` `record at <sha7> is behind head <sha7>` |
| `ateam/review-record` | `APPROVE` or `REQUEST CHANGES` | `success` or `failure` `<verdict> self-reported by <agent> (<model>, <effort>) at <sha7>`: the record's own lines name the reviewer and models, and no check reads who wrote the comment |
| `ateam/review-record` | any other verdict, or none | `pending` `record at <sha7> has no single verdict` |

A context is written only when its state or description differs from the latest status with that context on the head, so a repeated sync posts nothing. Writes use the write token (`ATEAM_TOKEN_WRITE`, see above), which needs permission to set commit statuses. A rejected write prints one warning and never changes an exit code; `ateam doctor` then warns from the cache, naming the context and HTTP or `gh` exit code but never the token, and `--check` still passes. `REQUEST CHANGES` shows as a red check although nothing requires it. Statuses refresh only on sync, posting handoffs and a reviewer's notify, so they lag a bare `git push` until the next one. Set `commit_statuses: false` in [`.agents/ateam.json`](#team-settings) to turn all of this off for the team, or `ATEAM_COMMIT_STATUSES=0` (or `1`) to override that on one machine.

## Team settings

A team can commit settings it chooses in `.agents/ateam.json`. The file is optional. Without it, ateam behaves as it does today and `ateam init` writes the same bytes. It is not a gate file: a key that can weaken a merge gate belongs in `.agents/review-policy.json` or gate-protected workflow env, never here. `ATEAM_*` environment variables carry only per-machine, per-session, secret or test values, or a documented override, and `.ateam/` is runtime cache only.

```json
{
  "version": 1,
  "merge_method": "rebase",
  "default_branch": "trunk",
  "commit_statuses": false,
  "ateam_version": "v0.4.7",
  "ateam_command": "scripts/ateam",
  "forges": [{"provider": "gitea", "base_url": "https://git.example", "owner": "team", "repo": "app"}]
}
```

| Key | Values and default | Effect |
| --- | --- | --- |
| `version` | `1`, required | Any other value is an error. |
| `merge_method` | `squash` (default), `merge`, or `rebase` | `ateam init` writes `gh pr merge --<method> --auto` and Gitea `"do":"<method>"` into the Close rule and the protocol Close step. Under `review_record: aip` it has no effect, since no PR is merged. |
| `default_branch` | a branch name; unset keeps both `main` and `master` as the default branch | Only this branch counts as the default branch for worktree labels, prune, handoff freshness, and ahead/behind counts, which are measured against it. |
| `commit_statuses` | `true` (default) or `false` | Turns [commit statuses](#informational-commit-statuses) on or off. `ATEAM_COMMIT_STATUSES` set to `0` or `1` overrides it on one machine; any other value is ignored. |
| `ateam_version` | one release such as `v0.4.7`; unset declares no pin | [`ateam doctor`](#pinning-a-release-per-repository) fails when the running binary or the hook binary is not exactly this release. It replaces the deprecated `.agents/ateam-version` file, which is read only when the key is absent; when both are set and differ, the key wins and doctor warns. |
| `ateam_command` | one word of letters, digits, `_`, `.`, `/` and `-`, not starting with `-`; unset is `ateam` | The command every notify command handed to a reviewer runs (`ATEAM_HOST=<host> <ateam_command> review notify`, [review launch hosts](hosts.md#optional-review-launch-hosts)). Set it when the pinned binary sits behind a wrapper such as `scripts/ateam` and `ateam` is not on the reviewer's `PATH`; a relative path resolves from the reviewer's working directory, a checkout root. |
| `queue` | an object whose only key is `max_milestone_issues`, a positive integer; unset is 15 | The queue checks report a milestone holding more open issues than this (Q5 in `ateam state queue-check`). It is advice and gates nothing. |
| `profiles` | a list of profile names, each at most once; `osh` or `t3code`; unset names none | `ateam init` writes each named profile's skills and their adapters, and `ateam doctor --check` checks them and fails on an unknown name. `osh` adds `osh-driver`, `osh-node` and `osh-consys` ([Java repositories](#java-repositories)). `t3code` turns on T3 Code host support: detection from `T3CODE_THREAD_ID`, the T3 card and its skill paragraphs, and the T3 Claim sentence; without it `ateam init` writes nothing about T3 Code. Changing it later makes `ateam doctor --check` report the files to update ([host guide](hosts.md#t3-code-hosts)). |
| `forges` | a non-empty list of `{provider, base_url, owner, repo}`, at most one per provider; unset keeps auto-detection, and an empty list is an error (omit the key instead) | The committed list replaces forge detection, `ATEAM_FORGE`, and any list edited in the board. The board's forge settings then refuse edits with a 409 that names this file. Tokens never go in this file. |

The file is decoded strictly: an unknown key, a wrong type, an out-of-range value, trailing data, or a file over 64 KiB is an error. `ateam doctor --check` fails on it and names the file, and `ateam init` returns the error. Hooks and state refresh fall back to the defaults so a session is never blocked, so a broken file shows only in doctor. An older ateam rejects a key it does not know, so a new key arrives with a version bump.

Changing `merge_method` does not rewrite docs already committed. `ateam doctor` warns while `.agents/protocol.md` does not name the configured `gh pr merge --<method> --auto`; run `ateam init --force` (which backs up each differing file before replacing it) or edit the Close text by hand. A forge list already cached in `.ateam/state.json` is ignored while a committed list exists. When the list is removed, or the file is deleted or invalid, the next refresh restores the list last edited in the board, or detects the forge again if there was none.

## Optional external task lease

A daemon that assigns tasks to checkouts can show its own lease to agents through one file. ATeam reads the file and never writes, refreshes, or clears it, makes no call to the daemon, and takes no ownership decision from it: the writer lease, the handoff slot, and prune ignore it. If the daemon writes nothing, nothing changes.

Write `.ateam/task-lease.json` atomically (temp file plus rename), or point `ATEAM_TASK_LEASE_FILE` at an absolute or root-relative path:

```json
{"id":"0f3a","issue":284,"holder":"worker-1","expires_at":"2026-11-03T12:00:00Z","source":"factory"}
```

All five fields are required and unknown fields are ignored. `issue` is a positive integer, `expires_at` is RFC 3339, and each string is at most 256 bytes with no control characters. The file is at most 64 KiB. Pickup and `session-start` print `Task lease: issue #284 holder=worker-1 expires=2026-11-03T12:00:00Z (source factory)`, with `expired` appended once `expires_at` passes. A file that breaks these rules prints one `WARNING: task lease file unreadable (<reason>)` line and pickup continues.

A handoff can name its lease in `Addresses` as `aip-lease:<id>`. The prefix is case-insensitive, and the token reads `A-Z`, `a-z`, `0-9`, `_`, and `-`, so keep the `id` to those. On a different `id`, pickup prints `handoff lease <id> is not the current task lease <id2>`. Only the first token is compared.

Before assigning a task, run `ateam state writer --json` in the checkout. It prints one object with `state`, a fixed-text `reason`, and, when a lease was read, the stored `agent`, `session_id`, `pid`, `last_seen`, `hc_terminal_id`, `herdr_pane_id`, `host`, and `pid_ns`. All four states exit 0; a non-zero exit means the command failed, and bad usage exits 2. Treat `unknown` as occupied.

| `state` | Meaning |
| --- | --- |
| `none` | No lease file. In the default-branch checkout this is not free: hooks write no lease there, so a live session in the main checkout also reads `none`. |
| `live` | Same host and PID namespace, live PID, within the 10-minute TTL. |
| `stale` | Same host and namespace with an exited PID, or a lease from elsewhere (or with no host) past the TTL. |
| `unknown` | A lease from elsewhere within the TTL, a live PID past the TTL on the same host, or an unreadable or incomplete lease. An idle session left open reads this until it exits. |

Limits: `last_seen` changes only at session start, each prompt, and turn end, so a turn longer than ten minutes on another host reads `stale`. Off Linux there is no `pid_ns`, so two containers sharing a hostname compare as one place. `stale` across hosts assumes clocks roughly agree.

The check is advisory. ATeam is not the final authority: only `session-start` checks for another writer, and `before-prompt` and `turn-end` overwrite the lease without a check, so a second session takes it at its first prompt and the last writer wins. Nothing blocks edits, and a session yields only if its agent acts on the warning. A session can also take the lease between your check and your assignment. Give each task its own worktree, because that is what keeps writers apart.

To tell whether the command exists, run `ateam version --json`, which prints `version`, `commit`, and a `capabilities` list containing `state-writer-json` and `task-lease-file`. Older versions ignore the flag and print plain text with exit 0, so output that does not parse as JSON means an older ATeam.

## Hosts

The herdr app and CLI, T3 Code and the review launch manifests in `.agents/hosts/` are covered in [the host guide](hosts.md).

## Unattended agy runs started by a coordinator (opt-in)

A coordinator (the `coordinate` skill) starts claude and codex developers and judges itself. On every host, the herdr app and Enjoy included, it starts an Antigravity (`agy`) developer or judge only on a machine where the owner has opted in. Under the herdr app agy cannot run unattended inside its sandbox: its sandbox blocks `gh` and the herdr app's socket (#539). Under Enjoy the coordinator starts agy with Enjoy's `start_conversation` tool, under Enjoy's own permission mode, and what that mode lets an agy conversation do has not been checked (#641). Without the opt-in, the coordinator puts the agy run's prompt in its message to the owner, who starts agy themselves, says the opt-in is unset, and starts no other agent in agy's place.

To opt in, start the coordinator with `ATEAM_AGY_UNATTENDED=1` in its environment, for example `hc run … env ATEAM_AGY_UNATTENDED=1 claude …` (`hc run` does not pass on the caller's environment). Any other value, or none, is off. It is a per-machine setting on purpose: no commit or merged pull request can turn it on for anyone. Only the coordinator's skill reads it; no ateam command does.

The variable must be in the environment the host started the coordinator with: the coordinator checks it with `printenv ATEAM_AGY_UNATTENDED`, and an export added to `~/.zshrc` or another shell profile later does not reach it. Under the herdr app, terminals take the herdr core's environment, which `hc server restart` keeps (hc 0.1.23). To change it, run `hc server restart --fresh` from a terminal outside herdr in which `printenv ATEAM_AGY_UNATTENDED` prints `1`, then open a new coordinator terminal; a terminal already running keeps the environment it started with. The `hc run … env ATEAM_AGY_UNATTENDED=1 …` form above needs neither step. Under Enjoy, the coordinator inherits the environment Enjoy gives its sessions.

What the opt-in grants. Under the herdr app the coordinator then starts `agy --dangerously-skip-permissions` with no `--sandbox`, so every agy developer or judge it starts:

- runs every command with your full user rights, unattended: your `gh` token, keychain, SSH keys and any file you can read or write;
- has no sandbox, so a write outside its worktree succeeds;
- is told, but not forced, to keep to its own worktree and branch, while it reads issue, comment and pull request text that anyone who can comment may have written.

agy also asks once per directory it starts in whether you trust it: the repository root, and each worktree a developer run is restarted in. No flag skips that question, and the coordinator never answers it. The coordinator names the terminal it holds in its message to you.

## Tips: a quieter, less blocked interactive agy

ATeam does not write agy's own settings: they are per user, in `~/.gemini/antigravity-cli/settings.json`, and they decide what a session may run (see [What the host governs](#what-the-host-governs)). These are settings you can choose for an interactive session. They were checked against agy 1.5.23 and draw on [this post](https://wezzard.com/post/2026/11/making-antigravity-cli-usable-7276/), written for 1.5.10. Back up the file first, and keep any keys you already have, such as `model` and `trustedWorkspaces`:

```json
{
  "showTips": false,
  "enableTerminalSandbox": true,
  "toolPermission": "proceed-in-sandbox",
  "permissions": {
    "allow": [
      "command(ateam)", "command(scripts/ateam)", "command(git)", "command(gh)",
      "command(go)", "command(task)", "command(hc)",
      "read_file(/Users/<you>/.config/gh)"
    ]
  },
  "trustedWorkspaces": ["/path/to/your/repo"]
}
```

- `showTips: false` removes the rotating tips under the spinner. To hide the startup logo and the account email in the header, add `export AGY_CLI_HIDE_LOGO=1` and `export AGY_CLI_HIDE_ACCOUNT_INFO=1` to your shell profile. Leave `verbosity` at its default: `high` shows every tool call and thought in full.
- `proceed-in-sandbox` runs, without asking, every command that stays inside agy's sandbox, and asks only when a command tries to leave it. The default, `request-review`, stops before every file write.
- A `command(<prefix>)` rule allows every command that starts with that prefix: `command(git)` also allows `git push`. Keep the list to the tools you would approve anyway. Never use `command(*)`, and do not use `"always-proceed"` or `--dangerously-skip-permissions` outside a throwaway machine. Unattended coordinator runs have their own opt-in (*Unattended agy runs started by a coordinator* above).
- `command(scripts/ateam)` is for a repository that [pins a release](#pinning-a-release-per-repository) behind a committed `scripts/ateam` wrapper (`"ateam_command": "scripts/ateam"`); an agent that writes `./scripts/ateam` needs `command(./scripts/ateam)` as well. Leave it out elsewhere.
- `read_file(<absolute path>)` takes an absolute path, not `~`. Allowing `~/.config/gh` may let `gh` read its config inside the sandbox; this is unverified, and `hc`'s socket stays blocked (#539).
- A `command(<prefix>)` rule matches one command, not a chain: `cd <dir> && ateam state sync`, a pipe, a redirect, a `$(...)` substitution, a `$VAR` or a `<<EOF` heredoc still asks every time. Run each `ateam`, `gh` and `hc` command on its own, use `ateam -C <dir> …` in place of `cd <dir> &&`, and prefer the `ateam_state` MCP actions (`sync`, `next`, `queue_check`), which agy runs without asking (#642); under Enjoy that tool is absent ([host guide](hosts.md#optional-review-launch-hosts)). For `gh pr comment` and `gh pr edit`, write the body to a file and pass `--body-file <file>`, and keep `ateam state handoff` flags to single-line literal text (#719).
- Adding the repository to `trustedWorkspaces` answers the trust question for the root. Each new worktree may still ask once.
- The sandbox also blocks running binaries from outside the standard system paths, such as `ateam` in `~/go/bin` and `hc` in `~/.local/bin`. agy's own system prompt tells it to try every command in the sandbox first "unless mentioned otherwise", so each of those commands fails once before agy retries it with `BypassSandbox: true`. A personal rules file, `~/.gemini/GEMINI.md`, can mention otherwise, and with an allow rule for the command the retry no longer stops to ask. For example:

  ```markdown
  - The terminal sandbox cannot run `ateam`, `hc` or `gh` here. Run those three with
    `BypassSandbox: true` on the first try; run every other command in the sandbox.
  - For `ateam state` reads, prefer the `ateam_state` MCP tool, which runs outside the sandbox.
  - When you report to me, write plain sentences: what happened, what you need from me,
    what you will do next. Leave out raw `key=value` fields and commit hashes unless I ask.
  ```

  `read_file(<bin dir>)` grants for those directories may make the sandboxed run work as well; this is unverified.

## Optional model review

Initialization installs the canonical architect, developer, reviewer, coordinator, and judge contracts (`.agents/contracts/{architect,developer,reviewer,coordinator,judge}.md`) but leaves model policy unconfigured (`.agents/review-policy.json` routes only `developer` and `reviewer`; this repository's role catalog and default tiers live in [ADR 0003](adr/0003-roles-and-routes.md)). To adopt the stronger-reviewer gate:

1. Have the owner approve exact model identities, explicit stronger-than relationships, reviewer/owner forge accounts, and required checks. Provider separation is optional; it never substitutes for a stronger reviewer. At the model ceiling, approval requires an explicit scoped owner exception.
2. Follow [model-review setup](model-review.md#configure-an-approved-policy), run `ateam review setup --policy approved-policy.json`, and inspect the generated policy, cards, and pointers. Select the specified model in each native client yourself.
3. Land the initial configuration in a separate owner-authorized PR to the repository default branch. The checker reads policy from that trusted baseline; the adoption PR cannot authorize itself with candidate policy.
4. For subsequent work, run `ateam review route`, including every actual implementation model after escalation. Have an independent reviewer record current verification and post fresh evidence, then run `ateam review check` on the clean current PR head. See [review evidence and exceptions](model-review.md#review-and-record-evidence).

The commands validate eligibility and supplied evidence; they do not automatically enforce a forge merge restriction. Adopting projects must choose where to require the check in their delivery workflow. See [upgrade and troubleshooting](model-review.md#upgrade-and-troubleshooting) for existing installations and stale provider pointers.

## Plain technical prose (STE-style anti-buzzword recipe)

This recipe is opt-in. `ateam` does not enable it in its own repository or its `init` templates. The prompt borrows the intent of Simplified Technical English (STE). It does not use the ASD-STE100 dictionary and does not claim ASD-STE100 conformance.

```text
STYLE [Simplified Technical English] — Write plain, concrete technical prose; zero buzzword soup:
1. Active voice, real actor: name the package, command, file:line, or role that acts ("CheckOpenSpec rejects...", not "validation is performed to ensure...").
2. Short units: one action or idea per sentence (<=20 words for steps, <=25 for explanations); <=6 sentences per paragraph, topic sentence first.
3. Unstack noun piles (<=3 modifiers): write "timeout for comment fetches in forge.go", not "forge comment fetch timeout orchestration configuration".
4. Condition before command: "When X fails, return exit 1." Use MUST / MUST NOT for requirements, never mushy "should appropriately".
5. Ban filler: cut leverage, utilize, robust, seamless, comprehensive, holistic, streamline, facilitate, ensure, and e.g./i.e./etc. (name the exact items). One term per concept; do not rotate synonyms.
```

Wire it in one of two ways. Neither needs Go code.

- **Per-artifact OpenSpec `rules:`.** Add the prompt to the artifacts people review in your `openspec/config.yaml`. Coding turns do not load it, so it costs no tokens there. `MUST` / `MUST NOT` satisfies both the prompt and `openspec validate --strict`; you do not need `SHALL`.

  ```yaml
  rules:
    proposal:
      - "STYLE [Simplified Technical English] — ... (paste the five rules above)"
    specs:
      - "STYLE [Simplified Technical English] — ..."
    design:
      - "STYLE [Simplified Technical English] — ..."
  ```

- **On-demand `/ste` adopter skill.** Put the prompt in `.agents/skills/ste/SKILL.md` with `name: ste` and a `description` in its front matter. `ateam doctor --check` lists it under `adopter_skills`. Optional thin adapters work like the canonical ones: `.claude/skills/ste/SKILL.md` links to `../../../.agents/skills/ste/SKILL.md`, and `.gemini/commands/ste.toml` sets `prompt = "Read .agents/skills/ste/SKILL.md fully and follow it."`. Doctor checks only that their links resolve.

The prompt relies on the model to follow it. For a mechanical check, run your own prose linter, such as `vale`, from your `Taskfile.yml`. If you license a controlled-English dictionary, keep it in your own repository, not in `ateam` templates.

## Ponytail and measurement

The decision ladder is guidance for choosing the smallest complete solution. Its Go implementation injects a compact prompt and records a repository discipline mode, `on` or `off`; `off` suppresses ladder injection but does not erase repository rules or stop all state bookkeeping. These modes do not select a model, change its reasoning budget, or enforce obedience.

ateam measures no agent behaviour itself and ships no benchmark. What works is judged by use across the repositories that adopt it; a controlled comparison, if one is needed later, can start from the benchmark suite removed in #565, which git history keeps.
