# Model review Specification

## Purpose

Define explicit project model routing, stronger independent review, scoped owner exceptions and current evidence validation across GitHub and Gitea.
## Requirements
### Requirement: Stronger independent reviewer

On the dormant `review route` / `review check` path, ATeam SHALL require a reviewer run that contributed no implementation and whose actual model is explicitly approved as stronger than every implementation model in the governing project policy. Reasoning effort SHALL be recorded separately and SHALL NOT substitute for model superiority. Same-provider review SHALL be permitted by default; configured cross-provider review SHALL be an additional constraint.

#### Scenario: Stronger model on the same provider

- **WHEN** an independent reviewer uses a model approved as stronger than every implementation model and cross-provider review is not required
- **THEN** the model/provider eligibility checks pass without asserting that the code review itself passed

#### Scenario: Equal model with higher reasoning effort

- **WHEN** the reviewer uses the developer's model with higher reasoning effort and no applicable owner exception exists
- **THEN** approval is blocked

#### Scenario: Different provider without an approved comparison

- **WHEN** a reviewer uses a different provider but policy does not establish superiority over every implementation model
- **THEN** model eligibility is not established and approval is blocked

#### Scenario: Unknown or inherited model identity

- **WHEN** an actual implementation or reviewer model is unknown or inheritance has not been resolved
- **THEN** ATeam reports the missing identity and blocks approval

### Requirement: Explicit owner exception at the model ceiling

When no eligible stronger reviewer is available, ATeam SHALL block approval unless the owner explicitly grants a superiority exception scoped to the reviewed commit, reviewer model and governing policy revision, with owner identity and reason. It SHALL NOT silently reduce developer capability or substitute equal-tier review. An exception SHALL NOT waive independence, other configured constraints, required checks, current evidence or the review verdict.

#### Scenario: Highest approved model without an exception

- **WHEN** implementation used the highest approved model and there is no applicable explicit owner exception
- **THEN** approval remains blocked and the reason identifies the missing eligible reviewer

#### Scenario: New commit after an exception

- **WHEN** the head commit changes after the owner grants an exception
- **THEN** the previous exception does not authorize approval of the new commit

### Requirement: Current and independently attributed review evidence

ATeam SHALL bind review evidence to repository, base, head and policy digest, all implementation runs, and an independent reviewer. Only configured review authors may submit approving evidence. Required checks SHALL have reviewer-executed passing evidence at the current head; reported results are distinct. Changed head or governing policy SHALL invalidate approval. All files, including instructions and rename paths, require review without a Markdown exemption.

#### Scenario: Stale approving record

- **WHEN** an approving review record names a different head or policy revision
- **THEN** approval is blocked pending current evidence

#### Scenario: Model eligible but review requests changes

- **WHEN** the reviewer model is eligible but the review verdict requests changes or required evidence is missing
- **THEN** approval is blocked

#### Scenario: Markdown role contract changes

- **WHEN** a role contract changes or is renamed into an ordinary Markdown path
- **THEN** it remains review-sensitive and cannot bypass the substantive review gate

### Requirement: Portable enforcement and honest trust boundaries

ATeam SHALL validate GitHub/Gitea evidence equivalently, preserve custom setup, diagnose drift, retain two MCP tools and keep network/model launches out of hooks. Model/session/check claims are attestations, not runtime proof. Missing evidence SHALL block approval. Governing policy and owner authority SHALL come from the verified repository default branch, never a candidate-chosen target or candidate policy edit.

#### Scenario: Missing forge evidence

- **WHEN** either forge cannot provide complete review evidence
- **THEN** validation reports the unavailable evidence and does not grant approval

#### Scenario: Existing custom adapter conflicts with policy

- **WHEN** doctor detects that a custom adapter disagrees with the governing model policy
- **THEN** it reports the conflict without silently overwriting the configuration

#### Scenario: Candidate branch weakens its own policy

- **WHEN** a branch changes reviewer policy or exception authority without an authorized policy transition
- **THEN** that change alone does not make the branch eligible for approval

#### Scenario: Candidate targets a permissive branch

- **WHEN** a PR targets a branch other than the verified repository default branch, or its base repository or revision does not match that branch
- **THEN** the gate refuses to treat that target's policy as trusted authority

### Requirement: Explicit setup and portable routing

ATeam SHALL install owner-approved model policy and portable role instructions only through explicit setup. Setup SHALL preserve custom files and refuse conflicts before writing. Routing SHALL select configured models without launching agents, changing native model settings or claiming runtime attestation. Missing policy SHALL block review commands while preserving existing init/doctor compatibility.

#### Scenario: No project-approved model ranking

- **WHEN** no review policy has been installed
- **THEN** route/check refuse approval without inventing model comparisons

#### Scenario: Configured role cards drift

- **WHEN** generated role instructions no longer match the policy
- **THEN** doctor reports drift without overwriting custom configuration

#### Scenario: Reserved pointer belongs to an inactive provider

- **WHEN** a reserved role pointer exists for a provider not selected by the policy, including a dangling symbolic link
- **THEN** setup refuses before writing and doctor reports the exact path without deleting it; unrelated linked provider directories without a role pointer remain compatible

#### Scenario: Canonical contracts without configured policy

- **WHEN** no review policy is installed and a canonical contract is missing or drifted, or reserved route cards or provider pointers remain
- **THEN** doctor reports each invalid artifact while a freshly initialized repository remains valid

#### Scenario: Known edited owner exception

- **WHEN** a comment lacks valid creation/update timestamps, has unequal timestamps, or changes while validation runs
- **THEN** the gate rejects it and requires a fresh comment, without claiming that timestamp equality proves body authorship

#### Scenario: Architect contract drift

- **WHEN** `.agents/contracts/architect.md` is missing a paragraph of the generated architect contract
- **THEN** `ateam review setup` refuses before writing and doctor reports the path, while an architect contract that adds its own paragraphs to the generated ones remains valid

### Requirement: Read-only dashboard model routing

The authenticated dashboard API SHALL expose configured developer and reviewer model IDs, providers and reasoning efforts separately from model strength, Ponytail discipline mode, runtime identity and PR approval. The UI SHALL render eligible, blocked, unconfigured, invalid and unavailable states with textual reasons.

#### Scenario: Safe routing reads

- **WHEN** routing is read or refreshed
- **THEN** Blocked routes SHALL retain configured identities; missing, unreadable or malformed policy SHALL never imply eligibility. Reads SHALL be bounded to 1 MiB and confined to regular policy files within the selected repository. Routing reads SHALL NOT mutate policy or launch models. Responses SHALL prohibit caching and re-read policy on refresh.

#### Scenario: Configured eligible and blocked routes

- **WHEN** the selected repository contains a valid review policy
- **THEN** API and UI display exact developer/reviewer model, provider and effort, with eligibility determined by the existing policy validator and a reason when blocked

#### Scenario: Absent or unusable policy

- **WHEN** policy is absent, malformed, oversized, unreadable or not a regular confined file
- **THEN** the routing summary reports unconfigured, invalid or unavailable as appropriate without failing the rest of the dashboard or presenting routes as eligible

#### Scenario: Authenticated fresh display

- **WHEN** a client requests routing or refreshes the dashboard after policy changes
- **THEN** existing read authentication applies, mutation methods are rejected, and the latest non-cacheable summary is returned without changing the policy

#### Scenario: Honest rendering

- **WHEN** the panel receives routing metadata or no metadata from an older server
- **THEN** it displays escaped exact identities and arbitrary effort strings, or unavailable for absent metadata, and explains that configuration is neither runtime identity nor PR approval and effort is separate from strength and Ponytail mode

### Requirement: Model tiers and effort bands policy

ATeam SHALL accept a governing policy that declares `model_tiers` (`frontier`, `workhorse`, `light`, each a list of `claude:`, `codex:` or `gemini:` model names) and `effort_bands` (for each of `claude`, `codex` and `gemini`, native effort values listed under `low`, `mid` and `high`) per ADR 0002. Tier entries SHALL be unique across tiers and name a supported provider. Each provider SHALL map at least one effort value, and no value SHALL appear twice for one provider.

#### Scenario: Tiers-only policy

- **WHEN** `.agents/review-policy.json` declares only `version`, `model_tiers`, `effort_bands` and `cross_provider`
- **THEN** the policy parses, `ateam doctor --check` reports no review violations, and `ateam review route` exits non-zero stating that the policy declares model tiers only
- **AND** the policy configures no routes: `review route` and `review check` fail closed naming the missing routes, setup and doctor install and expect no route cards, and the dashboard reports `unconfigured`

#### Scenario: Malformed tiers

- **WHEN** a tier entry lacks a supported provider prefix, appears in two tiers, a provider maps no effort values, an effort value repeats for one provider, or routes, owners, review authors or required checks appear without models
- **THEN** the policy is rejected

### Requirement: Not-weaker reviewer by tier and effort band

`ateam review compare --implementer <agent:model:effort>... --reviewer <agent:model:effort>` SHALL apply ADR 0002 rule 2 to `.agents/review-policy.json`: the reviewer passes when its model tier is stronger than every implementer's, or the tiers are equal and its effort band is equal or higher. Compare SHALL exit 0 on a pass, 1 on a finding, and 2 when it cannot decide (bad arguments or an invalid policy).

#### Scenario: Reviewer not weaker

- **WHEN** the reviewer's tier is stronger, or the tiers are equal and the reviewer's band is equal or higher, for every implementer
- **THEN** compare exits 0

#### Scenario: Reviewer weaker

- **WHEN** the reviewer's tier is weaker than any implementer's, or the tiers are equal and its band is lower
- **THEN** compare exits 1 and names the weaker pair

#### Scenario: Unranked or missing effort

- **WHEN** a model or effort is missing from the policy maps (model text matches tier entries ignoring case, with a run of spaces matching one hyphen)
- **THEN** compare passes with an `unranked` note only when both runs of the compared pair are unranked; when one side is ranked it exits 1 naming the unranked side and, for a model, the tier entries its text begins (`GPT-6` suggests `gpt-6-astra`); an unmapped effort matters only between runs of equal tier
- **AND** when a run names no effort, or names a placeholder (`unknown`, `n/a`, `na`, `?`, any case; `none` is a codex effort, not a placeholder), compare exits 1 asking for one

#### Scenario: No policy

- **WHEN** `.agents/review-policy.json` does not exist
- **THEN** compare prints `skipped: no policy` and exits 0

### Requirement: Review record mode

`.agents/review-policy.json` SHALL accept an optional `review_record` of `pr-comment` (the default when absent) or `aip` and reject other values. Under `pr-comment`, `ateam init` output SHALL be unchanged. Under `aip`, init, review setup and doctor SHALL name the archived `review-implementation.md` with `Verdict: PASS` and a matching `approval.md` as the review record, with no `reviewed-by:` PR comment and no merge-check.

#### Scenario: Default record mode is unchanged

- **WHEN** the policy has no `review_record`, or sets `pr-comment`, and `ateam init` runs
- **THEN** every generated file is byte-identical to the output with no policy, and `.agents/protocol.md` still asks for a PR comment starting `reviewed-by: <agent> (<model>, <effort>)`

#### Scenario: AIP record mode

- **WHEN** the policy sets `review_record: aip` and `ateam init` or `ateam review setup` runs
- **THEN** the protocol, both rule rows and the reviewer contract name the archived `review-implementation.md` with `Verdict: PASS` and a matching `approval.md`, say ateam agents never post a `reviewed-by:` PR comment and that `task merge:check` does not apply, no longer mention `Reviewed at`, the protocol's Claim and Close and the Close rule rows name no draft PR, `gh pr` command or squash merge but the project's own `--ff-only` merge, the `review-pr` skill checks a record with `ateam review compare --reviewer-record` instead of posting a comment, every other generated file is unchanged, and `ateam doctor --check` passes

#### Scenario: Unknown record mode

- **WHEN** the policy sets `review_record` to any value other than `pr-comment` or `aip`
- **THEN** policy validation rejects it and `ateam init` fails without writing a file

### Requirement: Reviewer run from a review record

`ateam review compare --reviewer-record <path>` SHALL take the reviewer run from the Reviewer field (`<agent> (<model>, <effort>)`) of a REVIEW-002 implementation record and apply the tier-and-band comparison. A record without exactly one Verdict section, `Stage: implementation`, `Verdict: PASS` and parseable Reviewer, or without a sibling `approval.md` row `implementation` holding the record's SHA-256, SHALL be a finding (exit 1). merge-check SHALL NOT read file records.

#### Scenario: Reviewer run from an approved record

- **WHEN** `ateam review compare --implementer <run>... --reviewer-record <path>` names a record with `Verdict: PASS`, a Reviewer starting `<agent> (<model>, <effort>)`, and a sibling `approval.md` whose `implementation` row holds the record's SHA-256
- **THEN** compare applies the tier-and-band comparison to that reviewer run and exits 0 when it is not weaker, 1 when it is weaker
- **AND** a `## Verdict` example inside a ``` or ~~~ code fence elsewhere in the record does not count as a second Verdict section

#### Scenario: Rejected record

- **WHEN** the record's verdict is not `PASS`, `approval.md` is missing or holds no `implementation` row with the record's digest, the Reviewer value names no `claude`, `codex` or `gemini` run, or the Verdict section or one of its fields is missing or repeated (a blank duplicate counts), or the only Verdict section or approval row is inside a ``` or ~~~ code fence
- **THEN** compare prints each finding and exits 1; an unreadable record exits 2, and giving both `--reviewer` and `--reviewer-record` exits 2

### Requirement: Review launch policy
`.agents/review-policy.json` SHALL accept an optional `review_launch` of `manual` (the default when absent) or `agent` and reject other values. Under `manual` the implementing session SHALL stop at ready-for-review and SHALL NOT start the reviewer. Under `agent` the implementing session MAY start the reviewer through its host. The key SHALL NOT change the meaning of `cross_provider`.

#### Scenario: Default is manual
- **WHEN** the policy has no `review_launch`
- **THEN** it parses as `manual`, `ateam doctor --check` reports no review violation, and `ateam review request` never executes a command

#### Scenario: Unknown launch value
- **WHEN** `review_launch` is any value other than `manual` or `agent`
- **THEN** policy validation rejects it naming the two accepted values

### Requirement: Review request spec
`ateam review request <pr>` SHALL print one JSON object naming the PR, its head sha, the reviewer's prompt (`$review-pr <n>` for codex, else `/review-pr <n>`), the implementer runs, the eligible reviewer runs, the detected host, `return_to`, and a `launch` field of `manual`, `printed`, or `executed`. It SHALL execute a host manifest `launch` command only when `review_launch` is `agent`, as an argument array without a shell.

#### Scenario: Eligible runs
- **WHEN** the policy ranks the implementers
- **THEN** `eligible` lists each model whose tier is not below every implementer's, from another provider when `cross_provider` is set, at the highest implementer band
- **AND** when the required effort band is `low` and the provider's low band lists `low` alongside `none` or `minimal`, candidate selection uses `low`

#### Scenario: Frontier implementer under cross-provider
- **WHEN** the PR body says `implemented-by: claude (opus, high)` and the policy sets `cross_provider: true`
- **THEN** `eligible` lists only frontier models of codex and gemini at the `high` band

#### Scenario: Manual never executes
- **WHEN** `review_launch` is `manual` and a manifest with `launch` exists
- **THEN** the object is printed with `launch: manual` and no command runs

#### Scenario: Agent executes the manifest
- **WHEN** `review_launch` is `agent` and the detected host's manifest has `launch`
- **THEN** the expanded argument array runs without a shell and the object says `launch: executed`

#### Scenario: Offline without implementers
- **WHEN** no `--implementer` flag is given and the PR body cannot be fetched
- **THEN** the command exits 2 naming the flag

#### Scenario: Reviewer the gate would reject
- **WHEN** a host manifest exists and the `--reviewer` run, or the first eligible run when none is given, shares an implementer's provider under `cross_provider`, fails the comparison against an implementer, or does not exist
- **THEN** the command exits 2 with the reason, runs no command and prints no tool text

#### Scenario: Launch without a way back
- **WHEN** a host manifest's `launch` tool or command names `{return_to}` and neither `--return-to` nor the host's environment supplies one
- **THEN** the command exits 2 naming `--return-to`, runs no command and prints no tool text
- **AND** with `--dry-run` it prints the same line as a warning and exits 0

#### Scenario: Head from the PR
- **WHEN** `--implementer` is given and the command runs from a checkout whose `HEAD` is not the PR's head
- **THEN** `head_sha` is the PR's head read from the forge
- **AND** when the PR cannot be read the command exits 2 naming its head and prints nothing

#### Scenario: Prompt follows the reviewer's agent
- **WHEN** the `--reviewer` run, or the first eligible run when none is given, is codex
- **THEN** `prompt` and every expanded `{prompt}` are `$review-pr <n>`
- **AND** for a claude or gemini reviewer, or when no run is eligible, they are `/review-pr <n>`

### Requirement: Review notify text
`ateam review notify` SHALL send only the fixed text `review record for PR #<n> landed at <sha>; run ateam state sync, then ateam state pickup`, followed by `; to re-review after fixes run ateam review request --reviewer-session <id> --return-to <return_to> <n>` when the reviewer's own session is known, to the launch spec's `return_to` through the host manifest's `notify` command. It SHALL print the host tool when there is no `notify` and send nothing on `cli`.

#### Scenario: Hostile record body
- **WHEN** the review record comment carries shell text and the different-writer warning line
- **THEN** the message sent is the fixed text and nothing from the comment

#### Scenario: Reviewer session in the text
- **WHEN** the reviewer's session comes from its environment or `--from` and is one line of `[A-Za-z0-9._:-]`
- **THEN** the message ends with the re-review clause naming that session and the `--return-to` it was sent to
- **AND** a session or `--return-to` holding any other character exits 2 and sends nothing

#### Scenario: A return_to on the cli host
- **WHEN** the host resolves to `cli` and `--return-to` names a session
- **THEN** nothing is sent, the command exits 1, stdout carries the message and the target to deliver by hand, and stderr names `ATEAM_HOST`
- **AND** with no `--return-to` on `cli` it exits 0 and prints nothing

#### Scenario: No return_to on a host with a notify action
- **WHEN** the host's manifest has a `[notify]` command or tool and `--return-to` is not given, even when the environment names the reviewer's own pane or thread
- **THEN** the command exits 2 naming `--return-to` and sends and prints no message
- **AND** a `--return-to` equal to the reviewer's own session, from the environment or `--from`, exits 2 and sends nothing

### Requirement: Re-review to the reviewing session
`ateam review request --reviewer-session <id> <pr>` SHALL send the fixed re-review text to `<id>` through the host manifest's `notify` action only when the cached newest record is `REQUEST CHANGES` or `APPROVE` at a sha other than the PR head and its reviewer run passes the gate comparison against the current implementers; otherwise, or with `--fresh`, it SHALL print the fresh launch spec naming why.

#### Scenario: Same reviewer after changes requested
- **WHEN** the cached record is `REQUEST CHANGES` at an older sha and its run still passes the comparison
- **THEN** the re-review text naming the record sha and the head is sent to the reviewer session and no launch runs

#### Scenario: Same reviewer after an approved PR moved
- **WHEN** the cached record is `APPROVE` at an older sha, as after a catch-up merge of `main` touching the PR's files, and its run still passes the comparison
- **THEN** the re-review text naming `APPROVE`, the record sha and the head is sent to the reviewer session and no launch runs

#### Scenario: Fresh launch instead
- **WHEN** the record has neither verdict, is at the head, is absent, names a run the gate now rejects, or `--fresh` is given
- **THEN** the fresh launch spec is printed with `rereview` naming the reason and nothing is sent to the reviewer session

#### Scenario: Reviewer unreachable
- **WHEN** the manifest's `notify` command fails for the reviewer session
- **THEN** the fresh launch spec is printed with `rereview: unreachable`

### Requirement: Review blocking bar and round scope
The reviewer contract SHALL define the findings that block approval, SHALL let its corruption and never-cut clauses block only a defect the diff introduces, worsens or hides or one inside a boundary the pull request claims, and SHALL require every other finding to be listed as non-blocking. From the second round, the reviewer SHALL first confirm each prior finding closed and then read the commits since its last record, reading the full diff only when they touch files outside it or on request.

#### Scenario: Corner already caught
- **WHEN** a finding is refused by an existing later check and the spec makes no load-bearing promise about the earlier refusal
- **THEN** the record lists it as non-blocking and the verdict can be `APPROVE`

#### Scenario: Defect predates the change
- **WHEN** a reviewer finds data loss on a path the diff reaches but neither introduced, worsened nor hid, and the pull request's title, issue and spec delta claim no boundary around it
- **THEN** the record lists it under `Non-blocking:` as `predates this change` with the base commit, and the verdict can be `APPROVE`

#### Scenario: Blocking finding names its condition
- **WHEN** a corruption or never-cut finding blocks
- **THEN** the record names which condition it meets: introduced by the diff, made worse or harder to detect by it, or inside a boundary the pull request's title, issue or spec delta claims to enforce

#### Scenario: Generated contract carries the scope
- **WHEN** `ateam init` writes the reviewer contract
- **THEN** the contract scopes the corruption and never-cut clauses to the three conditions and asks the record to name the one met

#### Scenario: Re-review message
- **WHEN** `ateam review request --reviewer-session` sends the re-review text after `REQUEST CHANGES`
- **THEN** the text asks the reviewer to confirm its prior findings closed and review `<record>..<head>`, and does not ask for the full base-to-head diff
- **AND WHEN** it sends the text after `APPROVE`
- **THEN** the text asks the reviewer to review `<record>..<head>` without asking it to confirm findings closed, and does not ask for the full base-to-head diff

### Requirement: Owner decision after the third rejecting review
`ateam review request <pr>` SHALL exit 2, launching nothing and sending nothing to a reviewer session, when the last sync that read the PR's comments in full read three or more review records with `Verdict: REQUEST CHANGES` on the PR and the newest unfenced `review-rounds-continue: <n>` comment line does not name that count. Its stderr SHALL name the line to post, offer an outside design read by an architect run, and list each rejecting round's reviewed sha and reviewer run.

#### Scenario: Third rejection stops the next round
- **WHEN** the cache holds three `REQUEST CHANGES` records for the PR and no continue line
- **THEN** the command exits 2, runs no command, prints no tool text, and stderr names `review-rounds-continue: 3`

#### Scenario: Third rejection offers an outside design read
- **WHEN** the cache holds three `REQUEST CHANGES` records for the PR and no continue line
- **THEN** stderr names an outside design read by an architect run before the continue line

#### Scenario: Two rejections pass
- **WHEN** the cache holds two `REQUEST CHANGES` records
- **THEN** the request proceeds as before

#### Scenario: The decision lifts one round
- **WHEN** the cache holds three `REQUEST CHANGES` records and a comment line `review-rounds-continue: 3`
- **THEN** the request proceeds
- **AND** after a fourth `REQUEST CHANGES` record with only that line, the command exits 2 naming `review-rounds-continue: 4`

#### Scenario: Same-session re-review stops too
- **WHEN** `--reviewer-session` is given and the stop applies
- **THEN** nothing is sent to the reviewer session and the command exits 2

#### Scenario: Fenced line ignored
- **WHEN** the only continue line sits inside a code fence
- **THEN** it does not lift the stop

#### Scenario: An unread comments page keeps the rejections
- **WHEN** the cache holds three `REQUEST CHANGES` records for the PR and the next sync's read of its comments fails on GitHub or comes back short on Gitea
- **THEN** the cache still holds the three records and the command exits 2 naming `review-rounds-continue: 3`

### Requirement: Every implementing run on the implemented-by line

The merge check SHALL read every `<agent> (<model>, <effort>)` group on the `implemented-by:` line as implementing runs, the first at the line start, and SHALL compare the reviewer with each of them. An agent named on the line without its own group SHALL be a finding. When the policy sets `cross_provider: true`, the reviewer SHALL be an agent that none of the groups names. `ateam review request` SHALL read the line the same way.

#### Scenario: Two implementing agents

- **WHEN** the description says `implemented-by: claude (sonnet, low), codex (gpt-6-astra, high)` and `reviewed-by: claude (sonnet, low)`
- **THEN** the merge check fails: under `cross_provider: true` naming claude as an implementing agent and gemini as the one to review, and without it naming the reviewer as weaker than codex's run

#### Scenario: Agent named without its run

- **WHEN** the `implemented-by:` line names an agent outside every `(<model>, <effort>)` group, as in `claude (opus, high) with codex`
- **THEN** the merge check fails naming that agent and the group it needs

#### Scenario: No agent left to review

- **WHEN** the policy sets `cross_provider: true` and the `implemented-by:` line names claude, codex and gemini
- **THEN** the merge check fails saying no agent other than the implementing ones can review

#### Scenario: Request reads every run

- **WHEN** `ateam review request` reads a description naming claude and codex runs under `cross_provider: true`
- **THEN** `eligible` lists only gemini models not below either run's tier, at the higher band

### Requirement: Bot-authored pull requests

A pull request the forge types as authored by a bot (`user.type` `Bot`) SHALL be excused only from carrying an `implemented-by:` line. When its description carries one, the merge check SHALL apply every check it applies to any author: format findings, strength once the policy exists, and the different-agent rule under `cross_provider: true`. Without the line it SHALL still need `reviewed-by:` and a review record, and under a policy the check SHALL print that strength was skipped.

#### Scenario: Bot names a weaker reviewer

- **WHEN** a bot-authored pull request says `implemented-by: claude (opus, high)` and `reviewed-by: claude (haiku, low)` under a tiers policy
- **THEN** the merge check fails naming the reviewer as weaker than the implementing run, or, when the policy sets `cross_provider: true`, naming claude as an implementing agent another agent must review

#### Scenario: Bot names no implementer

- **WHEN** a bot-authored pull request has no `implemented-by:` line, one valid `reviewed-by:` line and a review record, under a policy
- **THEN** the merge check reports no review finding and prints that the strength comparison was skipped

#### Scenario: Bot line without a model

- **WHEN** a bot-authored pull request says `implemented-by: claude` with no model
- **THEN** the merge check fails asking for the implementing model, as for any author

### Requirement: Quoted dissent and malformed later records

The merge check SHALL NOT read a line whose first non-blank character is `>` when it identifies a review record's agent, designated commit, verdict, model or effort; pickup and `ateam review notify` SHALL read records the same way. A comment later than the chosen record that names the reviewer on a `reviewed-by:` line or the review heading and carries a `Verdict:` line, quoted or not, yet is not a record by the reviewer designating one pull request commit, SHALL be a finding.

#### Scenario: Quoted dissent keeps the rejection

- **WHEN** a codex record with `Verdict: APPROVE` at the head is followed by a codex record with `Verdict: REQUEST CHANGES` at the head that quotes `> reviewed-by: gemini (…)` and `> Verdict: APPROVE`
- **THEN** the merge check fails naming `Verdict: REQUEST CHANGES` on GitHub and Gitea

#### Scenario: Quoted older head

- **WHEN** the later rejecting record quotes `> Head: <an older commit of the pull request>`
- **THEN** the merge check fails naming `Verdict: REQUEST CHANGES`

#### Scenario: Malformed later record

- **WHEN** a comment after the chosen record names `reviewed-by: codex` and has a `Verdict:` line but names a second agent unquoted, designates two commits, or designates a commit outside the pull request
- **THEN** the merge check fails naming that comment and why it is not a record

#### Scenario: Quoting approval passes

- **WHEN** the latest record approves the head and quotes another reviewer's rejection as dissent
- **THEN** the merge check accepts it

### Requirement: Review record run and the Claude review-pr adapter

The merge check and the `ateam/review-record` status SHALL treat agent instruction files as code: `AGENTS.md` or `CLAUDE.md` at any depth, `.agents/protocol.md`, `.agents/rules-index.md`, and paths under `.claude/agents/`, `.agents/contracts/`, `.agents/skills/` or `.claude/skills/`. When the review policy exists, the merge check SHALL fail unless the chosen record's `reviewed-by:` run names the description's `reviewed-by:` model and effort, and SHALL fail a chosen record naming no run.

#### Scenario: Claude adapter edit is code

- **WHEN** a pull request changes only `.claude/skills/review-pr/SKILL.md`
- **THEN** the merge check names it a code file and requires a review record on GitHub and Gitea

#### Scenario: Instruction file edit is code

- **WHEN** a pull request changes only `AGENTS.md`, `docs/sub/AGENTS.md`, `CLAUDE.md`, `.agents/protocol.md`, `.agents/rules-index.md` or `.agents/skills/handoff/SKILL.md`
- **THEN** the merge check names it a code file and requires a review record on GitHub and Gitea

#### Scenario: Instruction edit after the record

- **WHEN** a non-merge commit after the approving record changes only `AGENTS.md`
- **THEN** the merge check does not keep the record and `ateam/review-record` on the head stays `pending`

#### Scenario: Other documents stay documents

- **WHEN** a pull request changes only `docs/daily-use.md`, `.agents/README.md`, `README.md` or `openspec/config.yaml`
- **THEN** the merge check treats it as documents only and requires no review lines

#### Scenario: Record run differs from the description

- **WHEN** the policy exists, the description says `reviewed-by: codex (gpt-6-astra, high)` and the record at the head says `reviewed-by: codex (gpt-5.4, low)`
- **THEN** the merge check fails naming both runs on GitHub and Gitea

#### Scenario: Record names no run

- **WHEN** the policy exists and the chosen record is `reviewed-by: codex` with no group, or only the review heading
- **THEN** the merge check fails naming the run the record must carry

#### Scenario: Matching record passes

- **WHEN** the record says `reviewed-by: codex (GPT-6 Astra, High)` and the description `reviewed-by: codex (gpt-6-astra, high)`
- **THEN** the run check passes

### Requirement: Doctor checks the model table

`ateam doctor` SHALL warn, never fail, when `.agents/review-policy.json` tiers disagree with ateam's reference table, omit a reference entry, or cannot rank a model named in host config. `ateam doctor --models` SHALL also check provider model lists with keys from the environment, cached 24 hours, and models on recent merged PRs. Plain `doctor` SHALL make no network call.

#### Scenario: Tier disagreement

- **WHEN** the policy lists `codex:gpt-6-sol` under `frontier` and the reference lists it under `workhorse`
- **THEN** doctor warns naming the model and both tiers, `--check` still passes, and the policy file is unchanged

#### Scenario: Unranked host-config model

- **WHEN** a Claude, Codex or Gemini settings file names a model that no tier ranks
- **THEN** doctor warns naming the model and the file, and skips `inherit` and missing files

#### Scenario: Newer family member from the provider

- **WHEN** `doctor --models` runs with a provider key, the provider serves `gpt-6.2-astra`, and the policy lists only `codex:gpt-6-astra`
- **THEN** doctor warns that `gpt-6.2-astra` is unlisted beside `gpt-6-astra`, writes the served IDs and no key to `.ateam/models.json`, and a second run within 24 hours makes no request

#### Scenario: No provider key

- **WHEN** `doctor --models` runs with no key for a provider
- **THEN** that provider is reported `not checked: no key` and the other checks still run

### Requirement: Compare and request read the default branch's policy

`ateam review compare` and `ateam review request` SHALL rank runs by `.agents/review-policy.json` as committed on the first default-branch ref that resolves (`origin/<default>`, then the local `<default>`; `<default>` from `default_branch`, else `main` then `master`), reading the checkout's file only when none resolves. They SHALL NOT fetch. Compare SHALL print the policy source.

#### Scenario: Stale branch policy

- **WHEN** compare runs in a branch checkout whose policy does not rank `codex:gpt-6.2-astra` and `origin/main`'s policy ranks it `frontier` beside the implementer
- **THEN** compare exits 0, prints `compare: policy: refs/remotes/origin/main (<12 hex>)`, and notes that the checkout's policy differs and the ruling is by `origin/main`'s

#### Scenario: No default branch

- **WHEN** no default-branch ref resolves
- **THEN** compare reads the checkout's file and prints `compare: policy: working tree`

#### Scenario: Default branch without a policy

- **WHEN** the first resolving ref has no `.agents/review-policy.json`
- **THEN** compare prints `skipped: no policy` and exits 0, whatever the checkout holds

#### Scenario: Request ranks by the default branch

- **WHEN** `review request` runs in a branch checkout with a stale policy and a reviewer that only `origin/main`'s policy ranks
- **THEN** that reviewer is eligible

### Requirement: Reviewer notify commands name the host

Every `ateam review notify` command that `ateam review request` hands a reviewer SHALL begin `ATEAM_HOST=<host> <ateam command> review notify`, where `<host>` is the detected host and `<ateam command>` is `ateam_command` from `.agents/ateam.json`, else `ateam`. A host manifest's launch text SHALL get it from the `{notify}` placeholder, and the re-review text SHALL use it for both of its notify commands.

#### Scenario: Configured command under herdr

- **WHEN** `ATEAM_HOST=herdr`, `.agents/ateam.json` sets `ateam_command` to `scripts/ateam`, and the herdr manifest's launch tool holds `{notify}`
- **THEN** the printed tool text holds `ATEAM_HOST=herdr scripts/ateam review notify`

#### Scenario: No settings file

- **WHEN** `.agents/ateam.json` does not exist and the detected host is `enjoy`
- **THEN** `{notify}` expands to `ATEAM_HOST=enjoy ateam review notify`

#### Scenario: Re-review text

- **WHEN** `ateam review request --reviewer-session <id>` sends the re-review text on host `herdr` with `ateam_command` set to `scripts/ateam`
- **THEN** both the record command and the decline command in the text begin `ATEAM_HOST=herdr scripts/ateam review notify`

#### Scenario: Shipped manifests

- **WHEN** `.agents/hosts/enjoy.toml`, `.agents/hosts/herdr.toml`, `.agents/hosts/herdr-cli.toml`, or `.agents/hosts/t3code.toml` expands `[launch] tool`
- **THEN** the text holds the expanded `{notify}` and no bare `ateam review notify`
- **AND** herdr's finish line passes the reviewer's hc terminal name, `review-pr-<pr>-` followed by the launch's unix seconds, as `--from`
- **AND** herdr's launch is one `hc run --bg` call that carries the prompt and wraps the agent CLI in `env ATEAM_ROLE=review`, and its notify command is `hc send {return_to}`
- **AND** herdr-cli's launch splits a pane from `{return_to}` with `--env ATEAM_ROLE=review`, starts the agent there with `herdr agent start`, and its finish line passes the new pane id as `--from`; its notify command is `herdr agent prompt {return_to}`
- **AND** herdr-cli's launch passes the prompt to a claude agent as claude's last argument on its `herdr agent start` call, and to any other agent with `herdr agent prompt`
- **AND** enjoy's launch tells the reviewer to read `.agents/skills/review-pr/SKILL.md` and `.agents/contracts/reviewer.md` from `origin/HEAD` when its starting folder lacks them or the pull request edits them, and to review in the detached `.worktrees/{agent}-review-pr-{pr}` checkout at `{sha}`

### Requirement: Codex reviewer launch under herdr

The shipped `.agents/hosts/herdr.toml` and `herdr-cli.toml` SHALL start a codex reviewer with no approval prompts, in the `workspace-write` sandbox, network on, git directory, worktrees and state cache writable; `herdr.toml` also outside codex's daemon, `herdr-cli.toml` with its update check off. `ateam review request` SHALL refuse a codex reviewer under `herdr` or `herdr-cli` whose checkout hooks codex (`hooks/list`) does not trust, reading the Codex config only when codex cannot answer.

#### Scenario: Shipped codex flags

- **WHEN** the shipped `herdr.toml` or `herdr-cli.toml` `[launch] tool` is read
- **THEN** its codex clause names `-a never`, `-s workspace-write`, `sandbox_workspace_write.network_access=true`, and `--add-dir` for the git common directory, `.worktrees` and `.ateam`
- **AND** `herdr.toml`'s codex clause also names `--no-daemon`
- **AND** `herdr-cli.toml`'s codex clause also names `-c check_for_update_on_startup=false`, and no other clause of either manifest names `check_for_update_on_startup`

#### Scenario: Untrusted checkout

- **WHEN** the host is `herdr` or `herdr-cli`, the chosen reviewer is codex, and codex lists for the checkout a hook from any source that is not both enabled and `trusted` (including `modified`, an approval a later edit revoked), or lacks an enabled, trusted ateam hook for any one of `session-start`, `before-prompt`, `pre-compact` or `turn-end`, or lists no hook at all
- **AND** this holds whatever doctor's hook-file check found, including a `.codex/hooks.json` that lost one ateam hook
- **THEN** `ateam review request` exits 2 naming the checkout, each such event with codex's status, and `--reviewer`, runs no command and prints no tool text
- **AND** with `--dry-run` it prints the same line as a warning and exits 0

#### Scenario: Hooks from the user scope

- **WHEN** codex lists the ateam hooks with source `user` (from `$CODEX_HOME/hooks.json`), all four events covered across the sources codex lists, and every listed hook enabled and `trusted`
- **THEN** `ateam review request` treats the checkout's hooks as trusted

#### Scenario: Codex cannot answer

- **WHEN** `codex` is not on `PATH`, does not answer within 5 seconds, returns a JSON-RPC error or config errors, or lists a hook without `enabled` or `trustStatus`
- **THEN** `ateam review request` decides from the Codex config as `ateam doctor` does, and refuses only when that read is `untrusted`

#### Scenario: Trusted checkout or another reviewer

- **WHEN** the checkout's codex hooks are trusted, or the reviewer is not codex, or the host is neither `herdr` nor `herdr-cli`
- **THEN** `ateam review request` prints the launch as it does today

### Requirement: Gemini reviewer refused under herdr

`ateam review request` SHALL refuse to start a gemini reviewer under host `herdr`, because the gemini CLI cannot pin the reasoning effort the gate ranks and an Antigravity reviewer cannot run unattended there (#539). The refusal SHALL name a codex `--reviewer` and `ATEAM_HOST=cli` as the ways out. The shipped `.agents/hosts/herdr.toml` SHALL describe no gemini launch.

#### Scenario: Gemini reviewer under herdr

- **WHEN** the host is `herdr` and the chosen reviewer, named by `--reviewer` or first eligible, is gemini
- **THEN** `ateam review request` exits 2 naming a codex `--reviewer` and `ATEAM_HOST=cli`, runs no command and prints no tool text
- **AND** with `--dry-run` it prints the same line as a warning and exits 0

#### Scenario: Another reviewer or host

- **WHEN** the reviewer is not gemini, or the host is not `herdr`
- **THEN** `ateam review request` prints the launch as it does today

#### Scenario: Shipped herdr manifest

- **WHEN** the shipped `herdr.toml` `[launch] tool` is read
- **THEN** it names no `gemini -m` and no CLI default effort, and keeps its claude and codex clauses

### Requirement: Proportionate findings under the Ponytail ladder
The reviewer contract SHALL point the reviewer at the Ponytail ladder in `AGENTS.md`, SHALL let a finding on code the diff marks `shortcut:` with an open linked issue block only when a supported input does worse than on the base, listing a shortfall against the issue's eventual fix under `Non-blocking:`, and SHALL ask a first-round finding whose cases are several inputs or states breaking one rule to name the whole family and the smallest correction that closes it.

#### Scenario: Interim short of its eventual fix
- **WHEN** a reviewer finds that a `shortcut:`-marked interim tied to an open issue handles fewer cases than the fix that issue tracks, and no supported input does worse than on the base
- **THEN** the record lists the finding under `Non-blocking:` naming that issue, and the verdict can be `APPROVE`

#### Scenario: Interim worse than the base
- **WHEN** a supported input reaches a `shortcut:`-marked interim and does worse than on the base, such as proceeding where the base refused
- **THEN** the finding can block under the blocking bar

#### Scenario: Family named in round one
- **WHEN** a first-round finding is one of several inputs or states that break the same rule
- **THEN** the record names every case of the family and one smallest correction that closes them together

#### Scenario: Generated contract carries the paragraph
- **WHEN** `ateam init` writes the reviewer contract
- **THEN** the contract points at the Ponytail ladder, scopes `shortcut:` interims to inputs worse than the base, and asks for the whole family in round one

### Requirement: Invariant scope after a rejecting review
After a `REQUEST CHANGES` record and before the next round, the developer contract SHALL require the author to post one pull request comment naming, per blocking finding, its invariant, every other path that must hold it with what was checked there, and each path's test. The reviewer contract SHALL require a finding that is one instance of a class to name its invariant and the sibling paths checked and unchecked, and from round two each finding confirmed closed on every path that note lists.

#### Scenario: Generated contracts carry the rule
- **WHEN** `ateam init` writes the developer and reviewer contracts
- **THEN** the developer contract asks for the invariant note before the next round and the reviewer contract asks the record to name the invariant and the sibling paths checked and unchecked

#### Scenario: Sibling path missed by the note
- **WHEN** a later-round reviewer finds the invariant of a prior finding broken on a path the author's note did not list
- **THEN** the reviewer contract treats that prior finding as still open rather than as a new finding

### Requirement: Antigravity names read as gemini

ATeam SHALL read `agy` and `antigravity`, in any case, as the review name `gemini` wherever it reads a review agent name: an `agent:model:effort` run argument, an `implemented-by:` or `reviewed-by:` line, and a review record. Policy keys and effort bands SHALL stay `gemini`, and everything ATeam prints SHALL name `gemini`. Any other name SHALL still be refused.

#### Scenario: Run argument alias

- **WHEN** a run is given as `agy:gemini-4-neon:xhigh` or `antigravity:gemini-4-neon:xhigh`
- **THEN** it parses to the same run as `gemini:gemini-4-neon:xhigh`, ranks the same by tier and band, and counts as the same agent under `cross_provider`

#### Scenario: Record line alias

- **WHEN** a pull request's `reviewed-by:` line or review record names `agy (...)` or `antigravity (...)`
- **THEN** the merge check reaches the same result it reaches for the same line naming `gemini (...)`

#### Scenario: Unknown name refused

- **WHEN** a run is given as `agyx:gemini-4-neon:xhigh` or a `reviewed-by:` line names an agent other than claude, codex, gemini or an alias
- **THEN** it is refused as today

### Requirement: Return target checked on every request

`ateam review request` SHALL check every `return_to`, whether from `--return-to` or from the host's environment, against the session grammar before it builds any launch command or tool text, with or without `--reviewer-session`. The grammar SHALL be 1 to 128 of `A-Z a-z 0-9 . _ : -` not starting with `-`; `ateam review notify` and `--reviewer-session` use the same grammar.

#### Scenario: Invalid return target on a fresh request

- **WHEN** `T3CODE_THREAD_ID` or `--return-to` holds `invalid session` and no `--reviewer-session` is given
- **THEN** `ateam review request` exits 2 naming the return target, and prints no command or tool text

#### Scenario: Option-like return target

- **WHEN** a return target starts with `-`
- **THEN** request and notify exit 2 and run nothing

