## MODIFIED Requirements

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
