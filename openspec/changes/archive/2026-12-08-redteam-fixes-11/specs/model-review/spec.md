## ADDED Requirements

### Requirement: Return target checked on every request

`ateam review request` SHALL check every `return_to`, whether from `--return-to` or from the host's environment, against the session grammar before it builds any launch command or tool text, with or without `--reviewer-session`. The grammar SHALL be 1 to 128 of `A-Z a-z 0-9 . _ : -` not starting with `-`; `ateam review notify` and `--reviewer-session` use the same grammar.

#### Scenario: Invalid return target on a fresh request

- **WHEN** `T3CODE_THREAD_ID` or `--return-to` holds `invalid session` and no `--reviewer-session` is given
- **THEN** `ateam review request` exits 2 naming the return target, and prints no command or tool text

#### Scenario: Option-like return target

- **WHEN** a return target starts with `-`
- **THEN** request and notify exit 2 and run nothing
