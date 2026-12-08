# Proposal: host-capacity-656
Approved-by:
Judged-by: codex (gpt-6-astra, medium) sha256:6df04bd9fa75

## Track

`design`: it adds a spec Requirement and three per-machine environment settings that the shipped `coordinate` skill reads in adopting repositories. It touches no gate file: the reviewer launch in `.agents/hosts/herdr.toml` stays as it is (design D2).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **D1. The coordinator runs the check itself, from its skill text** (recommended). Before each launch it counts its own live sessions and reads free disk with two ordinary shell commands; ateam gains no new command. The other option is an ateam command printing one `ok` or `hold` line, with tested thresholds but new code during the feature freeze.
- **D2. Two limits only: how many sessions, and free disk** (recommended). The coordinator reads one list of its own sessions, closes finished helpers first, then caps its live developer, judge and reviewer sessions together, caps reviewers lower, and holds every launch while free disk is under a floor. Developers never take the last free slot: one always stays open for a judge or reviewer, and free slots go first to helpers that work already started is waiting on. It does not read load average or memory pressure, which swing second to second and (memory) have no portable command. The other option checks all four.
- **D3. Defaults come from the machine, and you can change them per machine** (recommended). All sessions: one per CPU core (10 on your Mac). Reviewers: a quarter of the cores, at least one (2 here). Free disk floor: 10 GiB, a starting guess, not a measured safe value. Each has an environment override for that machine only, never a committed setting; an override that is not a whole number above zero is ignored and the default used. The other option keeps the issue's 20 GiB floor, which would hold every launch on your Mac today (17.8 GiB free on 2026-12-07).
- **D4. Held, never dropped or stopped** (recommended). At a limit the coordinator starts nothing new, names each held launch and why in its next message to you, and retries at its next wake-up. When no running session can free a slot (for example every slot holds a developer waiting for a judge, or a limit is set too low for a developer and its helper), it tells you it is stuck on capacity and what would unstick it (raise the limit on this machine, or end a session yourself) instead of retrying forever. It never stops a running session to make room.
- **D5. Finished judges, reviewers and developers are closed; a reviewer that asked for changes is kept** (recommended). Once a judge's ruling is posted, its wake-up has arrived and its terminal has gone idle, the coordinator ends and removes that terminal. A reviewer is closed the same way once it approves or its pull request closes; a reviewer that asked for changes stays open so the same reviewer reviews the fixes, as today. A developer session is closed once it has told the coordinator its work is closed (its pull request merged and its worktree removed); no other developer session is closed. This is the option you chose on 2026-12-07, replacing the judge-approved one that never closed developers. The other option leaves closing to you.

## Why

#656: on 2026-12-06 the v0.4.15 run had 11 developers, 17 judges (15+ already finished) and 4 reviewers live on a 10-core host; load reached 11.2 and disk 95% used. Nothing in the coordinate skill or contract tells the coordinator to look or to clean up.

## What Changes

1. `.agents/skills/coordinate/SKILL.md`: a pre-launch capacity check in § 2 (developers), § 3 (reviewers) and Hold-my-beer (judges); the held-launch and capacity-deadlock lines in § 4; the close-out after a ruling or a reviewer's last record.
2. `.agents/contracts/coordinator.md`: one sentence: hold at capacity, keep a slot for helpers, name a capacity deadlock, never stop a running session, close finished helpers.
3. `docs/hosts.md`: the three overrides and their defaults.
4. A spec Requirement and a template test on the shipped text.

## Scope & Non-Goals

- **In-bounds:** the files above and `internal/bootstrap/coordinator_test.go`.
- **Non-goals:** a Go capacity command; a `role=reviewer` label on reviewer launches (gate file); trimming the Go build cache (the disk floor only holds launches); hosts other than herdr get only the disk floor until they have a session list.

## Definition of Done

- Skill, contract and docs agree; `ateam doctor --check` parity green; the template test fails against today's text (mutation detection recorded).
- `task verify` green; change archived per the Close rule.
