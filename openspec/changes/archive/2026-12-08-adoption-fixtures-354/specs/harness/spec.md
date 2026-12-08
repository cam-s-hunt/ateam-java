## ADDED Requirements

### Requirement: Adoption fixtures and browser checks in CI

CI on both forges SHALL run the board's Playwright journeys in `Verify` and the committed adoption fixtures under `testdata/adoption/` in an `Adoption` job on Node 22 and Node 24, and `Required` SHALL need both jobs. Each fixture run SHALL use a temporary repository with no remote and no inherited forge credentials, and SHALL fail unless the fixture's own `verify` passes and each negative case fails with its expected message.

#### Scenario: Fixture checks and their negative cases

- **WHEN** `task adoption:check` runs a fixture tree
- **THEN** it installs with `npm ci`, runs `ateam init` and the tree's `task verify`, and fails unless removing a test's citation and citing a missing Requirement each fail `ateam test-spec` naming the test or heading, and a broken behaviour fails the named test

#### Scenario: Brownfield files survive initialization

- **WHEN** `ateam init` runs without `--force` in the brownfield fixture
- **THEN** the SHA-256 of its `AGENTS.md`, `package.json`, `package-lock.json` and scripts match their values before initialization

#### Scenario: Browser and fixture failures change the required result

- **WHEN** a board journey or a fixture check fails on a non-draft pull request
- **THEN** `Verify` or `Adoption` fails, `Required` fails, and the job uploads the Playwright traces or the kept fixture tree; on a draft both jobs are skipped under `(draft, skipped)` names
