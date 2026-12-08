# Proposal: java-osh-1
Approved-by: Cameron S. Hunt (2026-12-07) sha256:bb1266fbc0a9

## Track

`design`: adds Requirements to two capabilities (`harness`, `test-attribution`), adds a team setting an adopting repository commits, and changes what `ateam test-spec` and `ateam state debt` walk. `design.md` carries the inventory and options.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **D1. Java gets the same kind of support Rust has, with no language detection** (recommended (a)). A Gradle or Maven repository gets Java-aware debt scanning, Java test attribution, a mutation recipe and an adoption-guide section; `ateam init` still writes the same instructions for every language, with Java tools named as labelled examples. (b) `ateam init` detects Java and writes a Java Taskfile and rules: more to maintain, and it would be the only language treated that way.
- **D2. A JUnit test needs a spec citation like a Go or Rust test** (recommended). Methods marked as JUnit 4 or JUnit 5 tests fail `task test:spec` without an attached `// spec:` line; Javadoc and other annotations may sit between the citation and the method. No Java toolchain is needed to check. Tests marked through a custom annotation of your own are not found; this is documented, not detected.
- **D3. Code your repository does not own is skipped** (recommended (a)). Git submodules, Gradle build output and Maven build output are no longer walked by the test-citation check or the debt scan, so an OpenSensorHub node with its framework checked out as a submodule does not fail on thousands of upstream tests. A repository that already has submodules will see their shortcuts leave its debt count once. (b) a committed list of paths to skip instead: every OpenSensorHub adopter writes the same list by hand.
- **D4. The OpenSensorHub profile is opt-in per repository** (recommended (a)). Naming the profile in the committed team settings makes `ateam init` add three OpenSensorHub skills for every agent: writing drivers, building and running a node, and checking a driver's data through the node's web API. `ateam doctor` checks they are present. The skills pin the framework to the 2.0.5 tag you chose and its matching build tool, wire a driver into the node, and build a simulated driver with lifecycle, data and publishing tests that need no hardware. (b) an `ateam init` command-line flag: a later `ateam init --force` without it silently drops the skills from upgrades. (c) a Go command that writes Java source from templates inside ateam: ateam then has to track OpenSensorHub's Java API itself.
- **D5. Java mutation evidence comes from PIT, not `ateam mutate`** (recommended). The guide and protocol give a PIT recipe and map its outcomes onto detection, survivor, invalid and inconclusive, as they do for Rust's cargo-mutants. `ateam mutate` stays Go-only.
- **D6. The profile is proven by a recorded manual build, not a new CI job** (recommended (a)). The implementer builds and tests a simulated driver against the 2.0.5 tag on Java 17 and records the commands and results in `tasks.md`. (b) a CI job: it touches protected workflow files, needs Java and network in every run, and adds minutes to each check.

- **OQ1. Every good practice from your two private OpenSensorHub repositories goes into the skills, in our own words, and they are never named or linked** (owner ruling 2026-12-07: "let's leave ateam-java public, we will just not directly reference the two private repos. But make sure we pull all the good practices and guidance from those two repos"). Each practice is re-checked against the 2.0.5 source first. Material that only fits those organisations (their package servers, fleet tools, branch names, planning method) is left out.
- **OQ2. Their extra conventions are covered, except per-test requirement comments** (follows from OQ1). Sensor ID pattern, whether a driver starts automatically, and a check against a running node go into the skills; ateam's own test citations replace their requirement comments.

## Why

Issue #1: ATeam should generate and work with Java, especially OpenSensorHub drivers. Owner ruling 2026-12-07: target the newest 2.x of `osh-core`, tag `v2.0.5`, even though GitHub lists no release for it.

## What Changes

- `internal/testspec`: a Java declaration scanner beside the Rust one; submodule and Gradle/Maven output skipping.
- `internal/state/shortcut.go`: `.java` scanned; the same skipping.
- `internal/state/settings.go`, `internal/bootstrap`: a `profiles` team setting; the `osh-driver`, `osh-node` and `osh-consys` skills and their adapters written and checked only when it names `osh`.
- `docs/adoption.md` *Java repositories*; `.agents/protocol.md` PIT mapping; generated positioning text, `AGENTS.md` and `.agents/rules-index.md` rows name Java.
- Spec deltas on `harness` and `test-attribution`.

## Scope & Non-Goals

- **In-bounds:** the files above and this change.
- **Non-goals:** Kotlin, Groovy and `.gradle` scripts; JUnit 3 `TestCase` methods; language detection in `ateam init`; a Java `ateam mutate`; OSH 1.x; `osh-addons` drivers; changing the `Taskfile.yml` `test:spec` description (a gate file).

## Definition of Done

- Java scanner and skip rules covered by tests with literal expected values, each shown able to fail by `task mutate:check` (`detection`).
- A simulated driver, built with the skill from the template at `osh-core` `v2.0.5`, passes `./gradlew build` on JDK 17, with its JUnit tests cited and `ateam test-spec` green in that node; evidence in `tasks.md`.
- `task verify` and `ateam doctor --check` green; change archived per the Close rule.
