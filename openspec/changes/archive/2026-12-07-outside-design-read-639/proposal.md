# Proposal: outside-design-read-639
Approved-by:
Judged-by: codex (gpt-6-astra, medium) sha256:10d255b25c66

## Track

`design`: the change edits contracts that `ateam init` ships to adopting repositories (exported surface, protocol § 2 Clarify trigger). See `design.md`. It touches no gate file.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **A third way out at the round limit** (D1). When a pull request collects its third rejecting review, the stop message, the coordinator's question to you and a judge's ruling offer an outside design read beside "continue" and "follow-up issues". It is one option among three, listed first, not the default: you still choose.
- **The existing architect role does the read** (D2). A read-only architect run, started by the coordinator on your pick, reads the review records and the design and answers three questions in the change's `design.md`: do the open findings share a mechanism, is that mechanism needed, and what is the simplest design never worse than the base branch. No new role, contract or record line; the merge check never sees it.
- **A different model reads it** (D3). The architect run uses a provider different from both the implementer and the reviewer when one is available, otherwise the same provider with a different model, even while different providers are required for review: the read takes no part in the merge gate.
- **The usual approval and continue lines follow** (D4). The revised `design.md` changes the approval digest, so you (or a judge) approve the new design before code resumes, and the next review round still needs the `review-rounds-continue` line. Nothing new to learn.
- **No automatic clustering detection** (D5). `ateam` does not parse review findings for repeated file anchors to warn early; the coordinator and judge read the records. Building it needs a findings parser review records do not carry today.

## Why

#639, case study semsource PR #546: seven rejecting rounds whose last four findings all came from one mechanism added in round 1. "Continue" and "follow-up" keep the same implementer and reviewer on the same design; the owner broke the loop by hand with an improvised design consult.

## What Changes

1. `cmd/ateam/reviewlaunch.go` `roundsStop`: one more stderr line naming the outside design read.
2. `.agents/contracts/coordinator.md`, `.agents/contracts/judge.md`, `.agents/contracts/architect.md`, `.agents/skills/coordinate/SKILL.md`: the third option, who starts it, what it writes.
3. `docs/daily-use.md`, `docs/model-review.md`, `docs/adr/0003-roles-and-routes.md`: one clause each.
4. `model-review` Requirement *Owner decision after the third rejecting review*: stderr also names the outside design read.

## Scope & Non-Goals

- **In-bounds:** the files above, their bootstrap tests, this change's spec delta.
- **Non-goals:** an earlier trigger than the third rejection; parsing finding anchors; a `consulted-by:` record; an architect route in `.agents/review-policy.json` (gate file).

## Definition of Done

- A test asserts the new stderr line; a mutation removing it gives `detection`.
- `task verify` and `ateam doctor --check` green; change archived per the Close rule.
