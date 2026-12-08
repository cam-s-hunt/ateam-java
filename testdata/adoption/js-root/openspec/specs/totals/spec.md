# totals Specification

## Purpose

Order totals for the plain JavaScript adoption fixture that ATeam runs in CI.

## Requirements

### Requirement: Order totals

The total SHALL be the sum of the amounts of every line not marked void.

#### Scenario: Void lines are skipped

- **WHEN** an order has a void line
- **THEN** its amount is not counted
