## ADDED Requirements

### Requirement: Java test declarations

The checker SHALL parse repository `.java` files outside excluded directories without a JDK. A method whose annotation stack holds `Test`, `ParameterizedTest`, `RepeatedTest`, `TestFactory` or `TestTemplate`, matched by last name segment, SHALL need the same attached citations as Go tests. Literals and comments SHALL NOT create declarations, and unterminated forms SHALL fail closed.

#### Scenario: JUnit 4 and JUnit 5 tests

- **WHEN** `@Test`, `@org.junit.Test` and `@ParameterizedTest` methods appear with and without an attached citation, one with Javadoc and `@DisplayName` between its citation and the method
- **THEN** cited tests pass, annotations, Javadoc and block comments inside the stack do not detach the citation, and uncited or dangling citations fail at their locations

#### Scenario: Forms not discovered

- **WHEN** a method is marked only by a custom annotation that is itself meta-annotated with `@Test`, or is a JUnit 3 `testX()` method
- **THEN** it is not a declaration, and the adoption guide names both forms as undetected

#### Scenario: Java fixture text

- **WHEN** a text block, string literal or comment contains `@Test void fake()`
- **THEN** no test declaration is created

#### Scenario: Unterminated text block

- **WHEN** a `.java` file opens a `"""` text block that never closes
- **THEN** the checker reports a parse failure for that file and exits nonzero

## MODIFIED Requirements

### Requirement: Deterministic discovery and verification

The checker SHALL discover supported sources offline and return deterministic sorted diagnostics. Verification SHALL propagate attribution failures. Infrastructure failures and cancellation SHALL prevent a successful result.

#### Scenario: Discovery scope and command contract

- **WHEN** the checker is invoked
- **THEN** the following scope and execution rules apply:

The checker SHALL walk the repository offline, including untracked supported test sources, and sort diagnostics by repository-relative path, line, and message. It SHALL exclude dependency/worktree metadata directories `.git`, `.worktrees`, `node_modules`, `vendor`, `.svelte-kit`, `.enjoy-logs`, Cargo `target` at any depth (a `target` directory holding `CACHEDIR.TAG` or beside a `Cargo.toml`; any other `target` is walked; a `target` beside `pom.xml` is Maven output and skipped too), Gradle output (any `.gradle` directory, and a `build` directory beside `build.gradle`, `build.gradle.kts`, `settings.gradle` or `settings.gradle.kts`), each path listed as `path =` in the root `.gitmodules`, and repository outputs `ui/build`, `internal/web/dist`, `coverage`, `bin`, `.ateam`. A symlink source SHALL be rejected; directory symlinks SHALL NOT be followed. Fixture source strings are not declarations; supported test files under testdata are not exempt. A tree with no supported tests MAY succeed without asserting coverage of unsupported languages.

The CLI SHALL return 0 for valid discovered tests, 1 for attribution/source errors, and 2 for invocation or scan infrastructure failure. Cancellation SHALL stop checking. Go-only, Rust and Java repositories SHALL require no Node runtime, Rust toolchain or JDK; Vitest scanning SHALL require Node and the adopting repository's TypeScript installation at `ui/node_modules/typescript`. `task test:spec` SHALL execute the checker and scanner regression fixtures, and `task verify` SHALL invoke `test:spec` without suppressing failures.

#### Scenario: Stable diagnostics

- **WHEN** the same repository tree is checked twice
- **THEN** the same sorted diagnostics are returned

#### Scenario: Verification refuses missing attribution

- **WHEN** a supported unattributed test is added to the tree
- **THEN** test:spec and verify fail

#### Scenario: Non-Cargo target directory

- **WHEN** an uncited supported test lies under a `target` directory that holds no `CACHEDIR.TAG` and has no `Cargo.toml` beside it, such as `internal/target/target_test.go`
- **THEN** the checker reports its missing citation, while tests under a `target` holding `CACHEDIR.TAG` or beside a `Cargo.toml` are not discovered

#### Scenario: Submodules and Java build output

- **WHEN** uncited JUnit tests lie under a path listed in the root `.gitmodules`, under `x/build/` beside `x/build.gradle`, and under `y/target/` beside `y/pom.xml`, and another lies under a `build` directory with no Gradle script beside it
- **THEN** only the last is reported
