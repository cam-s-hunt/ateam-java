# test-attribution Specification

## Purpose

Require machine-readable links from supported test declarations to the behavioral requirements they claim to prove. Deterministic resolution checks attribution; semantic coverage remains independent review responsibility.
## Requirements
### Requirement: Attached test citations

Every supported Go, Vitest or Playwright test declaration SHALL have an immediately preceding comment group containing one or more `// spec: <path>#Requirement: <exact title>` or `// spec: <capability> / <exact title>` lines. Every citation SHALL be validated. Missing attribution and source parse failures SHALL fail the gate.

#### Scenario: Declaration selection and attachment

- **WHEN** the checker scans source files
- **THEN** the following selection and attachment rules apply:

`ateam test-spec` SHALL parse repository Go `_test.go` files independent of build tags, selecting top-level Test and Fuzz functions using Go's name convention and executable Example functions using Go's output-comment convention. TestMain, helpers, methods, benchmarks, and functions inside source strings SHALL NOT be treated as test declarations. Generated test sources SHALL have the same requirements as handwritten sources. Nested Go subtests SHALL inherit the enclosing test's references.

Vitest declarations in `.test` and `.spec` files with `.ts`, `.tsx`, `.js`, `.jsx`, `.mts`, `.cts`, `.mjs`, or `.cjs` extensions SHALL be parsed using TypeScript's syntax tree. Direct imports of `it` and `test`, their imported aliases, namespace calls, unbound global `it`/`test`, supported modifiers, and parameterized/conditional declarations SHALL be checked individually. Suite citations SHALL NOT substitute for test citations. Recognized but unsupported dynamic aliases or call forms SHALL fail closed. Playwright declarations in the same files SHALL be checked individually: `test(title, fn)` and its `only`, `skip`, `fixme` and `fail` forms with a title and a function (an optional details object between them), where `test` is imported from `@playwright/test` by named, aliased, default or namespace import. `describe`, hooks, `step`, `use`, `info`, `setTimeout`, `expect` and annotation calls without a title and function (`test.skip()`, `test.fixme(condition, reason)`, `test.slow()`) SHALL NOT be declarations; another member call on a Playwright `test` SHALL fail closed. A binding whose value is a Vitest or Playwright `test` with one or more `.extend(...)` calls applied, declared in the same file or exported by a repository-relative module the test file imports directly (one hop, also when that module re-exports the framework `test` unchanged), SHALL be treated as that framework's `test`. Any other `test` or `it` imported by name or default from a module that is neither `vitest` nor `@playwright/test`, including other test runners, packages, path aliases, modules outside the repository and modules more than one hop away, SHALL fail closed with an unsupported test wrapper diagnostic at the import. Runtime-built wrappers, `mergeTests`, `export *` and runtime expansions of parameterized cases are outside this gate's support and SHALL be documented.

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

#### Scenario: Playwright declarations and annotations

- **WHEN** a `.spec.ts` file imports `test` from `@playwright/test` (named, aliased, default or namespace) and calls `test('a', fn)`, `test.only('b', fn)`, `test.fixme('c', { tag: '@x' }, fn)` inside nested `test.describe` blocks, alongside `test.beforeEach(fn)`, `test.step('s', fn)`, `test.skip(cond, 'reason')`, `test.slow()` and a helper `run('d', fn)`
- **THEN** exactly `a`, `b` and `c` require citations, and a call to an unknown member such as `test.each(...)` fails closed

#### Scenario: Extended test fixtures

- **WHEN** a test calls `test('a', fn)` where `test` is `base.extend(...)` (or a chain of `.extend`) in the same file, or is imported from a repository-relative `./fixtures` module that exports such a binding or re-exports the framework `test`
- **THEN** the call requires a citation, for Playwright and Vitest alike

#### Scenario: Unsupported test wrapper

- **WHEN** a test file imports `test` or `it` from `node:test`, a package, a path alias, a relative module whose export is not an extended framework `test`, or a module that itself imports the extended `test` from another file
- **THEN** the gate reports "unsupported test wrapper" at that import and fails

### Requirement: Safe requirement resolution

Every citation SHALL resolve exactly one requirement heading in an allowed repository specification. Unsafe paths, malformed citations, missing or ambiguous headings, and unreadable targets SHALL fail validation.

#### Scenario: Reference grammar and boundaries

- **WHEN** the checker resolves a citation
- **THEN** the following target rules apply:

Each citation SHALL either be `<path>#Requirement: <title>`, resolving `### Requirement: <title>` in `openspec/specs/<capability>/spec.md` or `openspec/changes/<change>/specs/<capability>/spec.md`, or the shorthand `<capability> / <title>` (where `<capability>` is a single path segment without `/` or `#`), resolving `### Requirement: <title>` in `openspec/specs/<capability>/spec.md` first and, when absent or not found there, across non-archived `openspec/changes/<change>/specs/<capability>/spec.md`. Archived changes SHALL NOT be accepted. Paths SHALL be normalized repository-relative paths, without absolute paths, traversal, backslashes, or symlink escape. Missing files, missing or duplicate headings, malformed citations, and unreadable targets SHALL fail the gate. Moving an in-flight requirement during archival SHALL require updating path citations in the same change.

#### Scenario: Capability shorthand resolution

- **WHEN** a test carries `// spec: <capability> / <title>`
- **THEN** the checker accepts it when `### Requirement: <title>` appears once outside code fences in `openspec/specs/<capability>/spec.md`, or when absent there appears once across non-archived `openspec/changes/*/specs/<capability>/spec.md`, and fails when it resolves zero or multiple times or only under `openspec/changes/archive/`

#### Scenario: Multiple requirements

- **WHEN** a test has two attached citations that each resolve uniquely
- **THEN** both are accepted

#### Scenario: Unresolved or unsafe target

- **WHEN** a citation names a missing or duplicate heading, a heading inside a code fence, or a path escaping the repository
- **THEN** validation fails at the citation location

### Requirement: Deterministic discovery and verification

The checker SHALL discover supported sources offline and return deterministic sorted diagnostics. Verification SHALL propagate attribution failures. Infrastructure failures and cancellation SHALL prevent a successful result.

#### Scenario: Discovery scope and command contract

- **WHEN** the checker is invoked
- **THEN** the following scope and execution rules apply:

The checker SHALL walk the repository offline, including untracked supported test sources, and sort diagnostics by repository-relative path, line, and message. It SHALL exclude dependency/worktree metadata directories `.git`, `.worktrees`, `node_modules`, `vendor`, `.svelte-kit`, `.enjoy-logs`, Cargo `target` at any depth (a `target` directory holding `CACHEDIR.TAG` or beside a `Cargo.toml`; any other `target` is walked; a `target` beside `pom.xml` is Maven output and skipped too), Gradle output (any `.gradle` directory, and a `build` directory beside `build.gradle`, `build.gradle.kts`, `settings.gradle` or `settings.gradle.kts`), each path listed as `path =` in the root `.gitmodules`, and repository outputs `ui/build`, `internal/web/dist`, `coverage`, `bin`, `.ateam`. A symlink source SHALL be rejected; directory symlinks SHALL NOT be followed. Fixture source strings are not declarations; supported test files under testdata are not exempt. A tree with no supported tests MAY succeed without asserting coverage of unsupported languages.

The CLI SHALL return 0 for valid discovered tests, 1 for attribution/source errors, and 2 for invocation or scan infrastructure failure. Cancellation SHALL stop checking. Go-only, Rust and Java repositories SHALL require no Node runtime, Rust toolchain or JDK; Vitest scanning SHALL require Node and a TypeScript installation found, for each test file, at `node_modules/typescript` in that file's directory or a parent directory no higher than the repository root, taking the path as written so a symlinked `node_modules` inside the root counts; `NODE_PATH`, global folders and directories above the root SHALL NOT be consulted. `task test:spec` SHALL execute the checker and scanner regression fixtures, and `task verify` SHALL invoke `test:spec` without suppressing failures.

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

#### Scenario: TypeScript found per package layout

- **WHEN** TypeScript is installed only at the repository root, only in `ui/`, or in an npm workspace at the root or in the member, and tests sit in that package
- **THEN** the checker scans those tests without a copy under `ui/`

#### Scenario: Unreachable TypeScript or Node

- **WHEN** a test file has no `node_modules/typescript` between its directory and the repository root, including when one exists only above the root, or `node` is not on the PATH
- **THEN** the checker exits 2 naming the test file's nearest `package.json` directory, or that `node` is not on the PATH

### Requirement: AIP scenario directive

The checker SHALL accept an attached comment whose raw text starts with `//aip:verifies` as a citation carrying one or more space-separated scenario IDs, each resolved against a `#### Scenario: <ID>` header (the ID followed by a space or end of line) outside code fences in a canonical `openspec/specs/*/spec.md` or in-flight `openspec/changes/*/specs/*/spec.md`, never an archived change. The `spec:` citation form SHALL keep its behaviour.

#### Scenario: Known scenario IDs

- **WHEN** a test carries `//aip:verifies DEV-001.1 DEV-001.2` and a canonical or in-flight spec declares both scenario headers
- **THEN** the checker accepts that test's attribution

#### Scenario: Unknown, archived, or malformed directive

- **WHEN** a directive names an ID no canonical or in-flight spec declares (including one declared only under `openspec/changes/archive/`), names no IDs, or is written `// aip:verifies` with a space
- **THEN** the checker reports a diagnostic at the comment line and exits nonzero

### Requirement: Diff-scoped attribution

`ateam test-spec --base <ref>` SHALL report a missing or malformed citation only for a supported test whose span (attached comments through its last line) contains a line changed between the merge base of `<ref>` and the working tree, or that lies in an untracked file. Unresolved target and source parse diagnostics SHALL apply to all discovered tests; unsupported test wrappers only to changed or untracked files. Without `--base` every discovered test SHALL be checked.

#### Scenario: Legacy tests outside the diff

- **WHEN** a repository has uncited tests at `<ref>` and the working tree adds one cited test
- **THEN** `ateam test-spec --base <ref>` exits 0

#### Scenario: Untouched malformed citation outside the diff

- **WHEN** an unchanged test at `<ref>` carries a malformed `// spec:` line or spaced `// aip:verifies` line and the working tree changes another test
- **THEN** `ateam test-spec --base <ref>` does not report the unchanged test's malformed citation, while editing that test or running without `--base` reports it

#### Scenario: New or edited uncited test

- **WHEN** the working tree adds an uncited test, adds an untracked file containing one, or edits a line inside an uncited test that exists at `<ref>`
- **THEN** `ateam test-spec --base <ref>` exits 1 and names each such test

#### Scenario: Broken citation outside the diff

- **WHEN** an unchanged test cites a requirement heading that no longer resolves
- **THEN** `ateam test-spec --base <ref>` exits 1 and names that citation

#### Scenario: Unresolvable base

- **WHEN** `<ref>` is unknown, the root is not a git work tree, or the clone is too shallow to hold the merge base of `<ref>` and `HEAD`
- **THEN** `ateam test-spec --base <ref>` exits 2 naming the ref and how to fetch it, and reports no diagnostics, never falling back to a full or empty scope

#### Scenario: Unsupported wrapper outside the diff

- **WHEN** an unchanged file at `<ref>` imports `test` from `node:test` and the working tree changes another file
- **THEN** `ateam test-spec --base <ref>` does not report that import, while changing any line of that file or running without `--base` reports it

### Requirement: Rust test declarations

The checker SHALL parse repository `.rs` files outside excluded directories and `target`, independent of Cargo workspace membership, without a Rust toolchain. Functions whose attribute stack holds a supported test attribute SHALL need the same attached citations as Go tests, with attributes and `///` doc comments allowed inside the stack. Unsupported forms SHALL fail closed.

#### Scenario: Inline and integration Rust tests

- **WHEN** `#[test]` and `#[tokio::test]` functions appear in a `#[cfg(test)] mod tests` block and in a `tests/` file, each with and without an attached citation
- **THEN** cited tests pass, uncited and dangling citations fail at their locations, and copies under `target` are ignored

#### Scenario: Rust fixture strings

- **WHEN** a raw string or comment contains `#[test] fn fake()`
- **THEN** no test declaration is created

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

### Requirement: Submodule exclusion needs a checkout

A path listed as `path =` in the root `.gitmodules` SHALL count as a submodule for the checker's and the `ateam state debt` scan's exclusions only when it holds a `.git` entry, as git's own submodule checkouts do. A listed path without one, or one that is absolute or leaves the repository, SHALL be walked like any other directory.

#### Scenario: Listed folder that is not a checkout

- **WHEN** `.gitmodules` lists `lib`, `lib/` holds an uncited JUnit test, and `lib/.git` does not exist
- **THEN** the checker reports the uncited test

#### Scenario: Checked-out submodule

- **WHEN** `.gitmodules` lists `lib` and `lib/.git` exists as a file or a directory
- **THEN** tests and shortcuts under `lib/` are not reported

#### Scenario: Listed path outside the repository

- **WHEN** `.gitmodules` lists `../other` or an absolute path
- **THEN** that entry excludes nothing

### Requirement: Java line terminators and identifiers

The Java scanner SHALL end a `//` comment at a carriage return, a line feed, or both, as the Java language does, and SHALL ignore identifier-ignorable characters (Java's `Character.isIdentifierIgnorable`) when it reads an annotation name, so a form `javac` compiles as a test cannot escape attribution. Unicode escapes stay undecoded, as documented.

#### Scenario: Comment ended by a carriage return

- **WHEN** a `.java` file has `// note` followed by a lone carriage return and then an uncited `@Test` method
- **THEN** the checker reports the uncited test

#### Scenario: Ignorable character inside an annotation name

- **WHEN** an uncited method is annotated `@Te` U+200C `st`
- **THEN** the checker reports it as an uncited test

