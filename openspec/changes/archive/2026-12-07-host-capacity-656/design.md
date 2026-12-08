# Design: host-capacity-656

Drafted in the developer run: claude, opus (`claude-opus-5-5`), medium effort.

## Context

- `.agents/skills/coordinate/SKILL.md:18` starts a developer run with the host's launch tool (herdr: `hc run --bg … --label role=developer`) and checks nothing about the host first; it already lists the coordinator's own children with `hc ls --label role=developer`.
- `SKILL.md:22` starts reviewers through `ateam review request --return-to <id> <pr>`, which prints the herdr manifest's launch text, and on `REQUEST CHANGES` passes the developer the `ateam review request --reviewer-session` line; `.agents/skills/review-pr/SKILL.md:35` and `docs/hosts.md:51` send the next round back to that same reviewer session, so a reviewer's record does not end its work.
- `.agents/hosts/herdr.toml:31` names a reviewer terminal `review-pr-{pr}-<S>` and gives it no `role=` label; the file is a gate file (`scripts/gate-files.sh`).
- `SKILL.md:34` starts judges as `judge-<n>-<S>` with `--label role=judge`; nothing ends a judge or reviewer terminal after its comment lands (`grep -rn 'hc kill\|hc rm' .agents docs` finds none).
- `.agents/contracts/coordinator.md:5` lists the owner gates and stop conditions; it names no host limit.
- `AGENTS.md:81` and `docs/adoption.md:207`: per-machine values go in `ATEAM_*` env, not `.agents/ateam.json`; `docs/adoption.md:273` documents `ATEAM_AGY_UNATTENDED`, a skill-only env var no ateam command reads, as precedent.
- `hc ls --help`: `--label K=V` filters, `--json` output; `hc kill <t>` ends a program, `hc rm <t>` removes a finished terminal. On hc 0.1.23 each `hc ls --json` entry carries `address`, `agent`, `cwd`, `name`, `parent`, `state`, `status`, `turn` and `where`, and no labels, even under `--label` (review round 1, PR #711).
- Measured 2026-12-07 on the owner's Mac: `getconf _NPROCESSORS_ONLN` = 10; `df -Pk .` = 18,694,192 KiB (17.8 GiB) free; a worktree with `ui/node_modules` ≈ 71–86 MB; `go env GOCACHE` = 14 GB (25 GB before the 2026-12-06 trim).

## Goals / Non-Goals

- Goals: the coordinator never starts a run past a session cap or under a free-disk floor; admission keeps progress possible; held launches are named to the owner and retried, and a capacity deadlock is named rather than retried forever; finished judge and reviewer terminals, and developer terminals after their `closed` handoff, are closed; a reviewer awaiting fixes is kept.
- Non-goals: an ateam command; stopping running sessions; trimming GOCACHE; labelling reviewer launches.

## Decisions

**D1. Where the check lives (recommended: a).**
(a) Skill text: the coordinator runs `getconf _NPROCESSORS_ONLN`, `df -Pk <repository root>` and its host's session list itself. Cost: two paragraphs and a phrase test; no code. Blast radius: one shipped skill. Forecloses tested thresholds; the arithmetic is the agent's.
(b) `ateam state capacity` printing `capacity: ok` or `capacity: hold <reason>`. Cost: a command, its flags, Go tests with mutation evidence, and shelling out to `hc` for herdr-only counts. Blast radius: new CLI surface for every adopter during the feature freeze. Forecloses nothing; (a) can move to (b) later.
Adopter seam: an adopter's coordinator follows the shipped skill; doing nothing gets the defaults in D3.

**D2. What is counted, and in what order (recommended: a).**
(a) Sessions and free disk, from one `hc ls --json` snapshot per check, filtered to entries whose `parent` is the coordinator and classified by `name`, because the JSON carries no labels: developers `dev-<n>-<S>`, judges `judge-<n>-<S>`, reviewers `review-pr-<n>-<S>` (the names the skill and `herdr.toml` already give them; changing the reviewer's would touch that gate file). Disk is the `df -Pk <repository root>` available column. Admission order: (1) close eligible finished helpers (D5); (2) start held helpers that already-started units wait on, before any developer; (3) start a developer only while live sessions + 1 < the session cap, so one slot stays for a judge or reviewer; (4) a reviewer also needs live reviewers < the reviewer cap. Never exceed a cap. Cost: one list read, one `df`, four ordered rules in text. Forecloses reacting to load spikes.
(b) Also load average and memory pressure. Cost: `uptime` parsing plus macOS-only `memory_pressure`; a reading taken between two verify runs says nothing about the next. On 2026-12-06 memory stayed 68% free.
Without (a)'s reserved slot, ten developers waiting on ten proposal judges hold every slot at ten of ten, and no helper launch can ever free one (judge ruling on PR #711).
Adopter seam: on a host without a session list (cli, Enjoy), only the disk floor applies; the skill says so.

**D3. Defaults and overrides (recommended: a).**
(a) Sessions = cores (`getconf _NPROCESSORS_ONLN`); reviewers = cores / 4 rounded down, at least 1; disk floor 10 GiB; overrides `ATEAM_MAX_SESSIONS`, `ATEAM_MAX_REVIEWERS`, `ATEAM_MIN_FREE_GIB`. Each override counts only when it is a whole number of at least 1 (digits only); any other value, or none, uses the default. These are heuristic starting values: one verify's GOCACHE growth is unmeasured, so the 10 GiB floor is not a proven safe margin. Cost: one docs paragraph. They tune one host's resources, not a team workflow or merge gate, so env is the right place (AGENTS.md § 3) and the issue's owner comment asks for them.
(b) The issue's 20 GiB floor. Holds every launch on the owner's Mac today (17.8 GiB free); equally unmeasured.
Adopter seam: unset env gives the machine-derived defaults; a committed setting cannot change them.

**D4. At a limit (recommended: a).**
(a) A temporary hold: hold the launch, name it and the limit in the next owner message (`#641 held: 10 of 10 sessions live`), and retry at the next wake-up. A capacity deadlock: a held helper launch while no counted session can free a slot without it (every live session a developer waiting on a judge, reviewer or the owner), or a session cap below 2, which cannot fit a developer and its helper. Then the owner message names it as a capacity deadlock with the owner actions that clear it (raise `ATEAM_MAX_SESSIONS` on this machine, or end a session themselves), and the coordinator stops retrying that launch until the owner answers or a session ends. Neither adds an `owner-prompts:` count; never stop a running session.
(b) Stop the oldest idle developer to make room. A safety action on running work; rejected by the issue.

**D5. Closing finished helpers (recommended: a).**
(a) Close (`hc kill <name>` then `hc rm <name>`) a judge once its ruling comment is posted, its wake-up arrived and `hc ls` shows it idle; close a reviewer under the same three conditions only when it is no longer needed: its latest record approves, its pull request is closed or merged, or it declined further rounds. A reviewer whose `REQUEST CHANGES` round awaits fixes stays open and counts toward both caps, so the next round goes to it through the existing `--reviewer-session` line. Review checkouts left behind are removed by `ateam state prune`. Close a developer under the same command once its `closed` handoff is read (its PR merged and worktree removed), its wake-up arrived and `hc ls` shows it idle; never close any other developer. The owner chose this on 2026-12-07 in the developer run, replacing the judge-approved "never close a developer"; a developer that has handed off `closed` has no further step in protocol § 2, and on the 2026-12-06 run idle finished developers held ~370 MB each.
(b) Leave closing to the owner. Today's state: 15 idle judges held ~2 GB.
(c) Close every reviewer after any record. Breaks same-session re-review; rejected by the judge ruling on PR #711.

## Risks / Trade-offs

- The agent does the arithmetic; a wrong count holds or over-launches by one. Mitigation: the skill gives the exact commands and the comparison.
- Closing a reviewer that has not yet removed its checkout leaves the checkout for `ateam state prune`.
- A kept `REQUEST CHANGES` reviewer holds a reviewer slot while the developer fixes; at a reviewer cap of 1 a second PR's review waits for it.
- The disk floor is a heuristic; a verify can still fill the disk if the cache grows past it.

## Migration Plan

None: defaults apply on the next coordinator run.

## Open Questions

None needing an owner ruling beyond each Decision's recommended option.
