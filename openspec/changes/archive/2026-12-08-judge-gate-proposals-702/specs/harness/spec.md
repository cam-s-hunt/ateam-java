## ADDED Requirements

### Requirement: Judge approval of gate-file proposals under a second opt-in

A judge SHALL approve the proposal of a change whose `tasks.md` names a path `scripts/gate-files.sh` matches only while the `.agents/review-policy.json` committed on the default branch sets both `hold_my_beer: true` and `judge_gate_proposals: true`. `judge_gate_proposals` SHALL be an optional boolean, absent meaning false. `gate-change-approved` SHALL stay the owner's whatever the policy sets.

#### Scenario: Policy accepts the gate-proposal opt-in

- **WHEN** `.agents/review-policy.json` sets `"judge_gate_proposals": true`, sets it `false`, or omits it
- **THEN** policy validation accepts it, reading true, false and false
- **AND WHEN** it sets `"judge_gate_proposals": "true"`
- **THEN** policy validation rejects the policy

#### Scenario: Init ships the gate-proposal opt-in

- **WHEN** `ateam init` runs in an empty directory
- **THEN** `.agents/contracts/judge.md` tells a proposal judge to answer "cannot decide" when the change's `tasks.md` names a path `scripts/gate-files.sh` matches, unless the default branch's `.agents/review-policy.json` sets `"judge_gate_proposals": true`
- **AND** `.agents/contracts/coordinator.md` starts a judge for such a proposal only while that policy sets it, and keeps the `gate-change-approved` at the live head the owner's
