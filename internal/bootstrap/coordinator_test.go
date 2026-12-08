package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// spec: openspec/specs/harness/spec.md#Requirement: Optional coordinator role
// spec: openspec/specs/harness/spec.md#Requirement: Adopter skills and adapter aliases
func TestInitShipsCoordinatorAsCanonical(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	files := []string{
		".agents/contracts/coordinator.md",
		".agents/skills/coordinate/SKILL.md",
		".claude/skills/coordinate/SKILL.md",
		".gemini/commands/coordinate.toml",
	}
	for _, rel := range files {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("InitRepo did not write %s: %v", rel, err)
		}
	}
	// Literals from the approved proposal's decisions (coordinator-417, D3 and the stop list).
	contract, _ := os.ReadFile(filepath.Join(dir, ".agents", "contracts", "coordinator.md"))
	for _, s := range []string{
		"never apply `gate-change-approved`",
		"never change labels, milestones or an `Order:` line",
		"a third `Verdict: REQUEST CHANGES` on one pull request",
		"`.worktrees/<agent>-coordinator` on `<agent>/coordinator`",
	} {
		if !strings.Contains(string(contract), s) {
			t.Fatalf("coordinator contract lacks %q", s)
		}
	}
	if v := CheckParity(dir); len(v) != 0 {
		t.Fatalf("fresh init has violations: %v", v)
	}

	// doctor treats coordinate as canonical: dropping a marker or the generic file is a violation,
	// and the skill is never listed as an adopter skill.
	p := filepath.Join(dir, ".agents", "skills", "coordinate", "SKILL.md")
	body, _ := os.ReadFile(p)
	if err := os.WriteFile(p, []byte(strings.ReplaceAll(string(body), "owner-prompts:", "count")), 0o644); err != nil {
		t.Fatal(err)
	}
	requireViolation(t, CheckParity(dir), ".agents/skills/coordinate/SKILL.md", "owner-prompts:")
	if adopter, _ := SkillInventory(dir); len(adopter) != 0 {
		t.Fatalf("coordinate listed as adopter skill: %v", adopter)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	requireViolation(t, CheckParity(dir), ".agents/skills/coordinate/SKILL.md: missing canonical skill")
}

// spec: harness / Judge approvals under the hold-my-beer opt-in
// spec: harness / Judge approval of gate-file proposals under a second opt-in
func TestInitShipsJudgeContract(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	read := func(root, rel string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	// Literals from the approved proposal's decisions (hold-my-beer-424, D2-D6 and ruling 5).
	for rel, want := range map[string][]string{
		".agents/contracts/judge.md": {
			"while `.agents/review-policy.json` sets `\"hold_my_beer\": true`",
			"in at most 20 tool calls",
			"\"Cannot decide\" is a valid answer",
			"`Judged-by: <agent> (<model>, <effort>) sha256:<12 hex>` on its own line below `Approved-by:`",
			"Never write or edit `Approved-by:`",
			"Never write a review record or turn a rejection into an approval",
			"Never apply `gate-change-approved`, tag or release",
			"comment on each issue you move with the old and new line",
			// feature-freeze-705 D1-D4.
			"Until v1, place an unplaced issue that is not a bug in the milestone `Under consideration`, and never move an issue out of it, which is the owner's: a bug is ateam doing something other than its docs or specs say, or a supported host or flow being blocked, while a new setting, flag, policy field, command, host or language is a feature, and an issue that is both is placed as a bug with your ruling naming the new mechanism it leaves out.",
			// status-label-route-443 D1-D4.
			"put your answer on a line starting `Ruling:` in your comment, and remove that label",
			"every issue its `Depends on:` lines name is closed and every pull request they name is merged",
			"if any issue is open, or any pull request is open or closed without merging, answer \"cannot decide\"",
			"Never add a label, and never remove one you were not asked about: `gate-change-approved` and `class:flake` stay the owner's.",
			// judge-worktree-542 D1: the proposal judge edits in the developer's worktree.
			"On a proposal, work in the developer's worktree your prompt names, while the developer run is stopped at the change's hold",
			"Answer \"cannot decide\" unless that worktree is clean at the pull request's head.",
			// judge-commit-585 D1-D2.
			"Leave both edits uncommitted and quote your `Judged-by:` line in your comment: the developer run commits them, naming you",
			"Post it with the forge CLI, never a connector or MCP tool",
			// judge-simplicity-532 D1-D5.
			"When `ateam state mode` reports `on` (the default), a ruling on a proposal, a design question or a developer's question answers two questions: is it correct, and is it the simplest correct design.",
			"walk the Ponytail decision ladder in `AGENTS.md` for each decision and name every mechanism that no binding rule, owner ruling or accepted design requires, with replacement wording that removes it.",
			"While one remains, answer No with that wording and write no `Judged-by:` line;",
			"When earlier rulings on the same change argued a mechanism's details, first ask whether that mechanism needs to exist.",
			"With the mode `off`, rule on correctness only.",
			// judge-gate-proposal-608 D2.
			"Answer \"cannot decide\" too when the change's `tasks.md` names a path `scripts/gate-files.sh` matches, unless the default branch's `.agents/review-policy.json` sets both `\"hold_my_beer\": true` and `\"judge_gate_proposals\": true`: read both as `ateam review compare` reads the policy, from `origin/<default>`, never your worktree's copy, and when either is false or absent there, answer \"cannot decide\" whatever your worktree's copy sets. Without both a gate-file change's proposal is the owner's; with both, the `gate-change-approved` at the pull request's live head still is.",
		},
		".agents/contracts/coordinator.md": {
			"A change touching a gate file and a release still stop for the owner: a gate-file change stops only its unit, for the owner's proposal approval, unless the setting below lets a judge give it, and later the `gate-change-approved` its developer run posts on the owner's yes, while you keep routing the other units.",
			"an issue labelled `status:needs-decision`, and an issue labelled `status:blocked` that `ateam state queue-check` reports with every `Depends on:` issue closed.",
			"Any other `status:blocked` issue stays an owner gate and does not end the run.",
			// judge-gate-proposal-608 D2.
			"Start no judge for a proposal whose developer handoff names a gate file the change will touch, or does not say whether it will, unless the default branch's `.agents/review-policy.json`, read from `origin/<default>` and never a checkout's copy, sets both `\"hold_my_beer\": true` and `\"judge_gate_proposals\": true`; that opt-in never covers the `gate-change-approved` at the live head, which stays the owner's.",
			"run `ateam review compare --implementer <agent:model:effort>` for each run it rules on with `--reviewer <the judge run>`",
			"End the run and hand back to the owner when a judge answers \"cannot decide\", `main` CI goes red, or the milestone you started on is finished.",
		},
		".agents/skills/coordinate/SKILL.md": {
			"the developer run fixes the findings it rules blocking and files the rest as follow-up issues, then request a fresh review",
			"or a status-labelled issue's number with its `ateam state queue-check` finding)",
			"After a judge removes a status label, run `ateam state sync`, so `ateam state next` can name the issue.",
			// judge-commit-585 D1-D2.
			"Post your comment with the forge CLI, never a connector tool.",
			"On a ruling on a proposal, message the developer run to commit the judge's `Judged-by:` and hold edits as its contract says, then resume",
		},
		".agents/contracts/developer.md": {
			// judge-commit-585 D1.
			"On the coordinator's message, commit them yourself: first confirm that `git diff` changes only those two lines, that the line matches the comment, and that `ateam state spec-check` passes",
			"commit exactly those edits in one commit whose message names the judge run as their author and links its comment, and push without force",
			"when anything else differs, commit nothing and hand off as `blocked` naming the difference.",
			// judge-gate-proposal-608 D1.
			"At proposal approval that line covers only the proposal's documents, so the handoff also names each gate file the change's `tasks.md` says it will change, or says it will touch none.",
		},
	} {
		body := read(dir, rel)
		for _, s := range want {
			if !strings.Contains(body, s) {
				t.Errorf("%s lacks %q", rel, s)
			}
		}
	}
	if v := CheckParity(dir); len(v) != 0 {
		t.Fatalf("fresh init has violations: %v", v)
	}
}

// spec: model-review / Owner decision after the third rejecting review
func TestInitShipsRoundsContinueRule(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	// Literals from the approved proposal's D2: who writes the continue line, and who never does; and #639's outside
	// design read, offered first and run by an architect that writes no record.
	for rel, want := range map[string][]string{
		".agents/contracts/coordinator.md": {
			"review records, `Approved-by:` or a `review-rounds-continue:` line;",
			"offer three options, the first listed first: an outside design read, one more round",
		},
		".agents/contracts/judge.md": {
			"end that comment with the line `review-rounds-continue: <n>` outside code fences",
			"rule an outside design read instead: say so on a line starting `Ruling: outside design read`",
		},
		".agents/contracts/architect.md": {
			"## Round-limit read",
			"You are not a reviewer: write no `reviewed-by:` or `Verdict:` line",
			"do the open findings share a mechanism; is that mechanism needed; and what is the simplest design that is never worse than the base branch",
		},
		".agents/skills/coordinate/SKILL.md": {
			"`ateam review request` refuses the next round until the owner posts a `review-rounds-continue: <n>` line naming that count",
			"offering an outside design read first, one more round second and follow-up issues third",
			"never post the line yourself",
			"which the judge's `review-rounds-continue: <n>` line allows",
		},
	} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range want {
			if !strings.Contains(string(data), s) {
				t.Errorf("shipped %s lacks %q", rel, s)
			}
		}
	}
}

// spec: harness / Optional coordinator role
func TestInitShipsReviewOnGreenChecks(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	// Literals from the approved proposal review-on-green-checks-446: a ready
	// handoff needs green required checks, and the coordinator reads them first.
	for rel, want := range map[string][]string{
		".agents/contracts/developer.md": {
			"Hand off at ready-for-review (the reason `ready`) only once every required check at the pull request head has passed, apart from `Merge check`",
			"When one fails, fix it and push, or hand off as `blocked` naming the check.",
			// required-checks-wait-557: the wait is named and scoped to required checks.
			"While one is still running, wait for it with `gh pr checks <n> --watch --required` (on Gitea, the head commit's statuses for the contexts branch protection requires), which lists only the required checks that have reported, so one missing from its output has not passed yet.",
			"Never wait on every check, as `gh pr checks <n> --watch` does: ateam's informational `ateam/*` statuses, such as `ateam/review-record`, can stay `pending` until after your `ready` handoff, so that wait may never end.",
			// draft-ready-order-599: mark ready after the push reaches the PR, and recover a draft-skipped ready head.
			"On GitHub, mark the pull request ready only once your last push has reached it: `gh pr view <n> --json headRefOid` shows the commit you pushed and `gh run list --commit <sha>` shows a run at it",
			"when the run there completed with its jobs under their `(draft, skipped)` names and no queued, running or successful non-draft run at that head supersedes it, run `gh pr ready <n> --undo` and then `gh pr ready <n>` to start a fresh run",
			"Missing required checks alone do not trigger this recovery: wait for an active run as the next paragraph says.",
		},
		".agents/skills/coordinate/SKILL.md": {
			"When a developer hands off at ready-for-review, first read the required checks at the PR head (`gh pr checks <pr> --required`, which exits 8 while a check is pending, not failed;",
			"has not reported yet (the command lists only checks that have reported), message the developer run with that check and its state instead of requesting review. Otherwise, once Host Capacity admits a reviewer (a retained reviewer's `--reviewer-session` round needs no new slot), run `ateam review request --return-to <your id> <pr>`",
		},
	} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range want {
			if !strings.Contains(string(data), s) {
				t.Errorf("shipped %s lacks %q", rel, s)
			}
		}
	}
}

// spec: harness / Optional coordinator role
// spec: harness / Durable shared state and five-field handoff
func TestInitShipsDogfoodFrictionText(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	// Literals from the approved design dogfood-friction-547: D1 handoff corrections, D2 the claim command, D6
	// gh pr checks exit 8.
	for rel, want := range map[string][]string{
		".agents/skills/handoff/SKILL.md": {
			"To correct a handoff, run it again: the new comment supersedes the last one",
			"`--no-post` (`post:false`) is for a local-only checkpoint, never a correction",
		},
		".agents/contracts/developer.md": {
			"To correct a handoff, run `ateam state handoff` again: its new comment supersedes the last, and `--no-post` is never a correction.",
			"It exits 8 while a check is still pending, which is not a failure.",
		},
		".agents/protocol.md": {
			"`git worktree add --no-track -b <agent>/<topic> .worktrees/<agent>-<topic> origin/<default branch>`",
			"push it the first time with `git push -u origin <agent>/<topic>`",
		},
		".agents/skills/coordinate/SKILL.md": {
			"create it from `main` with the protocol's Claim command (§ 2 step 2) and move there before anything else.",
			"which exits 8 while a check is pending, not failed;",
		},
	} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range want {
			if !strings.Contains(string(data), s) {
				t.Errorf("shipped %s lacks %q", rel, s)
			}
		}
	}
}

// spec: harness / Optional coordinator role
func TestInitShipsDeveloperHandoffFields(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	// Literals from the approved proposals developer-handoff-fields-447 and
	// adopter-gate-files-555 (absent gate-files script): what a
	// developer handoff and PR body must surface, and what the owner message repeats.
	for rel, want := range map[string][]string{
		".agents/contracts/developer.md": {
			"An action only the owner can take goes in the handoff Goal, named as owed by the owner",
			"The handoff names the change's track and, for `quick`, the one-line reason no design trigger applies.",
			"never write \"no gate file touched\"; run `scripts/gate-files.sh <pr> <sha>` with the full head sha you pushed and quote the line it printed, which names that head, or, in a repository without `scripts/gate-files.sh`, say it is absent and name the commit you checked.",
			"When you rewrite your pull request body, keep any `owner-prompts:` line you find, unchanged.",
		},
		".agents/protocol.md": {
			"and the route paragraphs below do not apply; the Gate files paragraph still does.",
			"Gate files. A gate file is a path the repository's scripts/gate-files.sh matches.",
			"A repository without scripts/gate-files.sh has no gate files: no Gate files check to wait on and no gate-change-approved to ask for, and a handoff states the script's absence and the commit it checked instead of quoting the script's line.",
		},
		".agents/skills/coordinate/SKILL.md": {
			"In each proposal's reference block, repeat the track its developer handoff names and, for `quick`, its reason; list every action a developer handoff Goal names as owed by the owner under its How to answer.",
		},
	} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range want {
			if !strings.Contains(string(data), s) {
				t.Errorf("shipped %s lacks %q", rel, s)
			}
		}
	}
}

// spec: harness / Optional coordinator role
func TestInitShipsOwnerMessageRoutes(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	// Literals from the approved proposal owner-message-routes-449: the owner
	// message links the developer run first, offers three approval routes and
	// drops a refused one, reads before asking, and counts a repeated gate once.
	for rel, want := range map[string][]string{
		".agents/skills/coordinate/SKILL.md": {
			"Before each owner message, run `ateam state sync` and, for every gate you would list, read its branch (`Approved-by:` filled, the hold gone) and the PR's comments since you last asked; drop a gate already answered",
			"head each gate with its issue and the developer run's conversation link when it has one (the one your launch tool returned; under herdr, its terminal name, as `hc attach <name>` and as the terminal to select in the herdr app), before the PR, which comes only in its reference block.",
			"For a proposal, offer three ways to approve: answer you, and you pass the owner's words unchanged to that developer run; say it in the developer's conversation; or commit the `Approved-by:` edit themselves.",
			"Leave out the first when that developer run handed off as `blocked` because its host refused the edit, and make the developer's conversation its How to answer line.",
			"each PR that message newly asks about",
			"a gate already asked and still unanswered adds nothing when you repeat it.",
			// coordinate-owner-prompts-634 D1: action first, references last.
			"Then lay the gate out in this order. **Status:** one sentence on what moved. **Decision needed:** in plain words, with no file paths, option letters or code identifiers, what each answer does. **How to answer:** one line the owner can copy, then one line naming the other ways to answer. **Reference:**",
			"For a gate-file change, its How to answer line is the owner's yes, naming the PR and that sha, said in that developer run.",
			// D2: unchanged queue-check findings outside the milestone shrink to a count.
			"Show the full `ateam state queue-check` findings in your first owner message of the run and whenever they differ from your last owner message. Otherwise show in full only the findings that name the milestone you coordinate or its issues, and count the rest in one line,",
			// owner-status-table-640 D1-D5: fixed message layout and status table.
			"Lay out every owner message in the same four parts, in this order. **What changed:** 1–5 bullets, each naming the issue, its developer run, the head sha and the record or ruling link. Then each waiting gate, laid out as above, or the line `Nothing is waiting on you.`",
			"Then a status table, `| Issue | Run | PR | State |`, with one row per unit in merge order and each merged unit kept until the milestone closes,",
			"`Merged <sha>`, `Proposal awaiting approval`, `Question waiting on you`, `Judge <run> ruling on <what>`, `Developer implementing`, `In review (<run>)`, `Round-N review`, `Developer fixing round-N findings`, `Approved; archiving, then auto-merge`, `Green; holding for #x, #y`, `Draft; holding for #x`, `Gate files: waiting on your yes at <sha>`, `Blocked by flake #n`.",
			"Then, only when your merge order changed, one `Merge order: #<issue> -> #<issue>` line. The table stays in chat; your handoff in step 5 keeps its own format.",
		},
		".agents/contracts/coordinator.md": {
			"each pull request that message newly asks about, never for a gate repeated while still unanswered;",
			"Show them in full in your first owner message of a run and whenever they change; otherwise show in full only those naming the milestone you coordinate or its issues, and count the rest in one line.",
		},
		".agents/contracts/developer.md": {
			"Write `Approved-by:` only on the owner's own words, given in your conversation or passed on unchanged by the coordinator;",
			"a summary of the answer, or an approval naming a digest other than the one `ateam state spec-queue` prints, is not one, so ask again.",
			"quote the owner's words and where they came from in the commit message.",
			"When your host refuses the edit, or any other action, do not retry it or work around it: hand off as `blocked` naming the refusal.",
		},
	} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range want {
			if !strings.Contains(string(data), s) {
				t.Errorf("shipped %s lacks %q", rel, s)
			}
		}
	}
	// The old wording counted every message that covered a pull request.
	contract, err := os.ReadFile(filepath.Join(dir, ".agents", "contracts", "coordinator.md"))
	if err != nil {
		t.Fatal(err)
	}
	// The old wording repeated every queue-check finding unchanged (#634).
	skill, err := os.ReadFile(filepath.Join(dir, ".agents", "skills", "coordinate", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(skill), "in step 4, unchanged.") {
		t.Error("shipped coordinate skill still repeats every queue-check finding unchanged")
	}
	if strings.Contains(string(contract), "that message covers;") {
		t.Error("shipped coordinator contract still counts every message that covers a pull request")
	}
}

// spec: harness / Optional coordinator role
func TestInitShipsWakeUpReasons(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	// Literals from the approved proposal wake-up-reasons-448: six reasons,
	// a claimed signal, design-track questions, and the duplicate rule.
	for rel, want := range map[string][]string{
		".agents/skills/coordinate/SKILL.md": {
			"Once your draft PR is open, and after every handoff, send 'developer handoff for #<n> (<reason>);",
			"where <reason> is claimed when the draft PR opens, ready at ready-for-review, blocked at a blocker or owner gate, question when you posted a question on the PR or in design.md, holding when you wait on the coordinator with no owner action, or closed once the PR has merged and your worktree is removed.",
			"A wake-up whose handoff you have already read, because it arrived late or twice, is acknowledged in one line and nothing else",
			"read the question from the PR comment or `design.md` section its handoff names.",
		},
		".agents/contracts/developer.md": {
			"on the design track, put the proposal's open questions in `design.md` § Open Questions instead",
			"naming that comment or section as the blocker",
			"hand off with the reason `holding`, which asks the owner nothing.",
		},
	} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range want {
			if !strings.Contains(string(data), s) {
				t.Errorf("shipped %s lacks %q", rel, s)
			}
		}
	}
}

// spec: harness / Coordinator merge plan
func TestInitShipsCoordinatorMergePlan(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	// Literals from the approved proposal merge-plan-451 (D2 to D5): review in
	// turn for PRs sharing a file, one release at a time, a gate-file PR last,
	// arming only on the coordinator's message, and scope changes reported.
	// gate-release-571: a released gate-file PR stays first until it merges.
	for rel, want := range map[string][]string{
		".agents/skills/coordinate/SKILL.md": {
			"Arm auto-merge only when my message tells you to.` Replace",
			"the order their developers hand off `ready`, with a PR touching a gate file last.",
			"Two PRs share a file when `git diff --name-only main...<branch>` lists it for both",
			"Request review of a PR only once every earlier PR in the order that shares a file with it has merged and it has merged `main` into its branch",
			"Release one approved PR at a time",
			"never by rebase, and arm once its required checks pass.",
			"Release a PR touching a gate file once it is the first approved PR in the order: message its developer run to merge `main` into its branch, hand off naming its live head, and arm once the owner's approval is posted and its required checks pass, and ask the owner for that approval only after that handoff.",
			"From its release until it merges it stays first: release no other, a PR approved after its release included.",
			"compare `ateam state next` and the milestone's `Order:` line with your last handoff, and name any change in that message",
			"then the merge order by issue as `Merge order: #<issue> (PR #<pr>) -> #<issue> (PR #<pr>)`",
			// coordinate-idle-developer-638 (D2): check idle developer runs before reporting nothing waiting.
			"Before you tell the owner nothing is waiting while units are in flight, check your own developer runs: under herdr, `hc ls --label role=developer` lists them",
			"one message to finish what it was doing and hand off",
		},
		".agents/contracts/developer.md": {
			"When a coordinator started you, arm auto-merge only when its message tells you to.",
			"hand off with the reason `holding` and wait.",
			"merge `main` into your branch if it is behind, never by rebase",
			"if that merge touched one of your pull request's code files, the review record no longer counts, so hand off `ready` for a new review instead.",
			// coordinate-idle-developer-638 (D1): wait on CI in the foreground.
			"never end your turn on a background watcher, since nothing wakes you when it finishes.",
		},
	} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range want {
			if !strings.Contains(string(data), s) {
				t.Errorf("shipped %s lacks %q", rel, s)
			}
		}
	}
}

// spec: harness / Optional coordinator role
func TestInitShipsGateApprovalDelegation(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	// Literals from the approved proposal gate-approval-delegation-453: the claiming
	// developer posts the approval on the owner's own yes, comment before label, asked
	// for last; the coordinator never posts it and links the developer run instead.
	for rel, want := range map[string][]string{
		".agents/contracts/developer.md": {
			"and, on a pull request touching a gate file, `Gate files`, which fails until the owner's approval you ask for last.",
			"its message has released your pull request and you have merged `main` as it asks, hand off as `blocked` naming the live head sha.",
			"a yes relayed by a coordinator or a judge, or one naming no sha, is not one.",
			"if it moved, post nothing and hand off as `blocked` naming the new head.",
			"and only after it apply the label `gate-change-approved`, removing and re-adding it if it is already on: only the label event reruns `Gate files`.",
		},
		".agents/contracts/coordinator.md": {
			"never apply `gate-change-approved` or post its comment, which the developer run that claimed the pull request does on the owner's own yes;",
		},
		".agents/skills/coordinate/SKILL.md": {
			"or, on a PR touching a gate file, `Gate files`, which waits for the owner's approval at the end, failed,",
			"for a gate-file change, the PR's live head sha and a link to the developer run that claimed it, where the owner's yes goes, since you never post the approval",
		},
	} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range want {
			if !strings.Contains(string(data), s) {
				t.Errorf("shipped %s lacks %q", rel, s)
			}
		}
	}
}

// spec: harness / Optional coordinator role
func TestInitShipsHerdrCoordinatorLaunches(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	read := func(root, rel string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	// Literals from the judged design coordinate-hc-recipes-541 (D1-D10): the herdr
	// launch and its lifetime, wake-ups sent once and reconciled from handoffs, terminal
	// names, gate and arm routes, digest-bound relays, gh posting, and the agy opt-in.
	shipped := map[string][]string{
		".agents/skills/coordinate/SKILL.md": {
			"read every in-flight unit's latest handoff (`ateam state pickup`)",
			"`hc run --bg --json --outlive-parent --name dev-<n>-<S> --label role=developer --label issue=<n> --cwd <repository root>`",
			"without its `env ATEAM_ROLE=review`, and the prompt as the last argument; then run `hc read dev-<n>-<S>` and confirm the task arrived.",
			"it stays your child, so hc still tells you when it blocks or exits.",
			"A claude run gets no permission flag: it runs under the owner's own permission settings.",
			// agy-optin-hosts-641 D1-D2: the opt-in covers every host, and an unset one is reported, not replaced by another agent.
			"On every host, the herdr app and Enjoy included, start an agy run only while your environment sets `ATEAM_AGY_UNATTENDED=1`",
			"under the herdr app `agy --dangerously-skip-permissions --model <model> --effort <effort> -i '<prompt>'`, with no `--sandbox`; on another host, its launch tool.",
			"Without it, put an agy run's prompt in the owner message for the owner to start, say the opt-in is unset in your environment and name the adoption guide's *Unattended agy runs* section, and start no other agent in agy's place.",
			"Never answer agy's folder-trust dialog",
			"once with <wake-up>, where <reason> is",
			"that command with your own session id for `{return_to}` and the message as its last argument (herdr: `hc send <your id> '<message>'`)",
			"a wake-up your host refused is not resent, so when the host tells you a run you started blocked, errored or exited, read its terminal (`hc read <name>`), run `ateam state sync` and read every in-flight handoff newer than your last read, whose Goal opens with its reason.",
			"Whenever the owner answers you, first sync and read newer handoffs as in step 2",
			"since you never post the approval and a yes relayed by you does not count",
			"Pass an answer on only when the owner's own words name that proposal's digest, one per proposal when one answer covers several; never add a digest yourself",
			"When a developer run hands off `blocked` because its host refused arming auto-merge, offer the owner two routes: confirm in that developer run, or arm it themselves.",
			"(under herdr, named `judge-<n>-<S>` with `--label role=judge`)",
			// judge-worktree-542 D1-D2: every judge launch keeps hooks off the writer lease; a proposal judge works in the developer's worktree.
			"with `ATEAM_ROLE=review` in its environment so its hooks take no writer lease: under the herdr app `env ATEAM_ROLE=review` before the agent CLI",
			"under the herdr CLI `herdr-cli.toml`'s `--env ATEAM_ROLE=review` kept.",
			"A proposal judge works in the developer's worktree, `.worktrees/<agent>-<topic>`, while that run is stopped at its hold: name it in the prompt's evidence and, under the herdr app, pass it as `--cwd`.",
			"posted; run ateam state sync, then read it' once with <wake-up>.`",
		},
		".agents/contracts/developer.md": {
			"Send each wake-up once. A send your host accepted (under herdr, `hc send` exiting 0) is accepted, not read: your handoff is the record.",
			"do not resend it and never force it, which can answer the coordinator's dialog",
			"when your host refuses the arm, do not retry it: hand off as `blocked` naming the refusal",
			"open the handoff Goal with your wake-up reason.",
		},
		".agents/skills/review-pr/SKILL.md": {
			"with the forge CLI, never a connector or MCP tool, which an unattended run cannot approve",
		},
	}
	for rel, want := range shipped {
		body := read(dir, rel)
		for _, s := range want {
			if !strings.Contains(body, s) {
				t.Errorf("shipped %s lacks %q", rel, s)
			}
		}
	}
	// The old wake-up left each run to expand the manifest's [notify] itself.
	if strings.Contains(read(dir, ".agents/skills/coordinate/SKILL.md"), "with the [notify] in .agents/hosts/<host>.toml") {
		t.Error("shipped coordinate skill still leaves [notify] for the run to expand")
	}
	// The adoption guide states what the opt-in grants and the trust dialog.
	guide := read(repoRoot(t), "docs/adoption.md")
	for _, s := range []string{
		"start the coordinator with `ATEAM_AGY_UNATTENDED=1` in its environment",
		"runs every command with your full user rights, unattended",
		"has no sandbox, so a write outside its worktree succeeds",
		"agy also asks once per directory it starts in whether you trust it",
		"the coordinator never answers it",
		"On every host, the herdr app and Enjoy included, it starts an Antigravity (`agy`) developer or judge only on a machine where the owner has opted in.",
		"says the opt-in is unset, and starts no other agent in agy's place.",
		"The variable must be in the environment the host started the coordinator with",
		"run `hc server restart --fresh` from a terminal outside herdr in which `printenv ATEAM_AGY_UNATTENDED` prints `1`, then open a new coordinator terminal",
	} {
		if !strings.Contains(guide, s) {
			t.Errorf("docs/adoption.md lacks %q", s)
		}
	}
	// The host guide says every hold-my-beer judge starts as a reviewer does.
	if hosts := read(repoRoot(t), "docs/hosts.md"); !strings.Contains(hosts, "A coordinator starts every hold-my-beer judge with the same variable") {
		t.Error("docs/hosts.md lacks the hold-my-beer judge's ATEAM_ROLE=review launch")
	}
}

// spec: harness / Named milestone routing in coordinate and judge
func TestInitShipsNamedMilestoneRoute(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	// Literals from the judged design named-milestone-route-543 (D3-D5): the scoped next and its
	// missing-order gate ahead of the stop rule in both coordinator files, compare not applicable only
	// for a ruling on no run, and After: repairs bounded by the judge's question and evidence.
	gate := "that is a milestone-order gate, which takes precedence over this stop"
	shipped := map[string][]string{
		".agents/contracts/coordinator.md": {
			"Stop the whole run when `main` CI is red or `ateam state next` names nothing, with one exception:",
			"when the owner named a milestone and `ateam state next --milestone '<title>'` reports `milestone has no order`, " + gate + ".",
			"Every other reason `next` names nothing still stops the run, and you never coordinate another milestone's issue in its place.",
		},
		".agents/skills/coordinate/SKILL.md": {
			"When the owner named a milestone, run `ateam state next --milestone '<title>'` in place of `ateam state next`",
			"The one exception is `milestone has no order` on the milestone the owner named: " + gate + ".",
			"Ask the owner in step 4, or a judge under Hold-my-beer Mode, and never coordinate another milestone's issue in its place.",
			// #541's step-1 reconciliation stays beside the exception.
			"read every in-flight unit's latest handoff (`ateam state pickup`)",
		},
		".agents/contracts/judge.md": {
			"unless your question rules on no implementing run, as a milestone scope or order question does: then write `Compare: not applicable (no run ruled on)`. A proposal or review ruling always rules on a run.",
			"After an `Order:` edit, run `ateam state sync`, and only once it succeeds, `ateam state next`.",
			"edit an `After:` line only where your question and its evidence establish which milestone comes first, then sync and run `ateam state next` again, and quote each old and new line in your ruling.",
			"When they do not establish it, leave every `After:` line unchanged and name the ambiguity in your ruling as a separate ordering question, which you answer \"cannot decide\".",
		},
	}
	for rel, want := range shipped {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range want {
			if !strings.Contains(string(data), s) {
				t.Errorf("shipped %s lacks %q", rel, s)
			}
		}
	}
	if v := CheckParity(dir); len(v) != 0 {
		t.Fatalf("parity violations: %v", v)
	}
}

// spec: harness / Coordinator host capacity
func TestInitShipsHostCapacityCheck(t *testing.T) {
	dir := t.TempDir()
	if _, err := InitRepo(context.Background(), dir, Options{}); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	// Literals from the judge-approved proposal host-capacity-656 (D1 to D5):
	// one snapshot, validated per-machine limits, helpers closed first, a slot
	// kept for a judge or reviewer, a REQUEST CHANGES reviewer kept for the
	// same-session round, held launches named, and the all-developers-waiting
	// capacity deadlock named instead of retried.
	for rel, want := range map[string][]string{
		".agents/skills/coordinate/SKILL.md": {
			"use it only when it is digits only and at least 1; otherwise use its default.",
			"Sessions: `ATEAM_MAX_SESSIONS`, else the core count `getconf _NPROCESSORS_ONLN` prints.",
			"Reviewers: `ATEAM_MAX_REVIEWERS`, else that core count divided by 4, rounded down, at least 1.",
			"Free-disk floor in GiB: `ATEAM_MIN_FREE_GIB`, else 10, a starting heuristic, not a measured safe margin.",
			"run `hc ls --json` once per check and keep only entries whose `parent` is you",
			// Review round 1: hc 0.1.23's JSON has no labels, so classify by name.
			"tell them apart by `name`, since its JSON carries no labels: developers start `dev-`, judges `judge-`, architects `arch-` and reviewers `review-pr-`",
			"`df -Pk <repository root>`",
			"Close a reviewer under the same three conditions only once it is no longer needed: its latest record approves, its PR is closed or merged, or it declined further rounds.",
			"Keep a reviewer whose `Verdict: REQUEST CHANGES` round awaits fixes: it counts toward both caps, and the next round goes to it through the `--reviewer-session` line (step 3), which starts no new session.",
			"Close a developer run only once you have read its `closed` handoff, its wake-up has arrived and its `status` is `done`; never close any other developer run.",
			"On `closed`, run `ateam state sync`, count the unit done and close its terminal as Host Capacity step 3 says;",
			"First start the judges, architects and reviewers that units already started wait on",
			"Then start a developer only while live sessions plus one are under the session cap, so one slot stays free for a judge or reviewer.",
			"A run you cannot start now is held, never dropped, and you never stop a running session to make room.",
			"because every live session is a developer waiting on a judge, a reviewer or the owner, or a session cap below 2",
			"stop retrying that launch until the owner answers or a session ends.",
			"For the issue `next` names, once Host Capacity admits a developer, start",
			"once Host Capacity admits a reviewer (a retained reviewer's `--reviewer-session` round needs no new slot), run `ateam review request",
			"once Host Capacity admits it, start the judge",
			"every held launch with the limit it met, and any capacity deadlock with the actions that clear it.",
		},
		".agents/contracts/coordinator.md": {
			"Before every launch, run the skill's Host Capacity check",
			"never stop a running session or close a developer run before its `closed` handoff.",
		},
	} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range want {
			if !strings.Contains(string(data), s) {
				t.Errorf("shipped %s lacks %q", rel, s)
			}
		}
	}
	// The JSON hc ls prints carries no labels, so a snapshot classified by
	// role label counts nothing (review round 1 on PR #711).
	skill, err := os.ReadFile(filepath.Join(dir, ".agents", "skills", "coordinate", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(skill), "developers carry the label `role=developer`") {
		t.Error("shipped coordinate skill still classifies the hc ls --json snapshot by role label")
	}
}
