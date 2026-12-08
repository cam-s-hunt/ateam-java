## ADDED Requirements

### Requirement: Coordinator host capacity

The shipped `coordinate` skill SHALL, before starting any developer, judge or reviewer run, close finished helpers, then check its live sessions against a session cap, its live reviewers against a lower reviewer cap, and free disk against a floor. It SHALL hold a launch at a limit rather than drop it, keep a slot for a judge or reviewer, name a capacity deadlock, and never stop a running session or close a developer session before its `closed` handoff.

#### Scenario: A launch at a limit is held and named

- **WHEN** the coordinator would start a run while its live sessions are at the cap, or a reviewer while its live reviewers are at the reviewer cap, or while free disk is under the floor
- **THEN** the shipped skill holds that launch, names it and the limit it met in the next owner message, retries it at the next wake-up, and stops no running session

#### Scenario: One snapshot, helpers before developers

- **WHEN** the coordinator checks capacity under the herdr app
- **THEN** the shipped skill reads one `hc ls --json` snapshot, keeps the entries whose `parent` is the coordinator, and counts them by name (`dev-`, `judge-` and `review-pr-`), since that JSON carries no labels, closes eligible finished helpers first, starts held helpers that started units wait on before any developer, and starts a developer only while one slot under the session cap stays free for a judge or reviewer

#### Scenario: All developers waiting is a named capacity deadlock

- **WHEN** every counted live session is a developer waiting on a judge, a reviewer or the owner and the helper it needs is held at the session cap, or the session cap is below 2
- **THEN** the shipped skill names a capacity deadlock in the owner message with the actions that clear it (raise the cap on that machine, or end a session), stops retrying that launch until the owner answers or a session ends, and stops no session itself

#### Scenario: Overrides are per machine and validated

- **WHEN** `ATEAM_MAX_SESSIONS`, `ATEAM_MAX_REVIEWERS` or `ATEAM_MIN_FREE_GIB` is set in the coordinator's environment
- **THEN** the shipped skill uses it only when it is a whole number of at least 1, and otherwise the machine-derived default (sessions: CPU cores; reviewers: a quarter of the cores, at least one; floor: 10 GiB, a heuristic), and no committed file sets these limits

#### Scenario: Finished helpers are closed

- **WHEN** a judge's ruling has been posted, its wake-up has arrived and its terminal is idle, or a reviewer meets the same three conditions and its latest record approves, its pull request is closed, or it declined further rounds
- **THEN** the shipped skill ends and removes that terminal

#### Scenario: A developer is closed only after its closed handoff

- **WHEN** a developer run has handed off `closed`, its wake-up has arrived and its terminal is idle
- **THEN** the shipped skill ends and removes that terminal, and never ends or removes a developer session that has not handed off `closed`

#### Scenario: A reviewer that requested changes reviews the fixes

- **WHEN** a reviewer posts `Verdict: REQUEST CHANGES`, its wake-up arrives and its terminal goes idle, and the developer then fixes the findings and hands off `ready`
- **THEN** the shipped skill has kept that reviewer's terminal open, counting it toward both caps, and sends the next round to the same session through the `ateam review request --reviewer-session` line
