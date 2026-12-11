## MODIFIED Requirements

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

#### Scenario: Adopting in a JavaScript, TypeScript or SvelteKit repository

- **WHEN** a reader adopts ATeam in an npm project, plain JavaScript, TypeScript or SvelteKit
- **THEN** the adoption guide names npm (workspaces included) on Node 22 and 24 as the claimed setup and pnpm, Yarn, Bun and Deno as not claimed, gives a `task verify` example whose steps call the project's own package scripts plus the `ateam` checks, says `ateam init` writes no Taskfile and adds only missing `.gitignore` entries to existing files, gives the copy-and-checksum mutation recipe in which a mutant that fails type-check or build is `invalid`, never `detection`, and a StrykerJS outcome mapping that does not claim Svelte, and generated instructions point to that section

#### Scenario: Interpreting discipline claims

- **WHEN** a reader evaluates Ponytail modes
- **THEN** the documentation distinguishes injected agent guidance from enforced behavior, and names use across adopting repositories, not a built-in measurement, as the evidence for what works

#### Scenario: No benchmark gate in generated instructions

- **WHEN** `ateam init` writes `AGENTS.md`, `.agents/rules-index.md` and `.agents/protocol.md`
- **THEN** no Definition of Done step, rule row or command names `ateam bench`, and `ateam init` adds no `benchmarks/runs/` line to `.gitignore`

#### Scenario: Describing the cost-accounting record

- **WHEN** a reader evaluates the engagement cost-accounting record
- **THEN** the adoption documentation states that it records local timing and identity events only, carries no prompt text, tokens or cost, is committed only in the project's own repository, and is not evidence about harness effects

## ADDED Requirements

### Requirement: Local engagement cost-accounting events

ATeam SHALL record turn-boundary, approval-outcome and handoff events as per-session timestamped JSONL files appended under the repository's version-controlled `metrics/` directory, keyed by the session, agent, branch and head commit identities ATeam already holds. Events SHALL NOT contain prompt text, token counts or currency amounts, and no event data SHALL leave the project's own git remote.

#### Scenario: Turn boundaries recorded by default

- **WHEN** a session-start or turn-end hook event runs in a repository with recording enabled
- **THEN** one event with timestamp, session, agent, branch, head SHA and mode appends to the metrics log
- **AND** a failing append leaves the hook's output and exit status unchanged

#### Scenario: Approval and handoff events

- **WHEN** a board approval succeeds or a handoff checkpoint writes
- **THEN** one event appends naming the change and approver, or the session, branch and checkpoint SHA

#### Scenario: Recording disabled

- **WHEN** the documented off switch is set in state
- **THEN** no events append, and existing behavior is unchanged

#### Scenario: No content, cost or egress

- **WHEN** any event is written
- **THEN** no prompt text, token count or currency amount appears in the log, the files live only under the version-controlled `metrics/` directory, and nothing is sent to any service outside the project's own git remote

### Requirement: Stats rollup command

`ateam stats` SHALL read the metrics files under the repository's `metrics/` directory and print one JSON object rolling events up per session — turn counts, durations, approvals and handoffs — and SHALL NOT write any file. A repository with no metrics files or no events SHALL print an empty rollup and exit 0. `ateam stats --help` SHALL print usage and exit 0 with no other effect, and top-level usage SHALL name the command.

#### Scenario: Rollup with events

- **WHEN** `ateam stats` runs after recorded turns, approvals and handoffs
- **THEN** it prints per-session rollups with turn counts, durations, approval counts and handoff counts, and writes no files

#### Scenario: Rollup without metrics

- **WHEN** `ateam stats` runs in a repository with no metrics files, or with empty ones
- **THEN** it prints an empty rollup with non-null empty shapes and exits 0

#### Scenario: Help on the command

- **WHEN** `ateam stats --help` runs
- **THEN** it prints usage naming the command's flags and exits 0, contacts no forge, and writes no files