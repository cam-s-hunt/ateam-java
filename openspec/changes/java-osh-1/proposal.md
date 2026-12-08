# Proposal: java-osh-1
Approved-by:

## Track

`design`: adds Requirements to two capabilities (`harness`, `test-attribution`), adds a team setting an adopting repository commits, and changes what `ateam test-spec` and `ateam state debt` walk. `design.md` carries the inventory and options.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **D1. Java gets the same kind of support Rust has, with no language detection** (recommended (a)). A Gradle or Maven repository gets Java-aware debt scanning, Java test attribution, a mutation recipe and an adoption-guide section; `ateam init` still writes the same instructions for every language, with Java tools named as labelled examples. (b) `ateam init` detects Java and writes a Java Taskfile and rules: more to maintain, and it would be the only language treated that way.
- **D2. A JUnit test needs a spec citation like a Go or Rust test** (recommended). Methods marked as JUnit 4 or JUnit 5 tests fail `task test:spec` without an attached `// spec:` line; Javadoc and other annotations may sit between the citation and the method. No Java toolchain is needed to check. Tests marked through a custom annotation of your own are not found; this is documented, not detected.
- **D3. Code your repository does not own is skipped** (recommended (a)). Git submodules, Gradle build output and Maven build output are no longer walked by the test-citation check or the debt scan, so an OpenSensorHub node with its framework checked out as a submodule does not fail on thousands of upstream tests. A repository that already has submodules will see their shortcuts leave its debt count once. (b) a committed list of paths to skip instead: every OpenSensorHub adopter writes the same list by hand.
- **D4. The OpenSensorHub driver profile is opt-in per repository** (recommended (a)). Naming the profile in the committed team settings makes `ateam init` add an OpenSensorHub driver skill for every agent, and makes `ateam doctor` check it is present. The skill starts from the official node template, moves its framework checkout to the 2.0.5 tag you chose and its build tool to the matching version, wires the new driver into the node's build and configuration, and builds a simulated driver with lifecycle, schema and publishing tests that need no hardware. (b) an `ateam init` command-line flag: a later `ateam init --force` without it silently drops the skill from upgrades. (c) a Go command that writes Java source from templates inside ateam: ateam then has to track OpenSensorHub's Java API itself.
- **D5. Java mutation evidence comes from PIT, not `ateam mutate`** (recommended). The guide and protocol give a PIT recipe and map its outcomes onto detection, survivor, invalid and inconclusive, as they do for Rust's cargo-mutants. `ateam mutate` stays Go-only.
- **D6. The profile is proven by a recorded manual build, not a new CI job** (recommended (a)). The implementer builds and tests a simulated driver against the 2.0.5 tag on Java 17 and records the commands and results in `tasks.md`. (b) a CI job: it touches protected workflow files, needs Java and network in every run, and adds minutes to each check.

- **OQ1. The two OSH reference repositories you named are used directly, once this repository is private** (owner ruling 2026-12-07: "Make ateam-java private so we can use the references from those two repos"). The skill may name them, adapt their practices and point adopters to their plugin and conformance scripts, re-checked against `v2.0.5`. No content from them is committed while this repository is public.
- **OQ2. Their extra conventions wait for later changes** (owner ruling; recommended). Per-test requirement comments, a fixed sensor ID pattern, auto-start off by default, and a smoke test against a running node are left out for now.

## Why

Issue #1: ATeam should generate and work with Java, especially OpenSensorHub drivers. Owner ruling 2026-12-07: target the newest 2.x of `osh-core`, tag `v2.0.5`, even though GitHub lists no release for it.

## What Changes

- `internal/testspec`: a Java declaration scanner beside the Rust one; submodule and Gradle/Maven output skipping.
- `internal/state/shortcut.go`: `.java` scanned; the same skipping.
- `internal/state/settings.go`, `internal/bootstrap`: a `profiles` team setting; the `osh-driver` skill and its two adapters written and checked only when it names `osh`.
- `docs/adoption.md` *Java repositories*; `.agents/protocol.md` PIT mapping; generated positioning text, `AGENTS.md` and `.agents/rules-index.md` rows name Java.
- Spec deltas on `harness` and `test-attribution`.

## Scope & Non-Goals

- **In-bounds:** the files above and this change.
- **Non-goals:** Kotlin, Groovy and `.gradle` scripts; JUnit 3 `TestCase` methods; language detection in `ateam init`; a Java `ateam mutate`; OSH 1.x; `osh-addons` drivers; changing the `Taskfile.yml` `test:spec` description (a gate file).

## Definition of Done

- Java scanner and skip rules covered by tests with literal expected values, each shown able to fail by `task mutate:check` (`detection`).
- A simulated driver, built with the skill from the template at `osh-core` `v2.0.5`, passes `./gradlew build` on JDK 17, with its JUnit tests cited and `ateam test-spec` green in that node; evidence in `tasks.md`.
- `task verify` and `ateam doctor --check` green; change archived per the Close rule.
