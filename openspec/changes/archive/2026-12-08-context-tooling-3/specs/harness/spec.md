## ADDED Requirements

### Requirement: Context-reduction tooling guidance

The documentation SHALL state, for each context-reduction tool and Claude Code setting the owner has reviewed, whether ATeam generates it, documents it as a per-person opt-in, or does not adopt it, with the reason. `ateam init` SHALL NOT install third-party tools, edit user-scope agent settings, or write a variable that project settings ignore or that has no effect on the models ATeam's review tiers list.

#### Scenario: Per-person opt-ins

- **WHEN** a reader looks up Code Mode, rtk or Context7
- **THEN** the guide shows the user-scope setup, its limits, and the version it was checked against, and no generated project file sets it

#### Scenario: Omitted settings

- **WHEN** a reader looks up the adaptive-thinking switch, the LSP-tool switch, the Explore variable or gortex
- **THEN** the guide names it as not adopted and gives the reason

## MODIFIED Requirements

### Requirement: Default client context compaction limits

ATeam initialization SHALL scaffold the context and compaction defaults specified below into newly created client configurations while preserving pre-existing client files unchanged. Parity checks SHALL validate configured fields, reject out-of-range or non-numeric values, and permit valid custom or omitted fields in preserved configurations.

#### Scenario: Newly initialized repository context limits

- **WHEN** `ateam init` creates `.claude/settings.json`, `.codex/config.toml`, and `.gemini/settings.json` in a repository without pre-existing client configs
- **THEN** `.claude/settings.json` sets `autoCompactWindow` to `500000` and `env.ENABLE_TOOL_SEARCH` to `"true"`, `.codex/config.toml` sets top-level `model_context_window = 500000` and `model_auto_compact_token_limit = 450000`, and `.gemini/settings.json` sets `model.chatCompression.contextPercentageThreshold` to `0.5`

#### Scenario: Invalid configured context limit rejected by parity check

- **WHEN** a project client configuration specifies a non-positive or out-of-range context limit (such as `autoCompactWindow < 100000` or `> 1000000`, `model_auto_compact_token_limit > model_context_window`, `contextPercentageThreshold` outside `(0, 1]`, or `env.ENABLE_TOOL_SEARCH` other than `true`, `false`, `auto` or `auto:N` with integer N from 0 to 100)
- **THEN** `CheckParity` reports a violation naming the file and field
