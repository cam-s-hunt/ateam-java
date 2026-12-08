# Tasks: judge-gate-proposals-702

## 1. Approval

- [x] 1.1 Owner approves the proposal and design.

## 2. Implementation

- [x] 2.1 Policy field (premise: `internal/review/policy.go:42-45` has `HoldMyBeer` and no gate-proposal field; gate file). Accept: `JudgeGateProposals bool \`json:"judge_gate_proposals,omitempty"\``; `internal/review/policy_test.go` (gate file) covers true, false, absent and a string, citing the new scenario; mutation dropping the JSON tag shows `detection`.
- [x] 2.2 Judge contract (premise: `.agents/contracts/judge.md:7` answers "cannot decide" on any gate-file `tasks.md`). Accept: the sentence adds "unless the default branch's `.agents/review-policy.json` sets `"judge_gate_proposals": true`", read as compare reads it, and says `gate-change-approved` stays the owner's.
- [x] 2.3 Coordinator contract (premise: `.agents/contracts/coordinator.md:9` starts no judge for a gate-file proposal). Accept: it starts one while the default branch's policy sets `judge_gate_proposals`; the unit still stops for the owner's `gate-change-approved` at its live head.
- [x] 2.4 Docs (premise: `docs/model-review.md:160` keeps gate-file proposals the owner's; `docs/daily-use.md:103` introduces hold-my-beer). Accept: both name the setting, its default, its D3 source and D1 scope.
- [x] 2.5 Literals in `internal/bootstrap/coordinator_test.go` (premise: `:107` asserts the old judge sentence) for both contracts; mutation removing the coordinator clause shows `detection`.
- [x] 2.6 `task verify`, `ateam doctor --check`, `ateam bench --selftest`; quote `scripts/gate-files.sh <pr> <sha>` output at the pushed head in the handoff. (`ateam bench --selftest` not run: the command is absent from the binary.)

## 3. Round 1 review (REQUEST CHANGES at 327ba90)

- [x] 3.1 R1 (premise: `.agents/contracts/coordinator.md:9` and `.agents/contracts/judge.md:7` checked only `judge_gate_proposals` on the default branch). Accept: both contracts require `hold_my_beer` and `judge_gate_proposals` true in the default branch's policy, never a checkout's copy; the judge answers "cannot decide" when either is false or absent there; literals in `internal/bootstrap/coordinator_test.go` updated; removing `hold_my_beer` from either sentence fails `TestInitShipsJudgeContract`.
- [x] 3.2 Non-blocking (premise: `docs/model-review.md:160` said gate-file proposals always stay the owner's). Accept: qualified by the opt-in.

## 4. Close

- [x] 4.1 After the approving review record: archive this change in a document-only commit, hand off `holding`, ask the owner's gate approval last, and arm auto-merge when the coordinator says so.
