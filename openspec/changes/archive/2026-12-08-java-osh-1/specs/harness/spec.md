## ADDED Requirements

### Requirement: OpenSensorHub driver profile

A repository whose committed team settings name the `osh` profile SHALL receive the `osh-driver`, `osh-node` and `osh-consys` agent skills and their client adapters from `ateam init`, checked by `ateam doctor` like every canonical skill. A repository naming no profile SHALL receive unchanged initialization output, and an unknown profile name SHALL fail `ateam doctor --check`.

#### Scenario: Profile named

- **WHEN** `.agents/ateam.json` holds `"profiles": ["osh"]` and `ateam init` runs
- **THEN** for each of `osh-driver`, `osh-node` and `osh-consys`, `.agents/skills/<name>/SKILL.md`, `.claude/skills/<name>/SKILL.md` and `.gemini/commands/<name>.toml` are written and `ateam doctor --check` passes skill parity

#### Scenario: No profile

- **WHEN** `.agents/ateam.json` names no profile
- **THEN** `ateam init` writes none of the three OSH skills and its output matches initialization without the setting

#### Scenario: Unknown profile

- **WHEN** `.agents/ateam.json` holds `"profiles": ["nope"]`
- **THEN** `ateam doctor --check` exits 1 naming the unknown profile

#### Scenario: Skill directions

- **WHEN** an agent reads the `osh-node` and `osh-driver` skills
- **THEN** it is directed to the official OpenSensorHub node template with `osh-core` pinned to tag `v2.0.5`, to initialize submodules in every new worktree, and to build and test the driver with the project's Gradle wrapper on Java 17

## MODIFIED Requirements

### Requirement: Inline shortcut inventory

Shortcut scanning SHALL report the source path, line, limit, and revisit trigger from supported source comment markers. `ateam state debt` SHALL warn on stderr for each shortcut whose revisit trigger is not specified.

#### Scenario: Source marker

- **WHEN** a source file contains a shortcut comment with a comma-separated revisit trigger
- **THEN** the inventory preserves its location and both fields

#### Scenario: Rust and Python sources outside build output

- **WHEN** `.rs` or `.py` files carry shortcut comments, including copies under `target`, `.venv`, or `__pycache__` directories at any depth
- **THEN** the inventory reports the source files and omits every file under those directories

#### Scenario: Java sources outside build output

- **WHEN** `.java` files carry `//` shortcut comments, including copies under a `.gradle` directory, a `build` directory beside a Gradle build or settings script, a `target` directory beside `pom.xml`, and a path listed in the root `.gitmodules`
- **THEN** the inventory reports the source files and omits every file under those directories

#### Scenario: Rust doc comments and bracketed commas

- **WHEN** a shortcut follows `///`, `//!`, or `/// //`, or its limit contains a comma inside parentheses or brackets
- **THEN** the inventory reports it and splits the limit from the revisit trigger at the first comma outside those brackets

#### Scenario: A long line does not hide a file's shortcuts

- **WHEN** a source file has a line longer than 64 KB and a shortcut comment on a later line
- **THEN** the inventory reports that shortcut with its line number

#### Scenario: Generic directory names are skipped only at the root

- **WHEN** shortcut comments sit under `build`, `bin`, `docs`, `vendor`, or `benchmarks` directories nested below the repository root, and under directories of those names at the root
- **THEN** the inventory reports the nested ones and omits the root ones

#### Scenario: Shortcut without a revisit trigger

- **WHEN** a shortcut comment's line has no comma, so its revisit trigger reads `not specified`
- **THEN** `ateam state debt` prints one stderr warning naming its `<path>:<line>` and the `<the limit>, <when to upgrade>` form, still prints the full JSON inventory on stdout, and exits 0

### Requirement: Accurate positioning and adoption boundaries

The README and adoption documentation SHALL identify ATeam as an opinionated harness primarily grounded in Go development, and SHALL NOT present it as an experimentation lab that measures harness effects. They SHALL distinguish language-independent coordination mechanisms from Go-specific tooling, project-owned verification tasks, and unvalidated language support. Relevant generated instructions SHALL reflect the same limitations.

#### Scenario: Adopting in a non-Go repository

- **WHEN** a reader evaluates ATeam for a non-Go project
- **THEN** the documentation explains that initialization does not detect or adapt to the project language, mutation tooling requires non-test Go source, shortcut scanning uses an explicit extension allowlist, and the project must supply its own Taskfile and verification commands

#### Scenario: Adopting in a Rust repository

- **WHEN** a reader adopts ATeam in a Cargo repository
- **THEN** the adoption guide names what works unchanged, the Rust debt-scan and test-attribution support, `cargo-mutants` as the mutation recipe with its outcome mapping, the excluded-crate worktree fix, and a `task verify` example, and generated instructions label Go-only tools as examples

#### Scenario: Adopting in a Java repository

- **WHEN** a reader adopts ATeam in a Gradle or Maven repository
- **THEN** the adoption guide names what works unchanged, the Java debt-scan and test-attribution support with its undetected forms, PIT as the mutation recipe with its outcome mapping, the per-worktree submodule step, and Gradle and Maven `task verify` examples, and generated instructions label Go-only tools as examples

#### Scenario: Interpreting discipline claims

- **WHEN** a reader evaluates Ponytail modes
- **THEN** the documentation distinguishes injected agent guidance from enforced behavior, and names use across adopting repositories, not a built-in measurement, as the evidence for what works

#### Scenario: No benchmark gate in generated instructions

- **WHEN** `ateam init` writes `AGENTS.md`, `.agents/rules-index.md` and `.agents/protocol.md`
- **THEN** no Definition of Done step, rule row or command names `ateam bench`, and `ateam init` adds no `benchmarks/runs/` line to `.gitignore`

### Requirement: Deterministic test-to-spec attribution

ATeam SHALL enforce attached machine-readable requirement citations for supported Go, Vitest, Rust, and Java tests through an offline deterministic gate in `task verify`. Missing, malformed, unsafe, or unresolved citations and parse failures SHALL fail verification. Attribution SHALL NOT be presented as semantic coverage proof. Detailed discovery, syntax, and resolution rules are specified by the test-attribution capability.

#### Scenario: Valid multiple requirement citations

- **WHEN** a supported test has attached valid citations to two unique requirements within the repository
- **THEN** the checker accepts that test's attribution and produces deterministic results

#### Scenario: Missing or unresolved attribution

- **WHEN** a supported test has no citation or cites a missing or ambiguous requirement
- **THEN** the checker reports the test or citation location and exits nonzero

#### Scenario: Unsafe reference or malformed source

- **WHEN** a citation escapes the repository or a supported source file cannot be parsed
- **THEN** the checker refuses the input without accepting incomplete scan results

#### Scenario: Verification integration

- **WHEN** task verify runs on a tree with an unattributed supported test
- **THEN** verification fails on the attribution gate
