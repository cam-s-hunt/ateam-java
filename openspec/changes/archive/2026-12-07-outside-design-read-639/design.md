# Design: outside-design-read-639

Drafted with the design skill in the developer run: claude, opus (`claude-opus-5-5`), medium effort.

## Context

- `cmd/ateam/reviewlaunch.go:184` calls `roundsStop` before any launch; `:406` returns "" below three `REQUEST CHANGES` records or when `RoundsContinue` names their count, else the message at `:412` naming only `review-rounds-continue: <n>` and the rounds.
- `internal/state/forge.go:277` `reviewRounds` keeps each rejecting record as `review.RecordComment` (`internal/review/recordcomment.go:15`: sha, verdict, agent, model, effort). No finding text or `file:line` anchor is parsed, so `ateam` cannot see where findings cluster.
- `.agents/contracts/coordinator.md:7` stops a unit at a third rejection; `:9` sends it to a judge under hold-my-beer. `.agents/skills/coordinate/SKILL.md:22` tells the coordinator to put the stop summary in the owner message; `:34` has the judge rule which findings block, the rest becoming follow-up issues.
- `.agents/contracts/judge.md:13` rules each finding and ends with the continue line; it has no other way out.
- `.agents/contracts/architect.md:3` is read-only except the change's `design.md`, its `tasks.md` premises and the proposal's decision bullets, and works only on a change on the `design` track; `docs/adr/0003-roles-and-routes.md:25` catalogs it, `:39` defaults it to `frontier` / `high`.
- Protocol § 2 step 1: the approval digest covers `proposal.md`, `design.md` and spec deltas, and a later edit fails `spec-check` until re-approved; so a revised `design.md` already forces a fresh approval.
- `internal/bootstrap/coordinator_test.go:155-158` pins the coordinator, judge and skill sentences on the continue line; `ateam init` ships these contracts (#619 option 4).

## Goals / Non-Goals

- Goals: at the round limit, the owner or judge can send the design, not the latest diff, to a different model before more code.
- Non-goals: earlier triggers, automated cluster detection, a merge-gate role for the read.

## Decisions

**D1. How the round limit offers it (recommended: a).**
(a) A third option, listed first, in the stop message, the coordinator's owner message and the judge's ruling. Cost: one stderr line, three contract sentences. Forecloses nothing; continue stays one line away.
(b) Default at round 3, "continue" opt-in. Cost: the gate must tell a read happened, so a new comment grammar and parser (D2 b). Blast radius: every third rejection costs an architect run, including fixture slips where the design is fine.
Adopter seam: an adopter's coordinator reads one more option; doing nothing keeps today's two.

**D2. Who reads and where it lands (recommended: a).**
(a) The architect contract, extended: at the coordinator's start after a round-limit pick, it reads the rejecting records, `design.md` (or the proposal on a `quick` change) and the base, answers the three questions under a `## Round-limit read` section of `design.md`, creating it when absent, which moves the change to `design`. Cost: one paragraph. The digest change reuses approval.
(b) A new `consultant` contract and ADR 0003 row with a `consulted-by:` PR comment. Cost: contract, catalog row, bootstrap shipping, parser, tests. Answers the issue's grammar question with mechanism the gate never reads.
(c) The judge asks the three questions itself. Cost: one sentence. But the owner path has no judge, and the case study's judges ruled per finding twice without asking.
Adopter seam: none unless they use the coordinator.

**D3. Which model (recommended: a).**
(a) A provider different from implementer and reviewer when the host offers one, else the same provider with a different model, also under `cross_provider: true` (herdr refuses Gemini reviewers, #539). The read writes no record, so the gate's provider rule does not apply. Default band stays `frontier` / `high`.
(b) Require a third provider. Forecloses the read on two-provider hosts.

**D4. What follows (recommended: a).**
(a) The developer updates `proposal.md` and `tasks.md` to the read, the owner or a judge approves the new digest, code resumes, and the next review round needs the usual continue line. No new mechanism.
(b) A separate "plan posted / consult answered" comment exchange as the issue sketches. Adds a round trip the design.md approval already gives.

**D5. Cluster detection (recommended: a).**
(a) Not built (`internal/review/recordcomment.go:15` parses no findings). The coordinator's owner message and the judge name a shared mechanism when they see one.
(b) Parse `file:line` anchors in rejecting records and print "findings cluster on X". Cost: a findings parser over free-form record text, tests, a format reviewers must follow. Revisit if read requests show the owner missing clusters.

## Risks / Trade-offs

- An option, not a default, can be skipped exactly as in the case study; listing it first and naming it in the stop message is the nudge.
- Creating `design.md` on a quick change re-tracks it; that is the point when the design is wrong.

## Migration Plan

None: text only; existing continue lines keep working.

## Open Questions

None for the owner beyond D1 to D5 (the issue's three questions are D1, D2 b and D3).
