# slug Specification

## Purpose

Title slugs and initials for the TypeScript workspace adoption fixture that ATeam runs in CI.

## Requirements

### Requirement: Title slugs

A slug SHALL be the lower-cased words of a title joined by single hyphens, with every other character dropped.

#### Scenario: Punctuation and spacing

- **WHEN** a title has surrounding spaces, punctuation and repeated spaces
- **THEN** its slug has one hyphen between words and none at either end

### Requirement: Initials

The initials of a name SHALL be the upper-cased first letter of each of its words.

#### Scenario: Repeated spaces

- **WHEN** a name has repeated spaces between words
- **THEN** each word contributes one letter
