# Design: java-osh-1

Drafted by the read-only design role (`anthropic`, `claude-opus-5-5`). Repository claims opened at `e271c98`;
upstream claims read through the GitHub API at the refs named.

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
- **Positioning.** `internal/bootstrap/templates.go:177,205,256,287`; `docs/adoption.md:20,29`; `AGENTS.md:61`;
  `openspec/specs/harness/spec.md:399,597,621`; `internal/mutate/mutate.go:115` takes non-test `.go` only.
- **Init and settings.** `internal/bootstrap/reviewrecord.go:70-79` `templateFiles` already reads team settings
  (`state.LoadSettings`) to vary templates; `internal/state/settings.go:31-40` `Settings` has no profile field;
  `internal/bootstrap/templates.go:479` `defaultTemplateFiles`; `cmd/ateam/main.go:692-712` init flags.
- **OSH upstream.** `osh-core` tag `v2.0.5` = `15feef0e27` (2026-11-24): `common.gradle:3` `oshCoreVersion =
  '2.0.5'`, `:38-39` Java 17, `:88` JUnit 4.13; wrapper Gradle 8.10.2. `osh-node-dev-template@master`:
  `settings.gradle` `includeBuild include/osh-core`; `.gitmodules` tracks `master` for `osh-core` and `osh-addons`
  but pins `osh-core` at `e74e12e2c0`, 136 commits behind `v2.0.5`; the driver template
  (`sensors/sensorhub-driver-template`) depends on `org.sensorhub:sensorhub-core:${oshCoreVersion}`, extends
  `AbstractSensorModule<Config>`, tests with JUnit `4.13.1` under `useJUnit()`. `osh-addons` has no tags.

## Goals / Non-Goals

As in `proposal.md`; OSH Viewer / `osh-js` work stays a JavaScript repository.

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
- **Skill content (a), every step checked against public `osh-node-dev-template@master` and `osh-core@v2.0.5`:**
  1. Clone the template; `git -C include/osh-core checkout v2.0.5` and commit the pin; run
     `git submodule update --init` in every new worktree (submodule checkouts are per worktree).
  2. Move the wrapper to osh-core's Gradle: the template ships 7.3.3, `v2.0.5` uses 8.10.2
     (`./gradlew wrapper --gradle-version 8.10.2`).
  3. Copy `sensors/sensorhub-driver-template` to `sensors/sensorhub-driver-<name>`; rename package, Activator,
     Descriptor, `META-INF/services` entry and the `osgi {}` `Bundle-Activator`. `settings.gradle` already includes
     every `sensors/**/build.gradle`, so no edit there; replace the template's `implementation project(...)` line in
     the root `build.gradle`; add a `dist/config/config.json` module entry whose `objClass` is the driver's Config
     class, with a stable `id`. OSGi packaging stays as the template has it.
  4. Simulated output from a seeded generator on a configurable period. Practices, restated in our words and each
     verified against `v2.0.5` source before the skill cites it: create outputs and controls in `doInit`, never publish
     there; `doStop` is null-safe and does not throw; sampling time is the first record field; every field has a
     `definition`; the Descriptor overrides all its methods.
  5. JUnit 4 tests, no hardware, each with a `// spec:` citation: init/start/stop/restart, the record schema, and a
     published record awaited on a latch.
  6. Verify with `./gradlew build` on JDK 17, recording its exit code directly (never through `| tail`).
  7. Optional: Context7 `/opensensorhub/osh-core`, `/websites/opensensorhub` (`context-tooling-3`); `v2.0.5` wins.
  `osh-addons` stays as the template has it; a `sensorhub-core`-only driver does not need it.

### D5. Java mutation evidence
- **(a) PIT via the Gradle plugin `info.solidsoft.pitest` or `pitest-maven` (recommended).** PIT mutates bytecode in
  memory; the tree is untouched. Map `KILLED` → `detection`; `SURVIVED`, `NO_COVERAGE` → `survivor`; `NON_VIABLE` →
  `invalid`; `TIMED_OUT`, `MEMORY_ERROR`, `RUN_ERROR` → `inconclusive`. Cost: docs and a protocol line.
- **(b) Extend `ateam mutate` to Java.** No `-overlay` for `javac`; needs copy-and-build per build tool.

### D6. Proving the profile
- **(a) Recorded manual run (recommended):** the implementer follows the skill into a scratch node outside this
  repository and records commands, JDK, exit codes and test counts in `tasks.md`.
- **(b) CI job:** a gate-file change adding JDK, network and minutes to every run; add when OSH bumps often.

## Risks / Trade-offs

- PIT with OSH's `osgi {}` Gradle plugin is unproven until D6; if it fails, the guide says so (`inconclusive`).
- `v2.0.5` is a tag without release notes; `master` is already one commit ahead.
- A lexer can misread unicode escapes (`\u000a`) in comments; fail-closed covers unterminated forms only.

## Migration Plan

None. Adopters with submodules see a one-time drop in debt counts; no `profiles` means unchanged init output.

## Open Questions

- **Owner ruling: OQ1.** The owner named two private reference repositories with OSH driver practices and skills.
  This repository is public and they have no licence: the skill restates only practices public OSH sources confirm.
  Recommended: (a) do not name them here; (b) name them as further reading once their owners agree.
- **Owner ruling: OQ2.** Extra conventions from those references: per-test `Requirement:`/`Scenario:` comments
  beside `// spec:`, a fixed sensor UID pattern, `autoStart` off by default, and a node-level smoke test against a
  running node in D6. Recommended: none now; later changes can add each when a real driver needs it.
