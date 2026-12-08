# Model routing and independent review

> **Status in this repository (ADR 0001, [`docs/adr/0001-review-gate-scope.md`](adr/0001-review-gate-scope.md)).** The merge gate that runs is `ateam review gate` (CI job `Merge check`, started through the wrapper `scripts/merge-check.sh`), as described in `AGENTS.md`. It requires `implemented-by:` and `reviewed-by:` lines, each naming an agent with its model and native effort in parentheses (`claude (opus, high)`), and a PR comment review record bound to one PR commit (see `.agents/contracts/reviewer.md` § Record) whose `reviewed-by:` run, once the policy exists, is the description's (#467). It passes the runs to `ateam review compare`, which fails only when the reviewer is weaker than an implementer by model tier, then effort band, in `.agents/review-policy.json` (ADR 0002, [`docs/adr/0002-model-tiers-and-effort-bands.md`](adr/0002-model-tiers-and-effort-bands.md); #82). A model or effort the policy doesn't map passes with an `unranked` note only when the other side is unranked too; an unranked run against a ranked one is a finding (#125). A placeholder effort (`unknown`, `n/a`, `na`, `?`) counts as no effort, which is a finding; `none` is a real codex effort. The two lines must name different agents only when the policy sets `cross_provider: true`; it is `true` here (#174), so the reviewer must be a different agent from every implementer.
>
> The system this document describes is **built and tested but switched off here**:
>
> - **Policy:** `.agents/review-policy.json` declares model tiers and effort bands only (ADR 0002, [`docs/adr/0002-model-tiers-and-effort-bands.md`](adr/0002-model-tiers-and-effort-bands.md), #81). It configures no routes, so `ateam review route` and `review check` fail closed, setup installs no route cards, and the dashboard reports `unconfigured`.
> - **JSON review records, reviewer-executed required checks and owner exceptions** are off. `ateam review check` is invoked by neither CI nor merge-check. ADR 0001 lists the triggers for enabling them.
>
> Roles (architect, developer, reviewer, coordinator, judge) and their default tier and band per task class are in ADR 0003, [`docs/adr/0003-roles-and-routes.md`](adr/0003-roles-and-routes.md). They are intent, not enforced; only the reviewer row is checked, by the merge gate above.
>
> Where this document says "approval blocks", it means `ateam review check`, not the merge gate.
>
> A repository whose AIP workflow forbids a second review record sets `"review_record": "aip"`; see [Review record mode](#review-record-mode-review_record).

Up to [Dashboard routing display](#dashboard-routing-display) this document describes the dormant path, to which the merge gate's tier-and-band rule above does not apply. The later sections (`design_paths`, hold-my-beer, `review_record`) describe live policy keys. ATeam validates project-approved model relationships and commit-bound review evidence. The reviewer must be a separate run that wrote none of the implementation and use a model approved as stronger than **every actual implementation model**. Same-provider review is allowed unless the project also requires provider separation. Reasoning effort is recorded separately; it never increases a model's rank.

If development already uses the highest approved model, approval blocks until an explicitly authorized owner grants a narrow exception. The exception waives superiority only. Independence, provider separation, verification, a passing verdict and fresh evidence still apply.

## Configure an approved policy

No model ranking is bundled or inferred from names, prices or benchmark scores. Existing repositories without `.agents/review-policy.json` keep working with `init` and `doctor`; review commands fail closed until configured. The owner must approve exact model identities and stronger-than relationships before use.

This is a schema illustration with **placeholder IDs, not a runnable model recommendation**. Replace the model identities, owner/reviewer forge logins and check names with approved project values:

```json
{
  "version": 1,
  "models": [
    {"id": "APPROVED-DEVELOPER-ID", "provider": "codex"},
    {"id": "APPROVED-REVIEWER-ID", "provider": "claude", "stronger_than": ["APPROVED-DEVELOPER-ID"]}
  ],
  "routes": {
    "developer": {"model": "APPROVED-DEVELOPER-ID", "effort": "medium"},
    "reviewer": {"model": "APPROVED-REVIEWER-ID", "effort": "high"}
  },
  "owners": ["project-owner"],
  "review_authors": ["review-bot"],
  "reviewer_checks": ["task verify"],
  "cross_provider": false
}
```

`reviewer_checks` lists checks the reviewer itself must run and pass at the current head. It is unrelated to `ATEAM_REQUIRED_CHECKS`, which lists the forge status contexts the merge gate requires ([the merge gate](adoption.md#the-merge-gate-on-github-and-gitea)). The old key name `required_checks` still parses until v0.5.0, `ateam doctor` warns while it is set, and a policy that sets both keys is rejected.

`stronger_than` comparisons are transitive and must be acyclic. Unknown IDs, unresolved inheritance, contradictory comparisons and malformed policies are rejected. Setup supports the `claude`, `codex` and `gemini` provider identities. They identify the client/provider route, not a cross-provider ranking.

```sh
ateam review setup --policy approved-policy.json
ateam doctor
ateam review route
```

Setup validates the policy structure and creates `.agents/review-policy.json`, canonical contracts and `.agents/routes/developer.md` / `reviewer.md` launch cards. Claude routes get a thin skill pointer; Gemini CLI routes get a custom-command pointer; Codex reads the canonical card directly. Gemini CLI is not Antigravity. There is no fabricated universal native-agent configuration.

Antigravity (`agy`) puts the effort in the model ID (`agy models` lists `gemini-4-neon-xhigh`). Write it split in PR lines and run arguments, like `reviewed-by: gemini (gemini-4-neon, xhigh)` or `gemini:gemini-4-neon:xhigh`. The suffixed ID reads as `unranked`. Orchestrator modes (`gemini-pro-orchestrator*`) mix models and stay unranked: name the model that ran. The `agy` run still claims its branch as `agy/<topic>` and its hooks, leases and handoffs say `agy`: the branch prefix names the host, the review line names the model family the gate ranks (#540). A line or run argument naming `agy` or `antigravity` is read as `gemini`, and ateam prints `gemini` (#703).

Setup checks all destinations and reserved pointers for non-selected providers before writing, preserves existing custom configurations and refuses symbolic-link destinations. Identical setup is idempotent. Local contract additions are allowed when canonical obligations remain intact. Unexpected I/O failures may leave the reported subset of new files; reconcile those files and retry. Setup never overwrites conflicts, even during a policy change: inspect and explicitly reconcile tracked policy/cards/pointers as a reviewed change. Doctor always checks the canonical role contracts, rejects orphan route cards/pointers without a policy, and checks configured policy validity and instruction drift; it does not certify runtime model selection or review approval. A structurally valid ceiling policy can be installed even though its route is ineligible without an exception.

`review route` checks model intent before work. After escalation, supply **all** actual implementation model IDs:

```sh
ateam review route --developer-models approved-dev-id,approved-escalated-id
```

The operator starts the native client with the indicated exact model and effort. Cards and pointers do not launch agents, pin a running client's model, enforce a sandbox or prove its identity. Report an unavailable route and stop; do not silently downgrade. Native runtime pinning and cryptographic model attestation are not implemented.

## Upgrade and troubleshooting

After installing a newer ATeam binary, run `ateam init` without `--force` and inspect its diff, then run `ateam doctor --check`. Initialization adds missing canonical contracts and preserves existing files; it does not migrate custom instructions or enable model review. Do not use `--force` as a general repair command: it overwrites generated files.

`model_tiers` goes stale as providers ship models, and nothing else tells you: a model in no tier passes the merge gate only as unranked, and a model in the wrong tier passes as that tier. `ateam doctor` warns when your tiers disagree with ateam's reference table or lack its entries, and when a host settings file names a model no tier ranks. Run `ateam doctor --models` after a provider release: it lists each provider's models with the key in your environment and warns on a newer member of a family you list (`gpt-6.2-astra` beside `codex:gpt-6-astra`) and on a listed ID the provider no longer serves, which can be a model offered only through a subscription client. The result is cached in `.ateam/models.json` for 24 hours; delete the file to ask again. Doctor never edits the policy: fix it in a gate-approved pull request (#505). Within a tier, entry order is the order `ateam review request` offers eligible reviewers, and with no `--reviewer` it launches the first, so a team that prefers one reviewer lists it first; doctor ignores the order (#704).

| Symptom | Resolution |
| --- | --- |
| Missing or drifted canonical contract, even without policy | Use `ateam init` to add missing contracts. For existing customized contracts, reconcile the canonical obligations explicitly while retaining project additions; doctor does not repair them. |
| Unexpected reserved provider pointer | Inspect the reported `.claude/skills/ateam-{developer,reviewer}/SKILL.md` or `.gemini/commands/ateam-{developer,reviewer}.toml`. Reconcile stale pointers from the previous provider as a reviewed change, preserving any custom content elsewhere before removing an obsolete pointer. Setup refuses existing inactive pointers, including dangling links, before writing. |
| Orphan route card or pointer after policy removal | Decide whether to restore the approved policy or retire the obsolete instructions in the same reviewed change. Doctor checks these paths even without policy. |
| Setup conflicts while changing policy | Review the policy, role cards, and selected provider pointers together. Setup preserves existing conflicting files; explicitly reconcile them before retrying. |
| Route rejects a ceiling model | Do not downgrade the developer silently. Arrange the explicit owner exception described below; `route` itself has no exception flag, and the commit-bound waiver is evaluated by `review check`. |
| Check reports missing baseline policy or stale scope | Land initial policy separately, ensure the checkout contains the current default-branch base, and use fresh evidence for the current head and governing policy. Candidate policy cannot grant its own approval. |

Doctor checks files and parity, not approval or runtime identity. A linked provider directory without a reserved role pointer is not itself an inactive-pointer conflict; selected generated destinations still refuse symbolic links.

## Review and record evidence

Follow [the developer contract](../.agents/contracts/developer.md) and [the independent reviewer contract](../.agents/contracts/reviewer.md). The reviewer examines the complete diff and affected callers, tries to refute findings, and reports concrete mechanisms and corrections. Only the author changes the deliverable. Use native read-only controls when available and disclose any enforcement gap.

A record contains version, repository identity, full base/head commits, the SHA-256 digest of the exact governing policy bytes, every implementer run, the reviewer run, read-only attestation, verdict, findings, checks and limitations. Runs contain `id`, `model`, `provider` and `effort`. Each check names its `commit`, `status` (`passed`, `failed`, `unavailable` or `skipped`) and `source` (`reviewer` or `implementer`) so reviewer-run evidence remains distinct from implementer reports. Required checks need reviewer-executed passing evidence at the current head; an implementer report alone does not satisfy them. Unavailable evidence is not a pass. `approve` requires no unresolved `blocking` or `high` findings and all configured verification.

A schematic record follows; replace every placeholder with the actual full commit/digest and run metadata:

```json
{
  "version": 1,
  "repository": "github:https://api.github.com/owner/repo",
  "base": "FULL_BASE_COMMIT_SHA",
  "head": "FULL_REVIEWED_HEAD_SHA",
  "policy_digest": "SHA256_OF_EXACT_BASELINE_POLICY_BYTES",
  "implementers": [{"id": "developer-run-1", "model": "APPROVED-DEVELOPER-ID", "provider": "codex", "effort": "medium"}],
  "reviewer": {"id": "independent-review-run-1", "model": "APPROVED-REVIEWER-ID", "provider": "claude", "effort": "high"},
  "read_only": true,
  "verdict": "approve",
  "findings": [],
  "checks": [{"name": "task verify", "commit": "FULL_REVIEWED_HEAD_SHA", "status": "passed", "source": "reviewer"}],
  "limitations": ["Runtime model identity and implementation completeness are attestations."]
}
```

An authorized reviewer posts a PR issue comment whose exact first line is `ateam-review`, followed by the record JSON. If superiority needs a waiver, a login in the trusted policy's `owners` posts a separate comment beginning `ateam-review-exception`, followed by an exception JSON object with `version`, `repository`, `head`, `reviewer_model`, `policy_digest` and nonempty `reason`. An exception is specific to that head, reviewer model and policy revision; it is not a permanent exemption.

For example, the owner posts the following comment body after replacing every placeholder with the reviewed values. The first line must be the marker shown; do not include the surrounding Markdown code fence in the posted comment. Owner identity comes from the authenticated comment author, not a JSON field.

```text
ateam-review-exception
{
  "version": 1,
  "repository": "github:https://api.github.com/owner/repo",
  "head": "FULL_REVIEWED_HEAD_SHA",
  "reviewer_model": "APPROVED-REVIEWER-ID",
  "policy_digest": "SHA256_OF_EXACT_BASELINE_POLICY_BYTES",
  "reason": "Implementation used the highest approved model; I authorize this independent reviewer for this commit only."
}
```

This waiver does not replace the review record or waive independence, configured provider separation, required checks, or a passing verdict. New commits require fresh scoped evidence.

```sh
ateam review check --pr 15 --record-comment 12345
ateam review check --pr 15 --record-comment 12345 --exception-comment 12346
task review:check -- --pr 15 --record-comment 12345
```

These commands fetch evidence; they do not post comments or grant approvals on the forge. The checker requires the clean local HEAD to match the live PR head and requires the PR to target the repository default branch, verifies its repository/ref and live branch SHA through forge metadata, and reads policy from that verified commit. Initial policy adoption therefore needs a separate owner-authorized configuration PR merged into the baseline; a candidate branch cannot approve its own policy or add itself as an exception owner. The checker authenticates the comment author against `review_authors` (review) or `owners` (exception), binds evidence to the repository/base/head/policy and rejects missing edit metadata or known edited comments, rereads the exact comments, and rereads PR revisions to detect movement. Post fresh comments instead of editing evidence. GitHub and Gitea inputs have the same validation requirements. Missing, partial or unavailable evidence blocks approval.

Repository identities use `github:https://api.github.com/owner/repo` or `gitea:https://host/owner/repo`. Forge timestamps may have only second-level precision: equal creation/update timestamps cannot prove that no same-tick edit occurred before validation. Original comment authorship is authenticated, but current body authorship is not proven against every malicious writer. A shared forge login and self-reported model metadata remain attestations. They cannot prove who controlled the original model run, that every implementer was disclosed, that the reviewer never wrote implementation, or that a shared owner login represents a separate human. State these limits in the review. A successful eligibility result alone is never substantive code approval.

Every changed head or governing policy invalidates old `ateam review check` evidence and exceptions. Limitation: `validateBinding` (`internal/review/record.go`) binds to the exact head with no exemption. Under a ruleset that requires an up-to-date branch, every PR therefore needs a fresh record and a fresh reviewer-executed check after its merge-of-`main` commit. The intended rule, which merge-check already enforces for its own records (#75), keeps a record valid across a merge of `main` that touches none of the PR's files and across documents-only commits. `validateBinding` does not implement that exemption yet; implement it before enabling `ateam review check` as a gate. `ateam review check` has no docs-only relaxation or filename classifier. The merge gate that runs does: `scripts/merge-check.sh` treats a PR as documents only when every changed path ends in `.md`, or is under `openspec/` and ends in `.yml`, `.yaml` or `.json`. Agent instruction files are always code: `AGENTS.md` and `CLAUDE.md` at any depth, `.agents/protocol.md`, `.agents/rules-index.md`, and paths under `.claude/agents/`, `.agents/contracts/`, `.agents/skills/` and `.claude/skills/` (#606). A documents-only PR needs no review lines. Review instructions, policy, executable Markdown and both sides of renames still receive substantive review; a `.md` suffix does not exempt them from the reviewer contract. Hooks do no network/model work and the existing two-tool MCP interface remains unchanged.

Review evidence uses the read-role token first: trimmed `ATEAM_TOKEN_READ`, else `ATEAM_TOKEN_WRITE`. With neither set, Gitea uses trimmed `GITEA_TOKEN`, falling back to trimmed `ATEAM_GITEA_TOKEN`, and GitHub uses trimmed `GH_TOKEN`, then `GITHUB_TOKEN`; whitespace-only values do not suppress the fallback.

## Dashboard routing display

The PM dashboard shows the selected repository's configured developer and reviewer model IDs, providers and reasoning efforts. `GET /api/model-routing` returns the same `model_routing` summary included in `GET /api/state`; both use existing read authentication and `Cache-Control: no-store`. Refresh the page to re-read policy.

Statuses are `eligible` (configured routes pass policy eligibility), `blocked` (valid policy with ineligible routes, including a reason), `unconfigured` (missing policy), `invalid` (malformed or over 1 MiB), and `unavailable` (read failure or unsafe/non-regular file). Eligible and blocked summaries include `developer`, `reviewer` and `policy_digest`; each route has `model`, `provider` and `effort`. Other states omit route metadata. The read is confined to the selected repository and does not expose policy owners or review authors.

This is a read-only view of local configuration, not trusted default-branch PR approval evidence or live model identity. It does not launch agents, edit policy, apply owner exceptions, or verify generated route-card drift. Effort remains separate from model strength and Ponytail mode.

## Design-track trigger paths (`design_paths`)

A repository names the files where a small diff has a large consequence as `design_paths`, a list of repository-relative slash globs in `.agents/review-policy.json`. Each glob uses Go `path.Match` syntax, and a trailing `/**` covers everything below a directory. Example: `"design_paths": ["src/arming.rs", "src/actuator/**"]`. The list is in the policy, not `.agents/ateam.json`, because deleting an entry weakens a gate. Only the owner's gate approval changes it.

`ateam state spec-check [--base <ref>]` diffs the merge base of the ref and `HEAD` against the working tree, untracked files included. A changed path that matches a glob fails the check unless the same diff adds or modifies an `openspec/changes/*/design.md` or `openspec/changes/archive/*/design.md`. The failure names the path and the glob. Without `--base`, spec-check tries `origin/<default_branch>`, then `origin/main` or `origin/master`. When none resolves, or the clone is too shallow for a merge base, it prints `design paths: not checked` and does not fail. An explicit `--base` that cannot resolve fails. In CI, check out full history (`fetch-depth: 0`) and pass the PR base, as ateam's own `ci.yml` does. Set `PR_BASE_REF: ${{ github.base_ref }}` in the step's `env` and run `ateam state spec-check --base "origin/$PR_BASE_REF"`. Never interpolate the expression straight into `run:`, because a branch name can contain `$(...)`. The MCP `spec_check` action runs the same check against the default base.

The check confirms that a design exists in the diff, not that it covers the path. Review judges that.

## Hold-my-beer mode (`hold_my_beer`)

`.agents/review-policy.json` takes an optional `"hold_my_beer"` boolean, off when absent (#424). Turning it on is a gate-file change the owner approves. While it is on, a coordinator in default mode starts a judge ([judge contract](../.agents/contracts/judge.md)) instead of asking the owner to approve a proposal and its design, answer a design question marked for the owner or a developer's question, rule after a third `Verdict: REQUEST CHANGES`, set milestone scope and order, rule a `status:needs-decision` issue, or clear a `status:blocked` issue whose `Depends on:` issues `ateam state queue-check` reports all closed. The proposal of a change whose developer handoff names a gate file it will touch stays the owner's (#608) unless the gate-proposal opt-in below is on; gate-file approval and releases always stay the owner's.

- **Gate-file proposals (`judge_gate_proposals`).** An optional boolean, off when absent (#702), that lets the judge approve the proposal of a change whose `tasks.md` names a gate file as it does any other. It is inert unless `hold_my_beer` is also on, and only the policy committed on the default branch counts for both keys, read as `compare` reads it, so a pull request that turns it on cannot get its own proposal judged. The `gate-change-approved` at the live head stays the owner's, and turning the setting on is itself a gate-file change.
- **Record.** A judge approves a proposal with its own line below `Approved-by:`: `Judged-by: <agent> (<model>, <effort>) sha256:<12 hex>`. The digest leaves out both lines, so it is the one the owner would approve with, and filling either line never changes it. A filled `Approved-by:` wins. It removes the approval hold with it and leaves both edits uncommitted, and the developer run that claimed the pull request commits them in one commit naming the judge, because a codex judge's `workspace-write` sandbox refuses git writes (#585). The judge also posts one comment, with the forge CLI and never a connector tool, holding the question, its `Judged-by:` line, the evidence it read and the `ateam review compare` output. Rulings that are not on a proposal are only that comment.
- **Checks.** With the opt-in on, `spec-check` treats a judged approval like an owner's for staleness, `spec-queue` labels it `judged by <agent> (<model>, <effort>)`, and the `ateam/proposal` status reads `judged by <agent> (<model>, <effort>)`. With it off, a filled `Judged-by:` fails `spec-check` with `judged approval without hold_my_beer`, even beside an owner's approval. `task merge:check` notes a judged change as `judged by <agent>, not owner-reviewed` and its verdict is unchanged.
- **Strength.** The coordinator runs `ateam review compare` for the judge against every run it rules on before it starts the judge, and requires a different agent from the author while `cross_provider` is `true`. Nothing checks this afterwards; the `Judged-by:` line is self-reported, like `reviewed-by:` (ADR 0001). Compare, like `ateam review request`, ranks by `.agents/review-policy.json` as committed on the default branch (`origin/<default>` first, then the local branch; `default_branch` in `.agents/ateam.json`, else `main` then `master`), never the checkout's copy unless no such ref exists, and prints the source on its `compare: policy:` line (#509). It never fetches, so run `git fetch` first when `origin/<default>` may be stale.
- **Return.** The judge sends the coordinator a fixed wake-up line through the host's `[notify]` once its comment is posted, and the coordinator messages the developer run to resume. A design question and its proposal's approval take two judge runs: the question first, then, after the developer updates `design.md`, the approval.
- **Labels.** A judge removes only the status label it was asked about and never adds one. On `status:needs-decision` its comment carries a `Ruling:` line, which `ateam state queue-check` reads as the recorded decision and reports if the label stays. On `status:blocked` it removes the label only after quoting each `Depends on:` issue as closed and each pull request as merged; any other blocked issue stays the owner's. `gate-change-approved` and `class:flake` stay the owner's. The coordinator never changes labels in either mode.
- **Review.** A judge never writes a review record or turns a rejection into an approval. After a third rejection it rules which findings block, or rules an outside design read by an architect run when they share one mechanism (#639); a fresh reviewer re-reviews, and the pull request still merges only on `Verdict: APPROVE`.

## Review record mode (`review_record`)

This section is about the merge gate's review record, not the dormant path. `.agents/review-policy.json` takes an optional `"review_record"`: `"pr-comment"` (the default when the key is absent) or `"aip"`. Policy validation rejects any other value (owner ruling on #130, 2026-10-26; ADR 0002 addendum).

- **`pr-comment`.** The record is the PR comment described in `.agents/contracts/reviewer.md` § Record, read by `task merge:check`. `ateam init` output is byte-identical to a repository with no `review_record` key.
- **`aip`.** For repositories that follow an external review workflow called AIP, which ateam does not ship, where only the project's own reviewer agent writes review records and branches merge `--ff-only` with no PR. The review record is the archived `openspec/changes/archive/<date>-<id>/review-implementation.md` (AIP's REVIEW-002 format) with `Verdict: PASS`, plus a matching `approval.md`. ateam agents never post a `reviewed-by:` PR comment. `task merge:check` does not apply and does not read file records. When the policy sets `aip` before `ateam init` runs, init writes this text into `.agents/protocol.md` (the claim line, Claim, Verify and Close: no draft PR, no `gh pr merge --squash --auto` or Gitea squash, the branch lands by the project's own `--ff-only` merge), the `AGENTS.md` and `.agents/rules-index.md` merge-check and Close rows (same row counts), the reviewer contract's § Record, and the `review-pr` skill, which then checks a record with `compare --reviewer-record` instead of posting a comment. Doctor accepts either `review-pr` variant. `ateam review setup` and `ateam doctor` expect the matching contract, so changing the value on an initialized repository shows as contract drift to reconcile by hand. An unreadable or invalid policy fails `ateam init`.

Under `aip`, check reviewer strength from the record:

```sh
ateam review compare --implementer claude:sonnet:high \
  --reviewer-record openspec/changes/archive/2026-10-26-example/review-implementation.md
```

`--reviewer-record` replaces `--reviewer`. Compare ignores everything inside ``` or ~~~ code fences, in the record and in `approval.md`, so a fenced example never counts. It reads the record's `## Verdict` section and needs exactly one `**Stage**: implementation`, one `**Verdict**: PASS` and one `**Reviewer**:` field (a blank duplicate counts as a second field) whose value starts with `<agent> (<model>, <effort>)` (for example `claude (opus, high), agent type example-reviewer`). It also needs `approval.md` in the same folder with a row `| implementation | <approver> | <date> | <digest> |` whose digest is the SHA-256 of the record. A missing or non-PASS verdict, a missing or non-matching approval, or a Reviewer value with no agent run is a finding (exit 1), and the tier-and-band comparison still runs when the Reviewer parses. An unreadable record or approval file exits 2. Compare checks only these fields; the project's own gate owns the rest of REVIEW-002 (the Manifest digests and the Findings table).
