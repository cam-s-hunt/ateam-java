# counter Specification

## Purpose

A click counter for the SvelteKit adoption fixture that ATeam runs in CI.

## Requirements

### Requirement: Counter

The counter SHALL show its starting count and SHALL add one each time its button is clicked.

#### Scenario: Click adds one

- **WHEN** the button is clicked once from a start of zero
- **THEN** the counter shows one
