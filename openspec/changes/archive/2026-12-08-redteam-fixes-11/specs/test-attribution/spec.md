## ADDED Requirements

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
