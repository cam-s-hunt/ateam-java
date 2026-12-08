## MODIFIED Requirements

### Requirement: Attached test citations

Every supported Go or Vitest test declaration SHALL have an immediately preceding comment group containing one or more `// spec: <path>#Requirement: <exact title>` or `// spec: <capability> / <exact title>` lines. Every citation SHALL be validated. Missing attribution and source parse failures SHALL fail the gate.

#### Scenario: Declaration selection and attachment

- **WHEN** the checker scans source files
- **THEN** the following selection and attachment rules apply:

`ateam test-spec` SHALL parse repository Go `_test.go` files independent of build tags, selecting top-level Test and Fuzz functions using Go's name convention and executable Example functions using Go's output-comment convention. TestMain, helpers, methods, benchmarks, and functions inside source strings SHALL NOT be treated as test declarations. Generated test sources SHALL have the same requirements as handwritten sources. Nested Go subtests SHALL inherit the enclosing test's references.

Vitest declarations in `.test` and `.spec` files with `.ts`, `.tsx`, `.js`, `.jsx`, `.mts`, `.cts`, `.mjs`, or `.cjs` extensions SHALL be parsed using TypeScript's syntax tree. Direct imports of `it` and `test`, their imported aliases, namespace calls, unbound global `it`/`test`, supported modifiers, and parameterized/conditional declarations SHALL be checked individually. Suite citations SHALL NOT substitute for test citations. Recognized but unsupported dynamic aliases or call forms SHALL fail closed. Arbitrary wrapper modules, other frameworks, and runtime expansions of parameterized cases are outside this gate's support and SHALL be documented.

Every selected declaration SHALL have an immediately preceding comment group containing one or more `// spec: <path>#Requirement: <exact title>` or `// spec: <capability> / <exact title>` lines. A blank line between the comment group and declaration SHALL prevent attachment. Every citation SHALL be validated, including malformed citations next to valid ones. Other prose comments MAY coexist; block comments do not count as citation lines. Source parse failures SHALL produce errors rather than partial acceptance.

#### Scenario: Attribution missing or detached

- **WHEN** a supported test has no attached citation or a blank line separates its citation from its declaration
- **THEN** the gate reports its location and fails

#### Scenario: Aliases and fixture strings

- **WHEN** a Vitest import alias invokes a test and a Go source string contains a fake Test function
- **THEN** the alias invocation requires attribution and the source string does not create a test declaration

#### Scenario: Module and CommonJS test extensions

- **WHEN** uncited tests sit in `a.test.mts`, `b.spec.cts`, `c.test.mjs`, and `d.spec.cjs`
- **THEN** the checker reports each missing citation

### Requirement: Deterministic discovery and verification

The checker SHALL discover supported sources offline and return deterministic sorted diagnostics. Verification SHALL propagate attribution failures. Infrastructure failures and cancellation SHALL prevent a successful result.

#### Scenario: Discovery scope and command contract

- **WHEN** the checker is invoked
- **THEN** the following scope and execution rules apply:

The checker SHALL walk the repository offline, including untracked supported test sources, and sort diagnostics by repository-relative path, line, and message. It SHALL exclude dependency/worktree metadata directories `.git`, `.worktrees`, `node_modules`, `vendor`, `.svelte-kit`, `.enjoy-logs`, Cargo `target` at any depth (a `target` directory holding `CACHEDIR.TAG` or beside a `Cargo.toml`; any other `target` is walked), and repository outputs `ui/build`, `internal/web/dist`, `coverage`, `bin`, `.ateam`. A symlink source SHALL be rejected; directory symlinks SHALL NOT be followed. Fixture source strings are not declarations; supported test files under testdata are not exempt. A tree with no supported tests MAY succeed without asserting coverage of unsupported languages.

The CLI SHALL return 0 for valid discovered tests, 1 for attribution/source errors, and 2 for invocation or scan infrastructure failure. Cancellation SHALL stop checking. Go-only and Rust repositories SHALL require no Node runtime or Rust toolchain; Vitest scanning SHALL require Node and a TypeScript installation found, for each test file, at `node_modules/typescript` in that file's directory or a parent directory no higher than the repository root, taking the path as written so a symlinked `node_modules` inside the root counts; `NODE_PATH`, global folders and directories above the root SHALL NOT be consulted. `task test:spec` SHALL execute the checker and scanner regression fixtures, and `task verify` SHALL invoke `test:spec` without suppressing failures.

#### Scenario: Stable diagnostics

- **WHEN** the same repository tree is checked twice
- **THEN** the same sorted diagnostics are returned

#### Scenario: Verification refuses missing attribution

- **WHEN** a supported unattributed test is added to the tree
- **THEN** test:spec and verify fail

#### Scenario: Non-Cargo target directory

- **WHEN** an uncited supported test lies under a `target` directory that holds no `CACHEDIR.TAG` and has no `Cargo.toml` beside it, such as `internal/target/target_test.go`
- **THEN** the checker reports its missing citation, while tests under a `target` holding `CACHEDIR.TAG` or beside a `Cargo.toml` are not discovered

#### Scenario: TypeScript found per package layout

- **WHEN** TypeScript is installed only at the repository root, only in `ui/`, or in an npm workspace at the root or in the member, and tests sit in that package
- **THEN** the checker scans those tests without a copy under `ui/`

#### Scenario: Unreachable TypeScript or Node

- **WHEN** a test file has no `node_modules/typescript` between its directory and the repository root, including when one exists only above the root, or `node` is not on the PATH
- **THEN** the checker exits 2 naming the test file's nearest `package.json` directory, or that `node` is not on the PATH
