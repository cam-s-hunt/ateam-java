# Design: judge-gate-proposals-702

Drafted by claude (opus, medium) in the developer role with the design skill. Read-only on the deliverable until approval; the owner rules.

## Context

- `.agents/contracts/judge.md:7`: a proposal judge answers "cannot decide" when the change's `tasks.md` names a path `scripts/gate-files.sh` matches (added by #608, archived `openspec/changes/archive/2026-12-03-judge-gate-proposal-608/`).
- `.agents/contracts/coordinator.md:9`: a gate-file change stops its unit "for the owner's proposal approval and later the `gate-change-approved` its developer run posts on the owner's yes"; "Start no judge for a proposal whose developer handoff names a gate file the change will touch, or does not say whether it will."
- `.agents/protocol.md` § 4 *Gate files*: the final approval is the owner's (#453); "a yes relayed by a coordinator, a judge or another session is not an approval". `scripts/gate-files.sh:29` holds the one machine-read gate list; the check runs from the PR's own tree (`.github/workflows/gate-files.yml`, `on: pull_request`).
- `internal/review/policy.go:42-45`: `HoldMyBeer bool \`json:"hold_my_beer,omitempty"\``; `internal/review/policy_test.go:362-379` `TestHoldMyBeerPolicy` covers true, false and a string.
- `internal/state/approval.go:176-178` `holdMyBeerOn` and `internal/state/openspec.go:990-993`: spec-check reads `hold_my_beer` from the checkout being checked, not the default branch.
- `cmd/ateam/review.go:119` and `docs/model-review.md:163`: `ateam review compare` ranks by the policy committed on the default branch and prints it on `compare: policy:`. `.agents/contracts/judge.md:3` already makes the judge rerun compare when the quoted output names another policy.
- `docs/model-review.md:160` lists "The proposal of a change whose developer handoff names a gate file it will touch, gate-file approval and releases always stay the owner's (#608)"; `:166` keeps `gate-change-approved` the owner's. `docs/daily-use.md:103` introduces the opt-in.
- `internal/bootstrap/embedded.go:13,15`: the shipped coordinator and judge contracts are the repository's own files, so there is one copy each. `internal/bootstrap/coordinator_test.go:107` asserts the judge's gate-file sentence.
- Spec: `openspec/specs/harness/spec.md:1818-1820` *Judge approvals under the hold-my-beer opt-in*; this change adds a sibling Requirement rather than modifying it, which is at OpenSpec's 500-character limit.

## Goals / Non-Goals

**Goals:** an opt-in, off by default, under which a judge approves a gate-file proposal as it does any other; no change to the merge-time `Gate files` check.
**Non-Goals:** a judge-posted `gate-change-approved`; changing `scripts/gate-files.sh` or the workflows; a mechanical check of judge rulings; enabling the setting here.

## Decisions

### D1. What the opt-in covers

- **A (recommended): the proposal approval only.** The judge writes `Judged-by:` on a gate-file proposal; the final `gate-change-approved` at the live head stays the owner's yes in the developer run. Cost: two contract sentences. It removes about half of the prompts #702 counted (the proposal approvals) and keeps the one check that names the exact commit whose gate files will run in CI.
- **B: also the final approval.** `scripts/gate-files.sh` would accept a judge's comment, or the judge would post `gate-change-approved: <sha>`. Blast radius: the merge gate's last human check on a change to the merge gate. Since the check runs from the PR's own tree, a PR could edit the script to accept its own judge. Forecloses nothing A keeps; A leaves B possible later.
- *Adopter seam:* with the setting off nothing changes. With it on, the owner still sees every gate-file change once, at its live head.

### D2. The setting's shape

- **A (recommended): `"judge_gate_proposals": true` in `.agents/review-policy.json`, honoured only while `hold_my_beer` is also true.** Absent means false; alone it is inert, since no judge runs without `hold_my_beer`. Cost: one field and a parse test.
- **B: widen `hold_my_beer` to cover gate-file proposals.** No new key, but a repository that opted into hold-my-beer under #608's rule gets a weaker gate without a new decision.
- **C: a list of gate paths a judge may approve.** Per-path control nobody asked for, and a second gate list to keep in step with `scripts/gate-files.sh:29`.
- *Adopter seam:* a team turns it on with a gate-file PR the owner approves; doing nothing keeps today's behaviour.

### D3. Which copy of the policy decides

- **A (recommended): the default branch's committed policy**, read the way `compare` reads it (`git show origin/<default>:.agents/review-policy.json`). The judge works in the developer's worktree (`judge.md:7`), whose copy is the PR's; a PR that sets the key would otherwise approve its own judging. Cost: one clause in each contract.
- **B: the worktree's copy.** Simpler to state, and self-enabling.
- *Adopter seam:* turning the setting on takes effect for proposals after that PR merges.

### D4. A machine check

- **A (recommended): none.** Contract text only, matching #608 D3.
- **B: spec-check fails a `Judged-by:` on a change whose `tasks.md` names a gate path unless the setting is on.** It needs the gate regex in Go beside `scripts/gate-files.sh:29` plus a parity test, and spec-check reads the checkout's policy (Context), so it would also need D3's default-branch read.

### D5. Enabling it here

- **A (recommended): ship it off.** A later one-line PR to `.agents/review-policy.json` turns it on with its own gate approval.
- **B: turn it on in this PR.** Saves that PR; this PR's final gate approval already covers `.agents/review-policy.json`.

## Risks / Trade-offs

- A judge's `Judged-by:` is self-reported (ADR 0001), as today. The owner's final gate yes is the backstop under D1 A.
- Pre-existing, not changed here: spec-check reads `hold_my_beer` from the checkout (`internal/state/openspec.go:990-993`), so a PR enabling `hold_my_beer` makes its own `Judged-by:` pass spec-check. The contracts never start such a judge, and `Gate files` still needs the owner.

## Migration Plan

None: the key is optional and absent means today's behaviour.

## Open Questions

None that change specs or tasks beyond D1–D5. Owner ruling needed on D1–D5 (recommended: A for each).
