## ADDED Requirements

### Requirement: Antigravity names read as gemini

ATeam SHALL read `agy` and `antigravity`, in any case, as the review name `gemini` wherever it reads a review agent name: an `agent:model:effort` run argument, an `implemented-by:` or `reviewed-by:` line, and a review record. Policy keys and effort bands SHALL stay `gemini`, and everything ATeam prints SHALL name `gemini`. Any other name SHALL still be refused.

#### Scenario: Run argument alias

- **WHEN** a run is given as `agy:gemini-4-neon:xhigh` or `antigravity:gemini-4-neon:xhigh`
- **THEN** it parses to the same run as `gemini:gemini-4-neon:xhigh`, ranks the same by tier and band, and counts as the same agent under `cross_provider`

#### Scenario: Record line alias

- **WHEN** a pull request's `reviewed-by:` line or review record names `agy (...)` or `antigravity (...)`
- **THEN** the merge check reaches the same result it reaches for the same line naming `gemini (...)`

#### Scenario: Unknown name refused

- **WHEN** a run is given as `agyx:gemini-4-neon:xhigh` or a `reviewed-by:` line names an agent other than claude, codex, gemini or an alias
- **THEN** it is refused as today
