## ADDED Requirements

### Requirement: T3 Code in-thread confidence card

The pickup and handoff skills SHALL, only when the T3 Code `html_render` tool is available and `T3CODE_THREAD_ID` is non-empty, render one card with `html_render` after their text report, built from `.agents/skills/handoff/t3-card.html`, and SHALL write `not checked` for any fact not read in that turn. On any other host they SHALL render nothing. The template SHALL contain no script and no remote URL.

#### Scenario: Generated template stays static and small

- **WHEN** `ateam init` writes `.agents/skills/handoff/t3-card.html`
- **THEN** the file contains no `<script` and no `http`, is under 8,192 bytes, and contains the Proposal, Claim, Gates, Review and Merge rows and the not-verified region

#### Scenario: Paragraph only under the T3 condition

- **WHEN** `ateam init` writes the pickup and handoff skills
- **THEN** each contains exactly one card paragraph, which begins with the condition that `html_render` is available and `T3CODE_THREAD_ID` is non-empty and names `t3-card.html`

#### Scenario: Card rows and agent-written text

- **WHEN** a skill fills the card in a T3 thread
- **THEN** the card shows the Proposal, Claim, Gates, Review and Merge rows, and the handoff goal and done-when appear only in the region labelled `Agent-written (not verified)`

## MODIFIED Requirements

### Requirement: Prune finished worktrees the caller owns

`ateam state prune [--dry-run] [--agent <name>] [--force] [--only <name>@<head>]...` SHALL remove a linked worktree and its branches only when the caller's agent owns it, it is clean and labelled finished, any other session's lease reads `stale` with reason `pid exited`, no other session occupies it, and any `--only` names it at its head. It SHALL list every other linked worktree with its keep reason, warn when forge sync fell back to the cache, and mark prune candidates in pickup.

#### Scenario: A finished, clean, owned worktree is removed

- **WHEN** `claude` runs `ateam state prune` and a linked worktree on `claude/<topic>` is clean and labelled `merged via #<n>` or `merged (ancestor of main)`
- **THEN** the worktree is removed only if its live branch and head still match the refreshed state, the local branch is deleted only while it points at that head, the remote branch is deleted only under a lease on that head (`--force-with-lease`), and one `removed <branch>: <label>` line is printed
- **AND** a worktree whose head or branch moved since the refresh is kept as `moved since refresh`, a local or remote branch that moved before its deletion is kept and named, and a branch deletion that fails without the branch having moved is reported as `failed` with git's error

#### Scenario: Unsafe or foreign worktrees are kept

- **WHEN** a linked worktree is dirty, has an unknown dirty state, is labelled `ahead of merged`, `open PR`, `no PR`, `PR unknown (cache predates branch)`, or `no commits yet`, is on another agent's prefix or no agent prefix, is the current checkout, or is on the default branch
- **THEN** it is listed as `kept <branch>: <reason>` and nothing about it changes
- **AND** a worktree on a branch with no agent prefix is kept as `no agent prefix (host-created branch)`
- **AND** the main working tree (the first `git worktree list` entry) is kept as `main working tree`, whatever its branch

#### Scenario: A detached review checkout of a closed PR is removed

- **WHEN** a detached linked worktree's directory is named `<agent>-review-pr-<n>[-<suffix>]` for the caller's agent, no cached PR `<n>` on any forge is open, and its head equals the head of a closed or merged cached PR `<n>`
- **THEN** the checkout is pinned to a temporary branch, removed, and the pin deleted only while it still points at that head, so a commit landing during removal stays on the pin
- **AND** if any cached PR `<n>` is open, or no closed PR `<n>` has that head, the worktree is kept
- **AND** with or without `--force`, a checkout is kept under the same lease and handoff rules as a finished branch worktree

#### Scenario: Dry run and pickup hint

- **WHEN** `--dry-run` is passed
- **THEN** the same lines are printed with `would remove` in place of `removed`, and no worktree, branch, or remote ref changes
- **AND** when any line reads `would remove`, a last line `approve: ateam state prune --agent '<agent>' [--force] --only '<name>@<head>' ...` names each of them with its full head sha, `--force` only when it was passed; after the `approve: ` label it is one POSIX shell command whose `--agent` and `--only` arguments are single-quoted (an embedded `'` written `'\''`), so a branch name's `$`, backticks, quotes or command separators reach `ateam` as literal text
- **AND WHEN** pickup renders a worktree the same check would remove for the current agent, its line ends with `, prune candidate)`

#### Scenario: A finished worktree another session occupies is kept

- **WHEN** a finished, clean, owned worktree (a branch, coordinator or detached review checkout) has a `.ateam/writer.json` from a session other than the caller's
- **THEN** with or without `--force` it is removable only when `ateam state writer` classifies that lease `stale` with reason `pid exited`, and any other lease keeps it as `lease <state> (<reason>); session unverified`: `stale` with reason `past ttl` (other host, other PID namespace or no recorded host), `live` or `unknown`
- **AND** an unreadable lease or `.ateam/state.json` keeps it as `writer lease unreadable: <err>` or `handoff cache unreadable: <err>`, with or without `--force`, while a missing lease file or cache keeps nothing
- **AND** without `--force`, a `pid exited` lease seen within the writer-lease TTL, or a handoff for its branch from another session written less than 30 minutes ago, keeps it as `session <id> holds the lease (<age> ago)` or `session <id> handed off <age> ago; prune after 30m or pass --force`, and pickup does not mark it a prune candidate
- **AND** a lease or handoff from the caller's own session does not keep it, while with no resolvable caller session none counts as the caller's own
- **AND WHEN** `--force` is passed, only that TTL, that handoff window and the coordinator rule are lifted; a removal that needed one of them is listed as `would remove (forced)` with `--dry-run`, and every other keep reason still holds

#### Scenario: Pickup names the owner of a host-created branch

- **WHEN** pickup renders a linked worktree whose branch has no agent prefix (a host such as T3 Code created it on `t3/<topic>`)
- **THEN** its line names the agent from that worktree's handoff slot for the branch, else from its writer lease, else `owner unknown`

#### Scenario: The coordinator worktree is kept

- **WHEN** a clean linked worktree on the caller's `<agent>/coordinator` branch is labelled `merged (ancestor of main)` or `merged via #<n>`
- **THEN** without `--force` it is listed as `kept <agent>/coordinator: coordinator worktree; pass --force once the run has ended`, and pickup does not mark it a prune candidate
- **AND WHEN** `--force` is passed, the coordinator rule is lifted and it is removed under every other check of this Requirement (with `--dry-run`, listed as `would remove (forced)`): no lease file or the caller's own lease imposes no lease-based keep, any other lease permits removal only when `ateam state writer` classifies it `stale` with reason `pid exited`, and the handoff window and a proven-exited lease's TTL are lifted as for any forced worktree

#### Scenario: An Antigravity tool shell resolves the caller as agy

- **WHEN** `ateam state prune` runs with no `--agent` from a shell whose environment sets `ANTIGRAVITY_AGENT` to a non-empty value and neither `ATEAM_AGENT` nor a Claude, Codex or Gemini host variable (`CLAUDECODE`, `CLAUDE_SESSION_ID`, `CODEX_SESSION_ID`, `GEMINI_SESSION_ID`)
- **THEN** the caller is `agy`, so a finished, clean `agy/<topic>` worktree is removed (with `--dry-run`, listed as `would remove`) and a `gemini/<topic>` worktree is kept as `owned by gemini`
- **AND** when `ATEAM_AGENT` is also set, its value is the caller

#### Scenario: Removal is bounded to the approved preview

- **WHEN** `--only <name>@<head>` is passed one or more times, `<name>` as prune prints it (the branch, or the directory of a detached checkout)
- **THEN** a linked worktree no `--only` names is kept as `not in the approved preview`, even when it would otherwise be removed
- **AND** a named worktree whose head is not `<head>` is kept as `moved since preview`
- **AND** a named worktree at `<head>` is removed only if every other rule of this Requirement still allows it

### Requirement: Host launch manifest
When `.agents/hosts/<host>.toml` exists for the detected host, ateam SHALL read its `launch` and `notify` argument arrays and substitute the launch placeholders inside each argument; an action may instead hold `tool` text, expanded the same way and printed, never run, for a host with no one-command form. A missing manifest SHALL change no output other than `launch: printed`; a malformed one SHALL fail with fixed text that does not echo the file.

#### Scenario: Detection order
- **WHEN** no `ATEAM_HOST` is set
- **THEN** the host is `t3code` when `T3CODE_THREAD_ID` is set, else `herdr-cli` when `HERDR_ENV` is `1` and `HERDR_PANE_ID` is non-empty, else `herdr` when `HC_TERMINAL_ID` is non-empty, else `enjoy` when `ENJOY_MCP_ENDPOINT` is set, else `cli`
- **AND** under `herdr-cli` the `return_to` is `HERDR_PANE_ID`, also when `HC_TERMINAL_ID` is set; under `herdr` it is `HC_TERMINAL_ID`; and `HERDR_ENV=1` with no `HERDR_PANE_ID` selects `cli`

#### Scenario: Placeholders
- **WHEN** an argument holds `{pr}`, `{prompt}`, `{sha}`, `{agent}`, `{model}`, `{effort}`, or `{return_to}`
- **THEN** each is replaced by the launch spec's value

#### Scenario: Override wins
- **WHEN** `ATEAM_HOST=herdr` and `T3CODE_THREAD_ID` are both set
- **THEN** the detected host is `herdr`

#### Scenario: Placeholder inside an argument
- **WHEN** a `launch` argument is `--prompt={prompt}`
- **THEN** the argument becomes `--prompt=/review-pr <n>` as one argument, with no shell splitting

#### Scenario: Malformed manifest
- **WHEN** the manifest is not valid TOML or `launch` is not an array of strings
- **THEN** `ateam review request` exits non-zero with a fixed-text reason

#### Scenario: Shipped host manifests name the selected reviewer run
- **WHEN** `.agents/hosts/enjoy.toml`, `.agents/hosts/t3code.toml`, `.agents/hosts/herdr.toml`, or `.agents/hosts/herdr-cli.toml` expands `[launch] tool`
- **THEN** the reviewer prompt names `{agent}`, `{model}`, and `{effort}` and tells the reviewer to use them in `reviewed-by:`

### Requirement: Doctor warns on stale host manifests
`ateam doctor` SHALL read every `.agents/hosts/*.toml` and add one warning, never a violation, for each release-required fix from its fixed rule list that a manifest lacks, naming the file, the release and the issue. A manifest that fails to parse SHALL give one warning with the parser's fixed text and none of its content. Without `.agents/hosts/`, doctor's output SHALL be unchanged.

#### Scenario: Rule list
- **WHEN** doctor checks a manifest
- **THEN** it warns on any `tool` or `command` holding `ateam review notify` instead of `{notify}`
- **AND** for `herdr` and `herdr-cli`, on a launch `tool` without `--from`, or naming `codex` without `-a never` or `-s workspace-write`
- **AND** for `herdr`, on a notify `command` beginning `herdr` (a herdr CLI manifest, now read as `herdr-cli.toml`)
- **AND** for `herdr-cli`, on a launch `tool` naming `codex` without `check_for_update_on_startup=false`
- **AND** for `enjoy`, on a launch `tool` without `origin/HEAD`, where it says to read the review-pr skill when the starting folder lacks it

#### Scenario: A v0.4.3 herdr manifest
- **WHEN** `.agents/hosts/herdr.toml` holds the v0.4.3 herdr CLI launch, which finishes with `ateam review notify`, has no `--from`, passes codex only `-m M -c model_reasoning_effort=E`, and notifies with `herdr agent prompt`
- **THEN** doctor warns that it spells out `ateam review notify`, lacks `--from`, lacks codex's `-a never` and `-s workspace-write`, and is a herdr CLI manifest to move to `herdr-cli.toml`
- **AND** `ateam doctor --check` still passes on those warnings alone

#### Scenario: Shipped manifests
- **WHEN** `.agents/hosts/` holds this repository's `enjoy.toml`, `herdr.toml`, `herdr-cli.toml` and `t3code.toml`
- **THEN** doctor adds no host-manifest warning

#### Scenario: A local adaptation keeps every required token
- **WHEN** a `herdr-cli.toml` adds its own effort floor and gemini guard to the shipped launch text and keeps `{notify}`, `--from`, `-a never`, `-s workspace-write` and `check_for_update_on_startup=false`
- **THEN** doctor adds no host-manifest warning

#### Scenario: Malformed manifest
- **WHEN** `.agents/hosts/enjoy.toml` is not valid TOML
- **THEN** doctor adds one warning naming the file with the fixed malformed-manifest text, and no line of the file
