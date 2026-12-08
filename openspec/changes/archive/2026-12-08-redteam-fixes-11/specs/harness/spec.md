## MODIFIED Requirements

### Requirement: OpenSensorHub driver profile

A repository whose committed team settings name the `osh` profile SHALL receive the `osh-driver`, `osh-node` and `osh-consys` agent skills and their client adapters from `ateam init`, checked by `ateam doctor` like every canonical skill. A repository naming no profile SHALL receive unchanged initialization output, an unknown profile name SHALL fail `ateam doctor --check`, and a repository whose settings drop the profile while its skills remain SHALL fail it too, naming each one.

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

#### Scenario: Profile dropped, skills left

- **WHEN** `ateam init` ran with `"profiles": ["osh"]` and the setting is then removed
- **THEN** `ateam doctor --check` exits 1 naming each remaining OSH skill and suggesting its removal, and deletes nothing

## ADDED Requirements

### Requirement: Claude pre-compact output

For `--agent claude`, `ateam hook --event pre-compact` SHALL still save its checkpoint and SHALL print the same output as an event with no context, because Claude Code rejects `hookSpecificOutput` for `PreCompact` and would use plain stdout as compaction instructions. The session-start hook that follows compaction restores the handoff as context.

#### Scenario: Claude pre-compact

- **WHEN** `ateam hook --event pre-compact --agent claude` runs with a handoff to save
- **THEN** `.ateam/state.json` holds the checkpoint and stdout matches the no-context output, with no `hookSpecificOutput` and no checkpoint text
