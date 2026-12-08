# Design: java-osh-1

Drafted by the read-only design role: provider `anthropic`, model `claude-opus-5-5`, reasoning effort as set by the
launching host. Every repository claim was opened in this run at `e271c98`; upstream claims were read through the
GitHub API at the refs named.

## Context

- **Discovery.** `internal/testspec/check.go:98` skips `.git`, `.worktrees`, `node_modules`, `vendor`, `.svelte-kit`,
  `.enjoy-logs` by name; `:100` skips `target` only as Cargo output; `:106` skips this repo's own outputs. `:110-120`
  pick Go tests, `.test.`/`.spec.` JS and every `.rs` file; `:126-130` dispatch to `scanGo`, `scanRust`, or Vitest.
  A submodule's directory holds a `.git` *file*, so nothing stops the walk from entering it.
- **Rust precedent.** `internal/testspec/rust.go:30` `scanRust`, `:40` `scanRustSource`, `:244` `lexRust`: a
  toolchain-free lexer that fails closed. Spec: `openspec/specs/test-attribution/spec.md:131` *Rust test
  declarations*; `docs/adoption.md:37-75` *Rust repositories*; `.agents/protocol.md:54` cargo-mutants mapping.
- **Debt scan.** `internal/state/shortcut.go:23` marker pattern already accepts `//`; `:26-48` any-depth skips
  include `target`; `:50-56` `build` is skipped only at the root (#471); `:58-68` extension allowlist has no `.java`.
- **Positioning.** `internal/bootstrap/templates.go:177` and `:287` list scanned extensions and name Rust only;
  `:205`, `:256` give Go and Rust tool examples; `docs/adoption.md:20`, `:29`; `AGENTS.md:61`;
  `openspec/specs/harness/spec.md:399`, `:597`, `:621`.
- **Init and settings.** `internal/bootstrap/reviewrecord.go:70-79` `templateFiles` already reads team settings
  (`state.LoadSettings`) to vary templates; `internal/state/settings.go:31-40` `Settings` has no profile field;
  `internal/bootstrap/templates.go:479` `defaultTemplateFiles`; `cmd/ateam/main.go:692-712` init flags.
- **Mutation.** `internal/mutate/mutate.go:115` rejects anything but non-test `.go`.
- **OSH upstream.** `osh-core` tag `v2.0.5` = `15feef0e27` (2026-11-24): `common.gradle:3` `oshCoreVersion =
  '2.0.5'`, `:38-39` Java 17, `:88` JUnit 4.13; wrapper Gradle 8.10.2. `osh-node-dev-template@master`:
  `settings.gradle` `includeBuild include/osh-core`; `.gitmodules` tracks `master` for `osh-core` and `osh-addons`
  but pins `osh-core` at `e74e12e2c0`, 136 commits behind `v2.0.5`; the driver template
  (`sensors/sensorhub-driver-template`) depends on `org.sensorhub:sensorhub-core:${oshCoreVersion}`, extends
  `AbstractSensorModule<Config>`, tests with JUnit `4.13.1` under `useJUnit()`. `osh-addons` has no tags.

## Goals / Non-Goals

- Goals: Java repositories (Gradle or Maven) get debt scanning, test attribution and a mutation recipe; an
  opted-in repository gets an agent skill that produces a building, tested OSH 2.0.5 driver without hardware.
- Non-goals: as in `proposal.md`; also OSH Viewer / `osh-js` front-end work, which stays a JavaScript repository.

## Decisions

### D1. Shape of Java support
- **(a) Rust-style tier, no detection (recommended).** Cost: one scanner, one extension, docs. Blast radius:
  `internal/testspec`, `shortcut.go`, docs. Forecloses nothing; (b) can follow.
- **(b) `ateam init` detects Java and writes a Gradle Taskfile.** Cost: detection, per-build-tool templates and their
  upkeep; the only language so treated. Forecloses the "one text for every language" rule in `templates.go:177`.
- **Adopter seam:** write your own `task verify` (example in the guide). Doing nothing: Java tests are ignored by
  `test-spec`, as today.

### D2. Which Java methods are tests
- **(a) Annotation stack contains `@Test`, `@ParameterizedTest`, `@RepeatedTest`, `@TestFactory` or `@TestTemplate`,
  matched on the last name segment so `@org.junit.Test` counts (recommended).** Citation: a `// spec:` or
  `//aip:verifies` line directly above the stack; Javadoc, block comments and other annotations may sit inside it.
  The lexer handles `//`, `/* */`, string, char and `"""` text-block literals; an unterminated one fails closed.
  Cost: ~200 lines like `rust.go`. Not found: custom meta-annotations, JUnit 3 `testX()` methods (documented).
- **(b) Shell out to `javac`/a JUnit launcher to list tests.** Exact, but needs a JDK and a build in every
  `test-spec` run, breaking "no toolchain" (`test-attribution/spec.md:60` scenario).
- **Adopter seam:** every new JUnit test needs a citation, or `task test:spec` fails naming `<file>:<line>`.

### D3. Skipping code the repository does not own
- **(a) Built-in rule (recommended):** both walkers skip paths listed as `path =` in the root `.gitmodules`, any
  `.gradle` directory, a `build` directory beside `build.gradle(.kts)` or `settings.gradle(.kts)`, and (debt scan;
  test-spec already) `target` beside `pom.xml`. Cost: one shared helper. Blast radius: existing adopters with
  submodules lose those files from both reports, once.
- **(b) `skip_paths` in `.agents/ateam.json`.** Flexible, but each OSH adopter must know to add `include/`; doing
  nothing fails `test-spec` on thousands of uncited `osh-core` tests.
- **(c) Skip any directory holding a `.git` file.** Also catches nested worktrees outside `.worktrees`; less
  explicit than `.gitmodules`, same cost. Acceptable fallback if reviewers prefer it.

### D4. How a repository opts in to the OSH profile
- **(a) `"profiles": ["osh"]` in `.agents/ateam.json` (recommended).** `templateFiles` already reads settings
  (`reviewrecord.go:76`), so init writes `.agents/skills/osh-driver/SKILL.md`, `.claude/skills/osh-driver/SKILL.md`
  and `.gemini/commands/osh-driver.toml`, and doctor's skill-parity check expects them. Unknown profile names fail
  `ateam doctor --check`. Cost: one field, a template branch, parity tests.
- **(b) `ateam init --profile osh`.** Not committed: the next `ateam init --force` without the flag stops updating
  the skill, and doctor cannot know it was wanted.
- **(c) `ateam scaffold osh-driver` writing Java from embedded templates.** Deterministic, but ateam then owns Java
  source that must follow OSH API changes; the upstream template already does that job.
- **Skill content (a):** clone `osh-node-dev-template`; `git -C include/osh-core fetch --tags && git checkout v2.0.5`
  and commit the pin; `git submodule update --init` in every new worktree (submodule checkouts are per worktree);
  copy `sensors/sensorhub-driver-template` to `sensors/sensorhub-driver-<name>`, rename package and descriptor, add
  it to `settings.gradle`; a simulated output fed by a seeded generator on a configurable period; JUnit tests with
  citations; verify with `./gradlew build` on JDK 17. `osh-addons` is left as the template has it and is not needed
  by a driver that depends only on `sensorhub-core`.

### D5. Java mutation evidence
- **(a) PIT via the Gradle plugin `info.solidsoft.pitest` or `pitest-maven` (recommended).** PIT mutates bytecode in
  memory; the tree is untouched. Map `KILLED` → `detection`; `SURVIVED`, `NO_COVERAGE` → `survivor`; `NON_VIABLE` →
  `invalid`; `TIMED_OUT`, `MEMORY_ERROR`, `RUN_ERROR` → `inconclusive`. Cost: docs and a protocol line.
- **(b) Extend `ateam mutate` to Java.** No `-overlay` equivalent exists for `javac`; it would need copy-and-build
  orchestration per build tool.

### D6. Proving the profile
- **(a) Recorded manual run (recommended):** the implementer follows the skill into a scratch node outside this
  repository and records commands, JDK, exit codes and test counts in `tasks.md`.
- **(b) CI job:** touches `.github/workflows/` (a gate file), adds JDK, network and minutes to every run.
  Forecloses nothing to defer; add when OSH is bumped often.

## Risks / Trade-offs

- The OSGi `osgi {}` block in the driver `build.gradle` comes from OSH's own Gradle plugin; PIT's compatibility with it
  is unproven until the D6 run. If PIT fails there, the guide says so and the evidence uses `inconclusive`.
- `v2.0.5` is a tag without release notes; `master` already has one more commit.
- Lexing Java without a parser can misread exotic code (unicode escapes `\u000a` inside comments). Fail closed
  covers unterminated forms only; unicode escapes are a documented limit.

## Migration Plan

None required. Adopters with submodules see a one-time drop in `ateam state debt` counts; a repository without
`profiles` gets byte-identical init output.

## Open Questions

- None needs an owner ruling beyond the decisions above. Toolchain on this machine: JDK 17 and 21, Maven and Yarn
  were installed on the owner's instruction (2026-12-07), so D6 can run here.
