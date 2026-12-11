# harness Specification

## Purpose

Defines the behavioral contract for `ateam`: universal CLI lifecycle hooks across Claude Code, Codex CLI, and Gemini CLI, the 2-tool low-tax MCP server (`ateam_state`, `ateam_task`), OpenSpec queue and `Hold:` validation (`spec:queue` and `spec:check`), dual-forge state synchronization (**GitHub** and **Gitea**), and `// shortcut:` debt scanning.
## Requirements
### Requirement: Lifecycle hook normalization under 10ms

`ateam hook` SHALL normalize lifecycle events (`session-start`, `before-prompt`, `pre-compact`, `turn-end`) from Claude Code (`SessionStart`, `UserPromptSubmit`, `PreCompact`, `Stop`), Codex CLI (`SessionStart`, `UserPromptSubmit`, `PreCompact`, `Stop`), Gemini CLI (`SessionStart`, `BeforeAgent`, `PreCompress`, `AfterAgent`), and Antigravity (`SessionStart`, `PreInvocation`, `Stop`) over JSON stdio in under 10ms using cached `.ateam/state.json`.

#### Scenario: Warm hook latency thresholds

- **WHEN** doctor evaluates hook latency
- **THEN** `ateam doctor` SHALL measure warm best-of-3 hook latency, emit a warning when latency exceeds `10000 us` (`<10ms` target budget), and fail `--check` only above `100000 us` (`100ms` hard ceiling).

#### Scenario: Mode switch and Ponytail ladder injection

- **WHEN** `ateam hook --event before-prompt` receives a prompt containing `/ponytail on` or `/mode on`
- **THEN** it updates `.ateam/state.json` to mode `on` and returns `additionalContext` (or `injectSteps` when `--agent agy` is set) containing the Ponytail 6-step decision ladder under the banner `PONYTAIL MODE [on]`
- **AND** a prompt containing `/ponytail off` or `/mode off` updates the mode to `off` and returns no ladder
- **AND** `lite`, `ultra`, `full`, or any other word after `/ponytail` or `/mode` changes no mode, and a saved `.ateam/state.json` carrying one loads as mode `on`

#### Scenario: Ordinary prompt without mode switch

- **WHEN** `ateam hook --event before-prompt` receives a prompt with no `/ponytail` or `/mode` command
- **THEN** it returns no `additionalContext` (and an empty `{}` object for `--agent agy`) so the Ponytail ladder is not re-injected on every prompt

#### Scenario: Antigravity SessionStart and Stop hook contract

- **WHEN** `ateam hook` is invoked with `--agent agy` and a JSON payload containing `conversationId`
- **THEN** `session-start` returns `injectSteps` containing a `systemMessage` with the pickup summary and Ponytail ladder, and `turn-end` records `conversationId` in `.ateam/writer.json` and returns `{"decision":"allow"}`

#### Scenario: Automatic compaction handoff

- **WHEN** a pre-compaction event arrives
- **THEN** if `last_handoff` belongs to the same active `session_id` on the same branch, the hook preserves its 5 semantic fields (`goal`, `addresses`, `constraints`, `done_when`, `checks_to_run`) while refreshing `checkpoint_sha`, `branch`, `dirty`, and `auto_compacted: true`
- **AND** if `last_handoff` is nil, stale for a non-SHA reason, or a fallback auto-handoff from a different or unknown session, the hook writes a fallback auto-handoff whose `goal` begins with `UNKNOWN — Auto-saved before context compaction` and returns its pickup context
- **AND** if `last_handoff` is not stale, is not itself a fallback auto-handoff, and belongs to a different or unknown session, the hook leaves it unchanged and returns pickup context naming the session that holds the slot and stating that no auto-save was written
- **AND** when the Hold or shortcut scan fails (for example a `Hold:` line outside every task block), the hook still saves as above, keeps the cached holds and shortcuts, records the Hold scan error in `hold_scan_error`, and a fallback auto-handoff's `constraints` reads `holds unavailable` instead of a hold count

#### Scenario: Session identity and coordination warnings

- **WHEN** session start or MCP pickup detects changed commit identity, a competing writer lease, or an unavailable Hold scan
- **THEN** pickup context discloses each condition and never reports zero holds for an unavailable scan
- **AND** a Hold or OpenSpec queue scan error during `ateam state handoff`, `state pickup`, `state prune`, the board API or MCP pickup is recorded in `hold_scan_error` with the cached holds and queue kept, and the command still writes its state and succeeds; only `ateam state spec-check` and `ateam state holds` fail on it
- **AND** the same session lease (or a lease matching the invoking client process PID or an exited process PID) does not produce a competing-writer warning, and clearing the lease removes that warning
- **AND** once per session (persisted by session ID in `.ateam/mcp-checked-sessions.json` independently of the single writer lease), the hook enumerates `ateam mcp` processes under the same client process tree via `internal/bootstrap` and emits `MCP server PID n (build x) is older than HEAD; restart the client` when a client-tree MCP server has an `unknown` or older build commit than checkout `HEAD`

#### Scenario: Unknown lifecycle event

- **WHEN** an event has no supported lifecycle mapping
- **THEN** the hook returns no context

### Requirement: Two-tool MCP context budget

`ateam mcp` SHALL expose exactly two tools (`ateam_state` and `ateam_task`) whose serialized JSON schema is strictly under 300 tokens (~1,200 bytes), alongside zero-turn-tax MCP Prompts and Resources.

#### Scenario: MCP tools/list token check

- **WHEN** a client requests `tools/list` from `ateam mcp`
- **THEN** the response contains `ateam_state` and `ateam_task` and its estimated token count (`bytes / 4`) is `< 300`

#### Scenario: MCP server build provenance and stale binary warning in pickup

- **WHEN** `ateam mcp` handles a `pickup` tool call or resource read
- **THEN** it captures `state.BuildRevision()` at server startup, reports `build=<disk-sha> mcp=<server-sha>` in the `[ateam]` pickup header line (`build=absent` when there is no `./bin/ateam`, `build=unreadable` when its `--version` fails or names no build, in which case staleness is judged against checkout `HEAD`; `ateam doctor` reports the same label as `disk_build` and warns on `unreadable`), and appends `WARNING: MCP server binary is stale; restart the client to pick up <sha>` when the running server's build commit differs from the `./bin/ateam` binary on disk or, in the ateam checkout only, from checkout `HEAD`

#### Scenario: MCP stale warning checks only the ateam checkout

- **WHEN** `ateam mcp` handles a `pickup` tool call or resource read in a checkout whose root `go.mod` does not declare `module github.com/c360studio/ateam` (or that has no `go.mod`)
- **THEN** it does not compare the server's build with checkout `HEAD`, so a `module`, `dev`, `unknown` or commit build with no `./bin/ateam` appends no `MCP server binary is stale` warning, and the `build=<disk> mcp=<server>` header is unchanged
- **AND** when a `./bin/ateam` exists whose build differs from the server's, the warning still names that disk build

#### Scenario: CLI and MCP report the release version from the build

- **WHEN** `ateam version` runs or `ateam mcp` answers `initialize`
- **THEN** both report the same release version, which is the `-ldflags` value of `state.Version` when one is stamped, else the main module version embedded by the Go toolchain when it is neither empty nor `(devel)`, else `dev`, so a build of a release tag reports that tag without a source edit; `task build` stamps `state.Version` from `git describe --tags --always --dirty`, so a build in a linked worktree reports its own checkout rather than the parent checkout Go's VCS stamping would read
- **AND** MCP `serverInfo.version` reads `<version> (<build>)`, with the same build label as `ateam version`

#### Scenario: MCP refuses invalid handoff arguments

- **WHEN** an `ateam_state` call carries arguments that do not decode (a wrong-type `goal` or `post`), or a `handoff` call carries a missing or blank `goal`
- **THEN** the tool returns `isError: true` naming the problem before refreshing state, writing the cache, releasing the writer lease, or posting to a forge, and the previous checkpoint and `writer.json` are unchanged
- **AND** a `handoff` with a nonblank `goal` and the other actions behave as before, and `required` in the schema stays `["action"]`

#### Scenario: MCP prompt names come only from the prompt list

- **WHEN** a client sends `prompts/get` with a `name` that `prompts/list` does not return, such as `../../README` or an empty name
- **THEN** the server returns a JSON-RPC error naming the unknown prompt and reads no file
- **AND** each name `prompts/list` returns still resolves to its `.agents/skills/<name>/SKILL.md`

### Requirement: OpenSpec queue and stray Hold detection

`ateam state spec-queue` SHALL scan `openspec/changes/*/tasks.md` and report open-task holds (`Hold:`) and caveats (`WONTDO`, `HALT`, `RED`, `BLOCKED`, `OPEN-Q`). `ateam state spec-check` SHALL exit 1 on a `Hold:` below a file's first `## ` heading outside every task block, a stale in-flight `Approved-by:` digest, or an open task in a change archived since the base, and exit 2 on an unreadable or invalid-UTF-8 `tasks.md`. Truncated caveat text SHALL remain valid UTF-8.

#### Scenario: Stray Hold below heading

- **WHEN** an in-flight change's `tasks.md` has `Hold: waiting on #12` in a paragraph outside any `- [ ]` or `- [x]` task block below `## 1. Tasks`
- **THEN** `ateam state spec-check` reports `<path>:<line>:` and exits non-zero

#### Scenario: Multibyte text at the display cut

- **WHEN** a caveat's or hold's text crosses the 104-byte display limit
- **THEN** the displayed text ends before any split multibyte character or partial word (truncating on a word boundary with `…`), is valid UTF-8, and renders a single `Hold:` prefix derived from the captured hold text without re-prefixing the task's leading word or number

#### Scenario: Completed unarchived OpenSpec change

- **WHEN** a change directory remains under `openspec/changes/<id>` with all tasks completed (`N/N`, `N > 0`) and zero caveats
- **THEN** `ateam state spec-queue` prints `done, not archived — move openspec/changes/<id> to openspec/changes/archive/<date>-<id>` instead of `ok`, `BuildPickupSummary` lists it separately under `OpenSpec completed changes (done, not archived)` rather than `OpenSpec in-flight changes`, and `ateam doctor` emits a warning naming the unarchived change

#### Scenario: Proposal awaiting owner approval

- **WHEN** a change's `proposal.md` has an empty `Approved-by:` line and its first open task carries `Hold: OPEN-Q proposal awaits owner approval`, every other task being done
- **THEN** `ateam state spec-queue` reports the change with an empty `approved_by`, flags the hold rather than printing `done, not archived`, and prints the current digest `sha256:<12 hex>` of `proposal.md` (without the `Approved-by:` line) and `design.md`
- **AND** once the owner fills `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` and removes the hold, `approved_by` carries that value and the change is labelled `approved`; an `Approved-by:` line inside a code fence is not the header

#### Scenario: Stale approval

- **WHEN** an in-flight change's `proposal.md` or `design.md` changes after its `Approved-by:` line was filled with a digest, or a `design.md` is added
- **THEN** `ateam state spec-check` exits 1 naming the changed file, the last commit that touched it or `uncommitted`, and the current digest, and `ateam state spec-queue` labels the change `stale approval`
- **AND** filling the line with the current digest, removing the hold, and moving the change to `openspec/changes/archive/` leave the digest unchanged

#### Scenario: Approval without a digest

- **WHEN** an in-flight change's `Approved-by:` is filled without a `sha256:` token
- **THEN** `ateam state spec-check` prints a warning labelling the change `approval unbound` and still exits 0, and a change under `archive/` is never checked

#### Scenario: Approval without a name

- **WHEN** an in-flight change's `Approved-by:` holds only `sha256:<current digest>`
- **THEN** `ateam state spec-check` exits 1 naming the change and `Approved-by: names no approver`, and `ateam state spec-queue` labels the change `approval unnamed`, never `approved`

#### Scenario: Proposal over one page

- **WHEN** a change's `proposal.md` has 61 or more lines
- **THEN** `ateam state spec-check` prints `warning: openspec/changes/<id>/proposal.md has <n> lines, over the one-page limit of 60` and still exits 0; at 60 lines it prints no warning

#### Scenario: Strict validation names what passed

- **WHEN** `ateam state spec-check` finds `node_modules/.bin/openspec` or `openspec` on `PATH` and `openspec validate --all --strict` exits 0
- **THEN** it prints `openspec: strict ok (<resolved path>, <version>, <n> changes)`, where `<version>` is the first line of `openspec --version` or `version unknown`, and `<n>` counts the in-flight changes
- **AND** when no validator is found it prints the skip notice and no `strict ok` line, and when validation fails it exits 1 with the validator's output and no `strict ok` line

#### Scenario: Open task in a change archived since the base

- **WHEN** the diff from the merge base of the base and `HEAD` adds `openspec/changes/archive/<dir>/tasks.md` with an open `- [ ]` task at line `<n>`
- **THEN** `ateam state spec-check` prints `openspec/changes/archive/<dir>/tasks.md:<n>: open task in a change archived since <base>` and exits 1
- **AND** a `- [~]` task, a `tasks.md` already archived at the merge base, and an archive the diff deletes are not checked, and with no resolvable base it prints `archived tasks: not checked` and the check does not fail

### Requirement: Dual-forge GitHub and Gitea state sync

`ateam` SHALL support both GitHub (`gh` CLI and REST API) and Gitea (`/api/v1` REST API) for listing issues, pull requests, and bootstrapping standard workflow labels (`type:epic`, `status:needs-decision`, `status:blocked`, `class:flake`).

#### Scenario: Gitea API sync

- **WHEN** a repository is configured with a Gitea remote or `GITEA_URL`
- **THEN** `ateam` maps Gitea issues and pull requests into unified board cards (`needs-decision`, `backlog`, `in-progress`, `in-review`, `blocked`, `done`)

#### Scenario: Reconciled bounded forge queries

- **WHEN** a configured forge is synchronized or pickup/board queries request its state
- **THEN** Synchronization SHALL reconcile the synced provider's cards into the board (dropping legacy demo cards and stale remote cards for that provider while preserving legitimate local dashboard cards, cards from the other forge, hold reasons on matching card IDs, and decision summaries only as the scenario *A decision removed from an issue leaves the cache* allows), record `board_synced_at`, reject partial issue/PR failures, and permit a comment-free fallback when optional comment expansion fails. Explicit `pickup` and `board` queries SHALL attempt a bounded remote forge sync when configured (falling back to cache on failure) and surface sync timestamp and fallback status in both `pickup` and `board` responses.

#### Scenario: Worktree PR status labels and stale forge cache caveat

- **WHEN** `WorktreePRStatus` or `BuildPickupSummary` renders worktrees from `.ateam/state.json`
- **THEN** when a linked worktree's own `.ateam/state.json` holds a newer forge sync timestamp for a provider than the current state's `SyncedAtFor`, its PR cards for that worktree's branch are consulted with that newer timestamp
- **AND** a worktree with no PR card on the board or in a newer linked-worktree cache (and not `main`/`master`/`detached` or an ancestor of `main` with `ahead == 0`) is labeled `PR unknown (cache predates branch)` when the supplying forge cache timestamp is non-zero and predates the worktree's `HEAD` commit timestamp (`head_committed_at`), and otherwise `no PR` rather than `unmerged`
- **AND** when the supplying forge cache timestamp (`SyncedAtFor` for the matched card's provider, or the active forge for `no PR` / `PR unknown (cache predates branch)`) is at least `10m` old, PR/forge-derived worktree labels append `(cache <age>)` (e.g. `open PR #64 (cache 4h)`, `no PR (cache 4h)`, `PR unknown (cache predates branch) (cache 4h)`, `merged via #57 (cache 4h)`), `Worktrees:` prints `labels from forge cache synced <age> ago; run ateam state pickup`, and live git-derived fields (`head`, `dirty`, `ahead`, and `default branch` / `detached` / `merged (ancestor of main)` / `no commits yet`) carry no cache caveat
- **AND** a detached checkout is labeled `detached` on every surface, including after a live head read that names it `HEAD`, and a branch with no PR card whose head equals the `main` head is labeled `no commits yet` rather than `merged (ancestor of main)`

#### Scenario: Open work is never capped

- **WHEN** a forge holds more than 50 open issues or more than 50 open pull requests
- **THEN** synchronization SHALL list every open issue and pull request (GitHub `--state open` with a limit of 1000; Gitea `state=open`, page by page until an empty page or a page that adds no new numbers) and at most the 50 most recently updated closed ones (Gitea closed issues: the 50 newest, since the issues endpoint cannot sort), merged by number with the closed copy winning, so a worktree on an old open pull request's branch is labelled `open PR #<n>` and never `no PR`, and one on a just-merged old pull request is labelled `merged via #<n>` once GitHub's search index holds the merge (until then a sync may briefly label it `no PR`)
- **AND** the list queries for one forge SHALL run concurrently, so the sync fits the 10s per-forge best-effort sync budget
- **AND** the pickup summary's `synced` line names the closed-item cap

#### Scenario: A merged or closed pull request with a local worktree outlives the closed cap

- **WHEN** a cached `done` pull request card of the synced provider is absent from a sync (it left the 50 most recently updated closed items) and its branch is the branch of a worktree in `git worktree list` or of a handoff slot in the cache
- **THEN** reconciliation SHALL keep that card as last observed, so the worktree keeps its `merged via #<n>` or `closed without merge (#<n>)` label and a handoff about that pull request still reads stale with `PR #<n> is closed/merged`
- **AND** a worktree on a merged pull request's branch stays eligible for `ateam state prune` under its existing safety checks, while one on a branch closed without merge stays ineligible, with or without `--force`
- **AND** a later sync that returns the card's ID replaces it, and a cached `done` card whose branch has neither a worktree nor a handoff slot, and every cached open card absent from the sync, are still dropped

#### Scenario: A decision removed from an issue leaves the cache

- **WHEN** a sync returns a card that carries no decision summary while the cached card with the same ID carries one
- **THEN** reconciliation SHALL keep the cached summary only when the sync could not have read it: the returned card is an open issue whose comments the sync did not fully read (`comments_unread`), or a closed issue (closed issues are listed without comments)
- **AND** otherwise it SHALL keep only the `resolved -> <column>` marker reconciliation writes when a card leaves `needs-decision`, and not even that once the returned card is in `needs-decision` again, so `ateam state queue-check` stops reporting Q3 after the decision line is removed or the label is re-added

#### Scenario: Gitea without a target does not call tea

- **WHEN** the forge is Gitea and neither the git remote nor saved forge settings name a base URL, owner and repository
- **THEN** synchronization SHALL return an error naming `GITEA_URL`, a Gitea remote or saved forge settings, without running the `tea` CLI, and pickup SHALL fall back to the cache

### Requirement: Forge token roles

`ateam` SHALL authenticate forge reads (board sync, pickup, review evidence) with `ATEAM_TOKEN_READ` and forge writes (PR comments, label bootstrap) with `ATEAM_TOKEN_WRITE`, each falling back to the other when only one is set, and SHALL keep the existing Gitea (`GITEA_TOKEN`, then `ATEAM_GITEA_TOKEN`) and GitHub (`GH_TOKEN`, `GITHUB_TOKEN`, then `gh auth`) resolution when neither is set. Values are trimmed; a whitespace-only value counts as unset.

#### Scenario: Separate read and write tokens

- **WHEN** `ATEAM_TOKEN_READ` and `ATEAM_TOKEN_WRITE` hold different tokens
- **THEN** Gitea board sync sends the read token and a Gitea PR handoff comment or label bootstrap sends the write token, `gh` list calls run with the read token as `GH_TOKEN` and `gh pr comment` / `gh label create` with the write token, and review evidence uses the read token

#### Scenario: One role token serves both roles

- **WHEN** only one of `ATEAM_TOKEN_READ` and `ATEAM_TOKEN_WRITE` is set
- **THEN** that token authenticates both reads and writes, ahead of `GITEA_TOKEN` or `GH_TOKEN`

#### Scenario: Doctor warns on a shared token

- **WHEN** `ateam doctor` runs and reads and writes resolve to the same token (neither role variable set, only one set, or both set to one value)
- **THEN** it warns `forge reads and writes share one token; set ATEAM_TOKEN_READ and ATEAM_TOKEN_WRITE to separate tokens scoped to each role`, prints no token value, and `--check` still passes on that warning alone

### Requirement: Constant-time forge webhook verification and rate limiting

`ateam serve` SHALL default to loopback, enforce same-origin and JSON content type on browser mutations, and authenticate GitHub/Gitea webhook requests with constant-time HMAC-SHA256 verification and per-IP fixed-window rate limiting. Authentication SHALL fail closed unless unsigned webhooks are explicitly enabled, and then SHALL accept only loopback, non-cross-site requests. Only known issue and pull request events SHALL change the board, and only in the fields they carry.

#### Scenario: Webhook defaults and explicit override

- **WHEN** the server starts with default configuration
- **THEN** it binds to `127.0.0.1:8420`, requires `Content-Type: application/json` and same-origin for browser POST mutations, and limits webhook requests to 60 per minute per IP
- **AND** `/api/webhooks/gitea` verifies `X-Gitea-Signature` and `/api/webhooks/github` verifies `X-Hub-Signature-256` using `hmac.Equal` with `ATEAM_WEBHOOK_SECRET`
- **AND** unsigned requests are refused unless `ATEAM_ALLOW_UNSIGNED_WEBHOOKS=1`

#### Scenario: Valid signed Gitea webhook payload

- **WHEN** `POST /api/webhooks/gitea` receives a payload signed with `ATEAM_WEBHOOK_SECRET` for a supported event and action (an `issues` or `pull_request` event whose action has a board meaning)
- **THEN** the matching `BoardCard` column and labels update atomically in `.ateam/state.json` under `.ateam/state.lock` and the response reports `merge_allowed` based on fail-closed OpenSpec `Hold:` scanning: `false` while any hold is active or the Hold scan has failed, when the response also carries the scan error in `hold_scan_error`

#### Scenario: A webhook keeps the queue fields a sync wrote

- **WHEN** a webhook arrives for a card the last sync wrote with a milestone, its description, depends-on issues, claimed issues and review records
- **THEN** the card takes the payload's title, column, labels, branch, head commit, merged flag and link, and keeps each of those synced fields unchanged

#### Scenario: Only issue and pull request events change the board

- **WHEN** a webhook's `X-GitHub-Event` or `X-Gitea-Event` is not `issues` or `pull_request`, its action has no board meaning (such as `deleted`), or its `issue` object carries `pull_request`
- **THEN** the server answers 200 with no card and changes no card

#### Scenario: Unsigned webhooks only from this machine

- **WHEN** `ATEAM_ALLOW_UNSIGNED_WEBHOOKS=1`, no secret is set, and a webhook request comes from a non-loopback peer, names a non-loopback `Host` or `Origin`, or carries `Sec-Fetch-Site: cross-site`
- **THEN** the server answers 403 and changes no card

#### Scenario: Board reads refuse cross-site requests

- **WHEN** a board read carries `Sec-Fetch-Site: cross-site`
- **THEN** the server answers 403

#### Scenario: Whole request body bounded before any change

- **WHEN** a board JSON mutation or a `/api/webhooks/gitea` or `/api/webhooks/github` request carries a body over 1 MiB, including one valid JSON value followed by padding past the limit
- **THEN** the server reads the whole bounded body before acting, returns 413 and changes nothing
- **AND** a board mutation body holding more than one JSON value returns 400 and changes nothing, and a body within the limit is handled as before

#### Scenario: Connection I/O deadlines

- **WHEN** the board server runs
- **THEN** its `net/http` server has `ReadTimeout` 30 seconds, `WriteTimeout` 90 seconds and `IdleTimeout` 120 seconds, and an idle keep-alive connection expires after 120 seconds
- **AND** when a client stops sending a request body before the read deadline, the handler's body read fails within that deadline and returns without any change, and the failure is not answered as body overflow (413)
- **AND** these deadlines bound connection I/O only; they do not stop a handler that has started or prove the client consumed the response

#### Scenario: Listen address printed as bound

- **WHEN** `ateam serve --addr` names an address, including `:8420` with no host
- **THEN** it prints the address the listener actually bound, and when that address is not loopback it prints a warning on standard error that the board is reachable from other hosts

#### Scenario: Idle webhook clients are forgotten

- **WHEN** a webhook client sends nothing for longer than the rate-limit window, and a later webhook request arrives from any client when a sweep is due (at least one window since the previous sweep)
- **THEN** that request's limiter check first removes every client entry with no hit inside the current window, so the idle client holds no entry
- **AND** with no further requests, expired entries may remain until that sweep

#### Scenario: A replayed webhook body is acknowledged without applying it

- **WHEN** an authenticated webhook delivery carries a body byte-identical to one among the last 1024 deliveries this server process handled successfully
- **THEN** it returns 200 with `duplicate: true` and neither refreshes state nor writes a card, whatever its delivery-ID or event headers say
- **AND** a delivery refused before authentication completes (405, 429, 413, 401, 403 or 400) is neither checked nor remembered, and a delivery whose refresh or card write fails is not remembered, so its retry applies
- **AND** of identical deliveries arriving together exactly one applies and the rest return `duplicate: true`
- **AND** after 1024 later successful deliveries of other bodies, or after the server restarts, the same body applies again

### Requirement: Non-destructive Go -overlay mutation checks and PBT discipline

`ateam mutate` (`task mutate:check`) SHALL execute baseline, mutant (`go test -overlay`), after-run, and coverage-reach checks without modifying any file in the repository tree, classifying outcomes strictly as `detection` (exit 0), `survivor` (exit 1), `invalid` (exit 1), or `inconclusive` (exit 1), and refusing invalid inputs (`_test.go`, in-repo mutant, identical mutant, missing `-expect`/`-expect-text`, or `-seed 0`) with exit code 2.

#### Scenario: Mutant detected via Go -overlay without modifying repository tree

- **WHEN** `ateam mutate` runs against a non-test `.go` file and an out-of-tree mutant that causes the named test to fail with the expected assertion
- **THEN** it prints `verdict: detection`, leaves the target file's SHA-256 unchanged, and exits with status 0

#### Scenario: Reach is judged on the changed lines only

- **WHEN** the named test passes in every mutant run and the mutant inserts or deletes lines in a function the test never runs, above code the test does run
- **THEN** only the original lines between the common leading and trailing lines of the two files count as changed, or the original line just below the insertion when the mutant only inserts, so the verdict is `invalid`, not `survivor`
- **AND** when the mutant has as many lines as the original, each line counts as changed only where it differs at the same position, so in-place edits in unreached functions on either side of a reached one still give `invalid`

### Requirement: Durable shared state and five-field handoff

State SHALL round-trip mode and the five handoff fields without inventing board cards, serialize concurrent updates without losing fields, preserve the exact bytes of a cache that fails to parse before recovering from it, and render pickup prompts deterministically. PR handoff comments and pickup decision summaries SHALL preserve the recorded handoff and forge decisions.

#### Scenario: Concurrent updates

- **WHEN** independent updates set mode and handoff
- **THEN** both values survive loading the cache

#### Scenario: Stale handoff invalidation on HEAD drift or closed PR

- **WHEN** a recorded handoff's checkpoint SHA no longer matches HEAD, its branch changed, or its subject PR (matched at the start of `goal` or by the handoff's `branch` when no open PR exists for that branch) is closed/merged on the active forge in a different session
- **THEN** the handoff is marked stale, pickup reports the staleness reason instead of injecting the outdated five-field goal as active work, and pre-compact does not re-save the stale handoff
- **AND** historical PR mentions in `addresses`, `done_when`, or mid-sentence in `goal`, or a fresh handoff written in the current session at the current `HEAD` and `branch`, do not mark the handoff stale

#### Scenario: A PR number from the other forge does not stale a handoff

- **WHEN** GitHub and Gitea are both configured and a handoff's subject PR number, or a PR on its branch, matches a closed or merged cached PR card of the forge that is not active
- **THEN** that card does not mark the handoff stale, pickup and prune keep its slot, and a different session's deliberate handoff into the slot is still refused
- **AND** the handoff's `PR #<n>` label names only a PR card of the active forge

#### Scenario: Worktree merge reconciliation and pickup worktree section

- **WHEN** state is refreshed or `BuildPickupSummary` renders a repository with worktrees
- **THEN** each worktree's `merged_into_main` field is set to `true` when a `done` PR card for its branch has `merged: true` and `head_sha` matching the worktree `head` (with `ahead == 0` ancestor check as fallback and `false` when new commits exist ahead of the merged PR or when an open PR exists), and `BuildPickupSummary` prints a `Worktrees:` section listing each worktree's branch, dirty status, ahead count, and PR status (`merged via #n` or `open PR #n`)

#### Scenario: Per-agent per-branch handoff slots and pickup rendering

- **WHEN** multiple agents or branches record handoffs via `ateam state handoff`, `ateam_state(action="handoff")`, `pre-compact`, or the HTTP API
- **THEN** `.ateam/state.json` stores each handoff in `handoffs["<agent>@<branch>"]` (with `agent` resolved from `--agent`/`agent`, `ATEAM_AGENT`, the active writer lease, or branch prefix) while keeping `last_handoff` aliased to the current session's `<agent>@<branch>` slot
- **AND** `BuildPickupSummary` drops stale entries from `handoffs` per entry, prints the current session's `<agent>@<branch>` handoff first (`Last Handoff:\n...` or `Last Handoff: none for <agent>@<branch>`), and prints one deterministic line per other live handoff (`other handoffs: <agent>@<branch> (<age>, PR #<n>)`)

#### Scenario: A deliberate handoff does not replace another session's fresh handoff

- **WHEN** `ateam state handoff`, `ateam_state(action="handoff")`, or the HTTP API records a handoff into a slot that holds a non-stale handoff which is not a pre-compact auto-save and belongs to a different or unknown session
- **THEN** the write is refused and the slot is unchanged, no PR comment is posted, and the refusal names the slot, the holding session, its goal and its age (CLI exit 2, MCP tool error, HTTP 409)
- **AND** `--force` (CLI), `force: true` (MCP), or `?force=1` (HTTP) replaces it

#### Scenario: Pickup shows handoffs recorded inside linked worktrees

- **WHEN** `BuildPickupSummary` renders a worktree other than the current checkout whose own `.ateam/state.json` holds a handoff for that worktree's branch (`HEAD` for a detached worktree) in a slot the current state does not hold
- **THEN** pickup prints `    handoff: <goal> (<agent>@<branch>, <age>)` under that worktree's line, adding `, stale` when the current state's staleness rules (saved flag, worktree head, closed or merged PR, same-session exception) find it stale
- **AND** a missing or unreadable worktree state prints nothing, and storage of handoffs is unchanged

#### Scenario: State help is read-only

- **WHEN** `ateam state --help`, `ateam state -h`, or `ateam state help` runs
- **THEN** it prints every `state` subcommand and exits 0 without reading or writing `.ateam/state.json`, touching the writer lease, syncing a forge, or posting a comment
- **AND** an unknown `state` subcommand still exits 1 and names `ateam state --help`

#### Scenario: A handoff post whose outcome is unknown

- **WHEN** `ateam state handoff` or `ateam_state(action="handoff")` posts the PR comment and the send times out
- **THEN** the CLI prints `forge PR comment uncertain: <err>; rerun ateam state handoff to post it once` (exit 0) and MCP prints `PR comment: uncertain (<err>)`, never `skipped`, and no commit status is posted
- **AND WHEN** a later post finds that the PR's newest handoff comment has the same body, it posts nothing and reports `posted (already on PR)`, while a different newest body, or a failed read of the comments, posts

#### Scenario: A handoff on a branch with no open PR

- **WHEN** `ateam state handoff` or `ateam_state(action="handoff")` runs on GitHub or Gitea for a branch with no open pull request, including one whose only pull request is merged or closed
- **THEN** no comment is posted on any pull request, the CLI prints no `forge PR comment` line (exit 0), MCP prints `PR comment: skipped (no open PR for branch)`, and no commit status is posted
- **AND WHEN** the read that looks for the open pull request fails, nothing is posted and the CLI prints `forge PR comment skipped: <err>`

#### Scenario: HTTP handoff has the command-line handoff's effects

- **WHEN** a client posts a handoff to `POST /api/handoff`
- **THEN** only its goal, addresses, constraints, done-when, checks, agent, session id and post flag are read; branch, checkpoint, dirty flag, time, staleness and auto-compaction come from the server
- **AND** the session is the request's own `session_id`, never the serve process's environment or lease
- **AND** the handoff is saved with the caller's writer lease released, and unless `post` is false or the forge is local its PR comment and commit statuses are written as `ateam state handoff` writes them, a failed or uncertain post being reported without failing the request

#### Scenario: A corrupt cache is preserved, then recovered

- **WHEN** `.ateam/state.json` fails to parse as JSON and a hook event or state command loads it
- **THEN** its exact bytes are first kept at `.ateam/state.json.corrupt-<first 12 hex of their SHA-256>`, reusing an existing file there only when its bytes are identical, one stderr line names that file, and the command continues from the state a missing cache gets, with the writer and task leases read as usual
- **AND** when the copy cannot be written, the load fails and `.ateam/state.json` keeps its bytes; a read error other than a parse failure still fails the load
- **AND** cards, milestones and holds return at the next sync or refresh, mode returns to `on`, and handoff slots held only in the corrupt cache are not restored

#### Scenario: The git repository is the root from any subdirectory

- **WHEN** an `ateam` command runs in a subdirectory that has its own `AGENTS.md` below a directory holding `.git` (a directory, or a file in a linked worktree)
- **THEN** the directory holding `.git` is the repository root and its `.ateam/` holds the state
- **AND** with no `.git` in any ancestor, the nearest directory holding `AGENTS.md` is the root, else the current directory

#### Scenario: A nested state directory is shown, not read

- **WHEN** `ateam state pickup` or session-start runs from a directory below the resolved repository root, and that directory or an ancestor of it below the root (the root itself excluded) holds `.ateam/state.json`
- **THEN** the output names each such `.ateam` directory as no longer read and lists every one of its handoff slots as `    handoff: <goal> (<agent>@<branch>, <age>)`, or the path alone when the file is unreadable or malformed
- **AND** when the current directory is the root, no nested-state notice is shown
- **AND** nothing under that directory is written, merged or deleted

### Requirement: Fast Git identity across worktrees

Git identity reads SHALL resolve loose and packed refs, detached HEADs, and linked-worktree gitdir/commondir pointers, returning the branch and seven-character commit identity.

#### Scenario: Linked worktree identity

- **WHEN** a linked worktree stores its branch ref in the common git directory
- **THEN** identity reads resolve that branch and commit

### Requirement: Inline shortcut inventory

Shortcut scanning SHALL report the source path, line, limit, and revisit trigger from supported source comment markers. `ateam state debt` SHALL warn on stderr for each shortcut whose revisit trigger is not specified.

#### Scenario: Source marker

- **WHEN** a source file contains a shortcut comment with a comma-separated revisit trigger
- **THEN** the inventory preserves its location and both fields

#### Scenario: Rust and Python sources outside build output

- **WHEN** `.rs` or `.py` files carry shortcut comments, including copies under `target`, `.venv`, or `__pycache__` directories at any depth
- **THEN** the inventory reports the source files and omits every file under those directories

#### Scenario: Java sources outside build output

- **WHEN** `.java` files carry `//` shortcut comments, including copies under a `.gradle` directory, a `build` directory beside a Gradle build or settings script, a `target` directory beside `pom.xml`, and a path listed in the root `.gitmodules`
- **THEN** the inventory reports the source files and omits every file under those directories

#### Scenario: Rust doc comments and bracketed commas

- **WHEN** a shortcut follows `///`, `//!`, or `/// //`, or its limit contains a comma inside parentheses or brackets
- **THEN** the inventory reports it and splits the limit from the revisit trigger at the first comma outside those brackets

#### Scenario: A long line does not hide a file's shortcuts

- **WHEN** a source file has a line longer than 64 KB and a shortcut comment on a later line
- **THEN** the inventory reports that shortcut with its line number

#### Scenario: Generic directory names are skipped only at the root

- **WHEN** shortcut comments sit under `build`, `bin`, `docs`, `vendor`, or `benchmarks` directories nested below the repository root, and under directories of those names at the root
- **THEN** the inventory reports the nested ones and omits the root ones

#### Scenario: Shortcut without a revisit trigger

- **WHEN** a shortcut comment's line has no comma, so its revisit trigger reads `not specified`
- **THEN** `ateam state debt` prints one stderr warning naming its `<path>:<line>` and the `<the limit>, <when to upgrade>` form, still prints the full JSON inventory on stdout, and exits 0

### Requirement: Task target discovery and validation

Task execution SHALL discover top-level targets in the project Taskfile and reject unknown targets before invoking the task runner.

#### Scenario: Unknown target

- **WHEN** a caller requests a target absent from the Taskfile
- **THEN** execution returns an unknown-target error

#### Scenario: A task run that overruns its deadline or is cancelled

- **WHEN** a task run through `ateam task` or the MCP `ateam_task` call reaches its deadline or its context is cancelled while the task or a process it started is still running
- **THEN** on Unix the whole process group of the `task` process SHALL be killed and the call SHALL return within about one second of the deadline, without waiting for a descendant that holds its output open
- **AND** a failed run's error SHALL name the target and the failure without repeating the output, which is returned beside it: `ateam task` prints it once and the MCP `ateam_task` result carries the output followed by the error

### Requirement: Agent initialization and configuration parity

Initialization SHALL write usable canonical instructions, skill adapters, hook settings, and OpenSpec scaffolding. Parity checks SHALL reject missing AGENTS imports, instruction size overflow, mismatched rule row counts, copied adapter checklists, missing native hook configuration, placeholder workflow content, and documented hook event drift.

#### Scenario: Generated configuration

- **WHEN** a repository is initialized with default templates
- **THEN** its agent configuration passes parity checks

#### Scenario: Shipped review-pr skill

- **WHEN** a repository is initialized with default templates
- **THEN** `.agents/skills/review-pr/SKILL.md` is written with the same body this repository uses, with thin adapters at `.claude/skills/review-pr/SKILL.md` and `.gemini/commands/review-pr.toml`, and parity checks reject a canonical `review-pr` skill that loses its numbered steps or the record grammar markers `reviewed-by:` and `Reviewed at`

#### Scenario: Build provenance and duplicate server detection in doctor

- **WHEN** `ateam version`, `session-start`, or `ateam doctor` runs
- **THEN** build provenance (`vcs.revision` or `-ldflags` commit) is reported in `ateam version` and the `[ateam]` session-start line (or `unknown` when built without VCS metadata), and `ateam doctor` lists running `ateam serve` and `ateam mcp` processes (with their build commits) and warns when the binary has no build provenance (`binary has no build provenance; build with task build`), when the binary commit is behind checkout `HEAD` (`binary <build> is behind HEAD <head>; <advice>`, where the advice names the binary to rebuild or replace per Requirement: Build provenance names the binary the hooks run) or not an ancestor of checkout `HEAD`, when hook latency exceeds `10000 us` (`<10ms` budget), when a running `ateam mcp` process is stale, or when multiple `ateam serve` processes are running concurrently

#### Scenario: Stale or missing binary build provenance warning at session start

- **WHEN** `ateam hook --event session-start` runs in the ateam checkout (root `go.mod` declares `module github.com/c360studio/ateam`) with a resolved `HEAD` commit
- **THEN** it compares the embedded build commit (`state.BuildRevision()`) against `ReadFastGitHead` without spawning a git subprocess, emits `binary <build> is behind HEAD <head>; <advice>` (the advice names the binary to rebuild or replace per Requirement: Build provenance names the binary the hooks run) when the binary commit differs from `HEAD`, emits `binary has no build provenance; build with task build` when build provenance is `unknown` or `dev`, and emits neither line when the binary commit matches `HEAD`

#### Scenario: Build provenance checks only the ateam checkout

- **WHEN** the session-start hook or `ateam doctor` runs in a checkout whose root `go.mod` does not declare `module github.com/c360studio/ateam` (or that has no `go.mod`)
- **THEN** neither compares the binary's build commit with the checkout's `HEAD`: the hook prints neither a `binary <build> is behind HEAD` line nor a `binary has no build provenance` line, doctor prints no not-an-ancestor warning and reports `build_provenance: not applicable (binary is not built from this checkout)`, and the module path is read from `go.mod` with a line scan, without spawning a subprocess
- **AND** in the ateam checkout both checks behave as before

#### Scenario: Forced init backs up hand-written harness documents

- **WHEN** `ateam init --force` would replace an existing file, for example `AGENTS.md`, a contract under `.agents/contracts/`, a skill under `.agents/skills/` or `openspec/config.yaml`, and the existing content differs from the template
- **THEN** the existing bytes are first written to `<name>.ateam-backup-<YYYYMMDD-HHMMSS>` beside the file, and the init result lists each backup path under `backed_up`
- **AND** every backup is written, synced and closed before any file is written, so if any backup cannot be written init fails without replacing any file, and a partly written backup is removed
- **AND** a file whose content already equals the template gets no backup, nor does a client configuration file, which `--force` never replaces
- **AND** when init fails after making backups, it still reports their paths, and `backed_up` is an empty list rather than `null` when nothing was backed up

#### Scenario: Init appends a missing ignore entry by whole line

- **WHEN** `ateam init` adds `.ateam/`, `.worktrees/` and `.enjoy-logs/` to `.gitignore`
- **THEN** an entry counts as present only when a line equals it once trimmed, so a comment or a longer path that contains it does not suppress it
- **AND** when `.gitignore` exists but cannot be read, init fails with the read error and does not write it

#### Scenario: Forced init replaces a symlinked file instead of writing through it

- **WHEN** `ateam init --force` would replace a generated file whose path is a symbolic link, for example an `AGENTS.md` that links to a shared rules file outside the repository
- **THEN** init removes the link and writes the template as a regular file at that path, so the link's target is never opened for writing and keeps its bytes
- **AND** a symlinked file whose target differs from the template is still backed up first, and the backup holds the target's bytes

#### Scenario: Init never writes through a symlinked .gitignore

- **WHEN** `ateam init` finds `.gitignore` is a symbolic link, live or dangling, and the link's target lacks one of `.ateam/`, `.worktrees/` and `.enjoy-logs/`
- **THEN** init writes neither the link nor its target, so the target keeps its bytes and a dangling link's target is not created
- **AND** init still succeeds and prints on stderr `ateam init: warning:` naming the link and each missing line to add by hand
- **AND** a symlinked `.gitignore` that already has every entry gets no warning

#### Scenario: Gemini context file uses the nested key

- **WHEN** `ateam init` writes `.gemini/settings.json`, or doctor checks a Gemini settings file
- **THEN** init writes `"context": {"fileName": "AGENTS.md"}` and no top-level `contextFileName`, because Gemini CLI reads only the nested key
- **AND** doctor accepts only a `context.fileName` of `AGENTS.md`; a file that names `AGENTS.md` only in the top-level `contextFileName` fails with `missing context.fileName AGENTS.md (Gemini CLI ignores the top-level contextFileName)`

#### Scenario: Quoted ateam commands parse

- **WHEN** `AGENTS.md`, `.agents/protocol.md`, a contract under `.agents/contracts/` or a skill under `.agents/skills/` quotes an inline `ateam` command
- **THEN** `task verify` fails when ateam's own flag definitions would reject it: an unknown flag, a flag after the first positional argument, or a value flag missing its value before the next token; a span ending on a value flag is accepted as a reference to that flag

#### Scenario: The rules index names only existing test files

- **WHEN** `task verify` runs in this repository and the enforcement column of `.agents/rules-index.md` names a test file, a backticked path ending in `_test.go` or in `.test.` or `.spec.` plus a JavaScript or TypeScript extension, that does not exist
- **THEN** the unit tests fail, naming the path and its row
- **AND** they also fail when the index names no test file at all
- **AND** they fail, naming the function and its row, when the column names a backticked `Test`, `Fuzz` or `Example` function that no `_test.go` file declares in the directory of the path named before it in the same cell, or that has no path before it in that cell
- **AND** `ateam doctor` and the index `ateam init` writes are unchanged

### Requirement: Board state and authenticated API access

The board SHALL expose state and support card creation, movement, handoff, and mode updates through its API, with the static application served at the root. Without an API token, protected reads and writes SHALL accept only loopback clients that address a loopback host; when a token is configured, every client SHALL supply it. Board helpers SHALL group cards into all six canonical columns, and filter by text, agent, forge, and column.

#### Scenario: Repository and dashboard behavior

- **WHEN** a user manages repositories and operates the dashboard
- **THEN** The board SHALL support persisted repository registration, a selected repository, explicit forge settings, canonical OpenSpec requirement details and Current Ops. Mutations SHALL refuse a stale repository selection; failed persistence SHALL not change registration in memory. Explicit forge removal SHALL survive refresh, while automatic detection SHALL follow origin changes. Sync SHALL address the configured target and SHALL not fall back to a different repository after failure. Current Ops SHALL distinguish the selected checkout's inspected dirty state from uninspected worktrees, and compatible checkpoint SHA abbreviations SHALL not imply drift. Dashboard loads SHALL discard superseded results and clear stale state on failure. Dialogs SHALL contain focus, support Escape, and expose submission feedback.

#### Scenario: Repository selection history

- **WHEN** a user adds and selects another repository, then removes it
- **THEN** state and model routing follow that selection and fall back to the startup repository
- **AND** stale clients cannot write to the newly selected repository

#### Scenario: Tokenless request addressed to another host

- **WHEN** a loopback client sends a protected read or write with no token configured, and its `Host`, or its `Origin` when present, is not `localhost`, `127.0.0.1` or `[::1]`, with or without a port
- **THEN** the request is refused with 403 and writes nothing
- **AND** with a loopback `Host` and no foreign `Origin` it is served, and with a token configured the host is not checked

#### Scenario: Configured token

- **WHEN** a loopback client requests protected state without the configured token
- **THEN** the request is unauthorized

#### Scenario: Merged worktree badge in Current Ops

- **WHEN** Current Ops renders worktrees alongside synced pull-request cards and git branch ancestry
- **THEN** a worktree whose branch PR is merged (and has no newer unmerged commits ahead of `main` or the merged PR head) or whose branch is an ancestor of `main` with no open PR is marked `merged` (`Merged / potentially stale`) with its merge evidence (`Merged via PR #N` or `Branch ancestor of main`) while preserving local dirty status
- **AND** worktrees with an open PR, a closed-unmerged PR, new commits after a merged PR, or unavailable forge evidence are not marked `merged`

#### Scenario: In-flight change read view across worktrees

- **WHEN** a client reads `/api/openspec` while another worktree's branch holds an OpenSpec change on `Hold: OPEN-Q`
- **THEN** the response lists that change once with its branch, its worktree, its `proposal.md` text and its approval state read from that worktree's files
- **AND** the OpenSpec tab sorts changes holding on `OPEN-Q` first and links each to its branch's pull request when the synced cards hold one

#### Scenario: Clearing a card's agent

- **WHEN** a client moves a card with `"agent": ""`
- **THEN** the stored card has no agent, while a move that omits `agent` keeps the stored one
- **AND** when a move fails, the board's agent select shows the stored agent again

#### Scenario: Card links accept only http(s)

- **WHEN** a client creates or upserts a card whose non-empty URL lacks an `http` or `https` scheme and a host, such as `javascript:alert(1)`
- **THEN** the write is refused (400 from `POST /api/cards`) and nothing is stored
- **AND** the board renders a card URL as a link only when it is `http(s)`, whatever the cache already holds

#### Scenario: Current Ops reads each worktree's handoff

- **WHEN** the state carries per-session `handoffs` and Current Ops renders a worktree
- **THEN** it shows the handoff keyed `<agent>@<branch>` for that worktree, else the newest one recorded on that branch
- **AND** a worktree with no handoff shows `no handoff recorded`, never invented verification or constraints

#### Scenario: Board errors read as errors

- **WHEN** a sync, move, card creation, mode switch or state load answers non-2xx, or the state carries `board_sync_error`, `status_write_error` or `hold_scan_error`
- **THEN** the board shows the server's error text as an error, or the field as a warning, not a transient notice
- **AND** a second submit of the new-card form while the first is in flight creates no second card

#### Scenario: Unsynced board and requirement links

- **WHEN** the board has never synced a forge
- **THEN** the state JSON omits `board_synced_at`, so a remote-configured worktree with no PR evidence shows `Forge merge status not synced`
- **AND** a card links to a requirement by its ID only as a whole word, so `GH-1` does not match text naming `GH-12`

#### Scenario: Unknown API paths

- **WHEN** a client requests a path under `/api/` that no route serves
- **THEN** the server answers 404 with a JSON error, not the application's `index.html`

### Requirement: Accurate positioning and adoption boundaries

The README and adoption documentation SHALL identify ATeam as an opinionated harness primarily grounded in Go development, and SHALL NOT present it as an experimentation lab that measures harness effects. They SHALL distinguish language-independent coordination mechanisms from Go-specific tooling, project-owned verification tasks, and unvalidated language support. Relevant generated instructions SHALL reflect the same limitations.

#### Scenario: Adopting in a non-Go repository

- **WHEN** a reader evaluates ATeam for a non-Go project
- **THEN** the documentation explains that initialization does not detect or adapt to the project language, mutation tooling requires non-test Go source, shortcut scanning uses an explicit extension allowlist, and the project must supply its own Taskfile and verification commands

#### Scenario: Adopting in a Rust repository

- **WHEN** a reader adopts ATeam in a Cargo repository
- **THEN** the adoption guide names what works unchanged, the Rust debt-scan and test-attribution support, `cargo-mutants` as the mutation recipe with its outcome mapping, the excluded-crate worktree fix, and a `task verify` example, and generated instructions label Go-only tools as examples

#### Scenario: Adopting in a Java repository

- **WHEN** a reader adopts ATeam in a Gradle or Maven repository
- **THEN** the adoption guide names what works unchanged, the Java debt-scan and test-attribution support with its undetected forms, PIT as the mutation recipe with its outcome mapping, the per-worktree submodule step, and Gradle and Maven `task verify` examples, and generated instructions label Go-only tools as examples

#### Scenario: Adopting in a JavaScript, TypeScript or SvelteKit repository

- **WHEN** a reader adopts ATeam in an npm project, plain JavaScript, TypeScript or SvelteKit
- **THEN** the adoption guide names npm (workspaces included) on Node 22 and 24 as the claimed setup and pnpm, Yarn, Bun and Deno as not claimed, gives a `task verify` example whose steps call the project's own package scripts plus the `ateam` checks, says `ateam init` writes no Taskfile and adds only missing `.gitignore` entries to existing files, gives the copy-and-checksum mutation recipe in which a mutant that fails type-check or build is `invalid`, never `detection`, and a StrykerJS outcome mapping that does not claim Svelte, and generated instructions point to that section

#### Scenario: Interpreting discipline claims

- **WHEN** a reader evaluates Ponytail modes
- **THEN** the documentation distinguishes injected agent guidance from enforced behavior, and names use across adopting repositories, not a built-in measurement, as the evidence for what works

#### Scenario: No benchmark gate in generated instructions

- **WHEN** `ateam init` writes `AGENTS.md`, `.agents/rules-index.md` and `.agents/protocol.md`
- **THEN** no Definition of Done step, rule row or command names `ateam bench`, and `ateam init` adds no `benchmarks/runs/` line to `.gitignore`

#### Scenario: Describing the cost-accounting record

- **WHEN** a reader evaluates the engagement cost-accounting record
- **THEN** the adoption documentation states that it records local timing and identity events only, carries no prompt text, tokens or cost, is committed only in the project's own repository, and is not evidence about harness effects

### Requirement: Deterministic test-to-spec attribution

ATeam SHALL enforce attached machine-readable requirement citations for supported Go, Vitest, Rust, and Java tests through an offline deterministic gate in `task verify`. Missing, malformed, unsafe, or unresolved citations and parse failures SHALL fail verification. Attribution SHALL NOT be presented as semantic coverage proof. Detailed discovery, syntax, and resolution rules are specified by the test-attribution capability.

#### Scenario: Valid multiple requirement citations

- **WHEN** a supported test has attached valid citations to two unique requirements within the repository
- **THEN** the checker accepts that test's attribution and produces deterministic results

#### Scenario: Missing or unresolved attribution

- **WHEN** a supported test has no citation or cites a missing or ambiguous requirement
- **THEN** the checker reports the test or citation location and exits nonzero

#### Scenario: Unsafe reference or malformed source

- **WHEN** a citation escapes the repository or a supported source file cannot be parsed
- **THEN** the checker refuses the input without accepting incomplete scan results

#### Scenario: Verification integration

- **WHEN** task verify runs on a tree with an unattributed supported test
- **THEN** verification fails on the attribution gate

### Requirement: Client-readable MCP registration

ATeam initialization SHALL place MCP registration in the supported configuration surface for each supported client, preserve unrelated existing settings, and document any required migration or manual setup. Local parity checks SHALL validate the expected registration structure without representing that result as proof of a live client connection, and `ateam doctor` SHALL warn without failing `--check` when a hook or `cwd`-less `ateam` MCP command uses a relative path.

#### Scenario: Codex MCP discovery

- **WHEN** ATeam is initialized for Codex in a trusted disposable project with its executable available
- **THEN** the registration uses Codex's supported MCP configuration surface and client discovery can identify the ATeam server without relying on an entry in a hooks file

#### Scenario: Existing client configuration

- **WHEN** initialization encounters existing client settings and servers
- **THEN** unrelated configuration is preserved and any required manual migration is explained instead of silently overwriting settings

#### Scenario: Relative hook or MCP command path warning

- **WHEN** `ateam doctor` inspects hook commands (`.claude/settings.json`, `.codex/hooks.json`, `.gemini/settings.json`, `.agents/hooks.json`, or the active `ATEAM_HOOK_SCOPE=user` source) or `ateam` MCP registrations (`.mcp.json`, `.codex/config.toml`, `.gemini/settings.json`, `.agents/plugins/ateam/mcp_config.json`)
- **THEN** it emits a warning naming the file, the command, the start-at-root constraint, and `https://github.com/C360Studio/ateam#install-a-release-adopters` for each `ateam` command that contains `/` and is not an absolute path, a `~/` path, or a host-variable path starting with `$` (such as `"$CLAUDE_PROJECT_DIR"/...` or `"$GEMINI_PROJECT_DIR"/...`), unless an MCP entry sets a non-empty `cwd`, and `--check` still passes on that warning alone

### Requirement: Accurate MCP integration documentation

The MCP guide SHALL document the implemented tools and actions, prompts, resources, launch requirements, repository working directory, state/task/posting side effects, and verification steps. It SHALL distinguish local configuration checks, direct protocol tests, and real-client connection evidence.

#### Scenario: Following the MCP guide

- **WHEN** a user follows the setup and smoke-check instructions
- **THEN** examples match the exposed schema, do not advertise an unsupported sync action, and explain local-only handoff using post=false

#### Scenario: Posting side effect at the tool boundary

- **WHEN** an MCP client lists tools
- **THEN** the `ateam_state` `post` property states that an omitted or `true` value attempts a PR comment and `false` saves the handoff locally only, and the canonical handoff skill tells agents to pass `post` explicitly

### Requirement: Default client context compaction limits

ATeam initialization SHALL scaffold the context and compaction defaults specified below into newly created client configurations while preserving pre-existing client files unchanged. Parity checks SHALL validate configured fields, reject out-of-range or non-numeric values, and permit valid custom or omitted fields in preserved configurations.

#### Scenario: Newly initialized repository context limits

- **WHEN** `ateam init` creates `.claude/settings.json`, `.codex/config.toml`, and `.gemini/settings.json` in a repository without pre-existing client configs
- **THEN** `.claude/settings.json` sets `autoCompactWindow` to `500000` and `env.ENABLE_TOOL_SEARCH` to `"true"`, `.codex/config.toml` sets top-level `model_context_window = 500000` and `model_auto_compact_token_limit = 450000`, and `.gemini/settings.json` sets `model.chatCompression.contextPercentageThreshold` to `0.5`

#### Scenario: Invalid configured context limit rejected by parity check

- **WHEN** a project client configuration specifies a non-positive or out-of-range context limit (such as `autoCompactWindow < 100000` or `> 1000000`, `model_auto_compact_token_limit > model_context_window`, `contextPercentageThreshold` outside `(0, 1]`, or `env.ENABLE_TOOL_SEARCH` other than `true`, `false`, `auto` or `auto:N` with integer N from 0 to 100)
- **THEN** `CheckParity` reports a violation naming the file and field

### Requirement: Merge gate and CI workflow enforcement

CI SHALL enforce the pinned verification workflow and aggregate `Required` check, and `merge-check.yml` the `Merge check`. The merge check SHALL require an active strict `main` ruleset (on Gitea, branch protection requiring `CI / Required (pull_request)` with `block_on_outdated_branch`) requiring each check in `ATEAM_REQUIRED_CHECKS` when set, review by a not-weaker reviewer for non-draft code PRs, and no open known flakes unless the PR closes them, on GitHub and on Gitea.

#### Scenario: Complete workflow and merge-check contract

- **WHEN** the workflow and merge check are evaluated
- **THEN** `.github/workflows/ci.yml` SHALL trigger on `push` to `main` and `pull_request` (`opened`, `synchronize`, `reopened`, `ready_for_review`), pin every job to `ubuntu-24.04` with read-only permissions, run `Verify` (`15` minute timeout, `ateam doctor --check` and `task verify`), and gate merges on the aggregate `Required` job beside `Merge check` (`scripts/merge-check.sh`, in `.github/workflows/merge-check.yml`) (`if: always()`, reading each needed job's result by name as `<job>=${{ needs.<job>.result }}`). `scripts/merge-check.sh` (`task merge:check`) SHALL verify the active `main` ruleset requiring `Required`, or each check `ATEAM_REQUIRED_CHECKS` lists (`strict_required_status_checks_policy=true`), classify a changed file (and any `previous_filename` on rename) as a document only when its path ends in `.md` (other than the instruction files the `model-review` Requirement *Review record run and the Claude review-pr adapter* names as code) or starts with `openspec/` and ends in `.md`, `.yml`, `.yaml`, or `.json`, enforce review (`implemented-by:` and `reviewed-by:` each naming one of `claude`, `codex`, `gemini`, the reviewer not weaker by tier then band through `ateam review compare`, and different agents only when the policy sets `cross_provider`) on non-draft code pull requests, and block merges while any open `class:flake` issue is not closed by the pull request.

#### Scenario: Pinned CI workflow and Required aggregate

- **WHEN** `.github/workflows/ci.yml` is evaluated against the merge-gate contract
- **THEN** `pull_request` lists `opened`, `synchronize`, `reopened`, and `ready_for_review`, every job runs on `ubuntu-24.04` without write permissions, there is no `merge-check` job, `verify` runs under `if: github.event_name != 'pull_request' || !github.event.pull_request.draft`, `required` needs `verify` under `if: always() && (github.event_name != 'pull_request' || !github.event.pull_request.draft)` and fails unless every needed job succeeded, its step reading each job `required` needs exactly once as `<job>=${{ needs.<job>.result }}` and never through `needs.*`, which Gitea 28.4 evaluates empty (#735), so an empty result fails like any other non-`success` one, each of the two is named `${{ github.event.pull_request.draft && '<name> (draft, skipped)' || '<name>' }}` for its check name `Verify` or `Required`, and `concurrency.cancel-in-progress` is `${{ github.event_name == 'pull_request' && github.event.action != 'ready_for_review' }}` so the run that marking a draft ready starts never cancels the in-flight run for the same head and leaves a failed `Required` on it

#### Scenario: Review strength and known-flake merge check

- **WHEN** `scripts/merge-check.sh` runs for a pull request or a `main` push
- **THEN** it checks the active `main` ruleset for `Required` (`strict_required_status_checks_policy=true`), treats any path under `openspec/` not ending in `.md`, `.yml`, `.yaml`, or `.json` (such as `.py`, `.sh`, `.go`, `.lock`, or executables) as code, requires non-draft code PRs to carry one `implemented-by:` and one `reviewed-by:` line each naming an agent (`claude`, `codex`, `gemini`) and its model in parentheses after the agent (several comma-separated on `implemented-by:`; a missing or blank model is a finding); once `.agents/review-policy.json` exists, each model is followed by its native effort (`claude (sonnet, medium, opus, high)`), the runs pass to `$ATEAM review compare` (default `ateam`; the CI job and `task merge:check` build it) whose findings, including a missing effort, are review findings and whose exit other than 0 or 1 is unavailable (exit 2), and the two lines must name different agents only when the policy sets `cross_provider: true`; verifies PR commit list completeness against the PR's `commits` count and `head.sha`, requires a PR comment review record (`reviewed-by: <agent>` or a `### Independent Cross-Agent Review` heading) designating a single full or short commit SHA in the PR's commit list, paginates commit file lists (failing closed on truncated pages or the 3,000-file ceiling) to allow later commits after the latest recorded commit only when each is a merge of `main` touching none of the PR's changed code files (a PR file it touches that is a document, such as the `openspec/specs/<capability>/spec.md` a later archive commit changes, does not count, as a documents-only commit would not) or a documents-only commit (failing any other later commit with `review record at <sha> is older than content commit <sha>; request re-review`), and blocks merges when any open `class:flake` issue is not closed by the pull request

#### Scenario: Gate-file changes wait for the owner

- **WHEN** a pull request's changed files, or a rename's previous path, include a gate file, a path named in Requirement *One gate-file list*
- **THEN** the `Gate files` check (`.github/workflows/gate-files.yml` on `pull_request`, running `scripts/gate-files.sh` from the pull request's checkout with read-only permissions and reading pull request state through the API only) fails until the pull request carries the label `gate-change-approved` and its newest comment starting `gate-change-approved: <sha>` names the pull request's live head (a prefix of at least 7 hex digits), and passes for a pull request that touches no gate file
- **AND** a push after that comment fails the check, naming the approved sha and the new head, until the owner posts a comment for the new head
- **AND** `gate-files.yml` runs on `opened`, `synchronize`, `reopened`, `ready_for_review`, `labeled`, `unlabeled` and `edited`, so retargeting a pull request's base, which changes its file list but not its head, reruns the check
- **AND** a failed read, a file list that is not a list of file objects, or one shorter than the pull request's `changed_files` (the listing stops at 3,000 files) exits 2 naming the read, never counted as no gate file
- **AND** a pull request that edits `scripts/gate-files.sh` or `gate-files.yml` is judged by its own edited copy, so review of that pull request is the control; one that deletes the workflow or renames the job reports no check named `Gate files`, which the `main` ruleset requires, and stays blocked, while one that keeps a job under that name passes whether it runs a weakened script or is skipped, since GitHub counts a skipped job as passing
- **AND** the same holds on Gitea for `.gitea/workflows/gate-files.yml`, which runs `scripts/gate-files.sh` with `ATEAM_FORGE=gitea` to read Gitea's API with `curl`, every file page until an empty one, and the labels from the pull request
- **AND** the `Merge check` job checks out and builds from the base commit (`github.event.pull_request.base.sha`), so the merge-check script, the review policy it reads, and the `ateam` binary are never taken from the pull request they judge
- **AND** the code `ateam review gate` runs to pick the forge, parse `ATEAM_REQUIRED_CHECKS` and read the token lives in `internal/review/gatecmd`, with its forge detection and read token in `internal/review/` (`DetectForge`, `ReadToken`), and the `review gate` dispatch in `cmd/ateam/review.go`, so a change to any of them is a gate-file change; only `cmd/ateam/main.go`'s `review` case stays outside, with code review as its control

#### Scenario: Merge check on either forge

- **WHEN** `scripts/merge-check.sh` runs
- **THEN** it runs `$ATEAM review gate` (default `ateam`), which picks the forge from `ATEAM_FORGE`, else under Actions from `GITHUB_SERVER_URL` (`https://github.com` is GitHub, any other root is Gitea) with `GITHUB_REPOSITORY`, else from `origin`, else GitHub through `gh`, and prints `merge-check: forge=<forge> repo=<owner>/<repo> (from <source>)` without the host
- **AND** GitHub is read through `gh` with the argv the shell script used, and Gitea through API v1 with `GITEA_TOKEN`, with the same review and known-flake lines on both
- **AND** `.gitea/workflows/merge-check.yml` is `.github/workflows/merge-check.yml` with only the merge-check step's credentials changed, to `GITEA_TOKEN: ${{ github.token }}` (no extra secret), and its `ATEAM_REQUIRED_CHECKS` to the Gitea contexts

#### Scenario: Gitea up-to-date rule

- **WHEN** the merge check reads Gitea
- **THEN** the up-to-date rule holds only when `main` is `protected`, the branch protection in force on it (`effective_branch_protection_name`) has `enable_status_check` and lists exactly `CI / Required (pull_request)`, or each context `ATEAM_REQUIRED_CHECKS` lists, in `status_check_contexts` (no glob), and, when the rule can be read, has `block_on_outdated_branch`; otherwise it fails like a GitHub ruleset without the strict setting
- **AND** when reading the rule answers 403 or 404 (the Gitea Actions job token, the only token the CI job uses), the branch's `protected`, `enable_status_check` and `status_check_contexts` decide and the run prints `merge-check: rule strict=unverified (branch protection needs a repo-admin token; the job token can see protected, status check and context only)`
- **AND** any other failed read of the branch or the rule (401, 5xx, a wrong shape) exits 2, never passes

#### Scenario: Gitea review evidence

- **WHEN** the merge check reads a Gitea pull request
- **THEN** its file and commit lists are read page by page and must match `X-Total-Count` (and the files `changed_files`), the commit list is taken oldest first and must end at `head.sha`, and every commit after the review record is a finding needing a new review until a live run shows Gitea's commit file lists are complete

#### Scenario: Gitea closing references

- **WHEN** an open `class:flake` issue exists on Gitea
- **THEN** the label is read from the repository's labels first (Gitea discards an unknown label in an issue filter, so a missing label never reads as an empty list), the open issues are filtered for the label client side, and a flake counts as closed only when its timeline holds a `ref_action` of `closes` from this pull request in the same repository; the description is not parsed

#### Scenario: Draft pull requests defer CI and ready revisions run every gate

- **WHEN** a `pull_request` event arrives on GitHub for a draft pull request
- **THEN** `Verify`, `Merge check`, `Required`, and `Gate files` do not run (`if: github.event_name != 'pull_request' || !github.event.pull_request.draft`, with `Required` as `always() && (...)`, `Merge check`, whose event is always `pull_request`, as `if: ${{ !github.event.pull_request.draft }}`, and `Gate files`, whose event is also `pull_request`, as `if: ${{ !github.event.pull_request.draft || github.event.action == 'unlabeled' }}`, so removing a label on a draft still replaces an earlier `Gate files` pass at the same head), and each is renamed on a draft (`name: ${{ github.event.pull_request.draft && '<job> (draft, skipped)' || '<job>' }}`) so no check run named `Required`, `Merge check`, or `Gate files` exists at a draft head and the required contexts stay unreported; GitHub does not evaluate a skipped job's `name:`, so the draft's skipped check run carries the raw expression text, which is also not a required name
- **AND** a non-draft `opened` or `reopened`, a `ready_for_review`, and every `synchronize` while the pull request is not a draft run `Verify`, `Merge check`, `Required`, and `Gate files` against the head revision under their required names, and `push` to `main` still runs `Verify`
- **AND** whenever `Required` runs for a non-draft revision it fails on any needed result other than `success`, including `skipped`
- **AND** on Gitea, `.gitea/workflows/ci.yml` adds `edited` to its `pull_request` types and skips `Verify` on a WIP pull request under the same guard, as `.gitea/workflows/merge-check.yml` skips `Merge check`, with `required` under `if: always() && (github.event_name != 'pull_request' || !github.event.pull_request.draft)` and each skipped job renamed `<name> (draft, skipped)` as on GitHub, so a rerun of a WIP run, which re-evaluates its saved `draft=true` event, never posts under a required context; `.gitea/workflows/gate-files.yml` lists `edited`, as its GitHub twin does, runs under `if: ${{ !github.event.pull_request.draft || github.event.action == 'label_updated' || github.event.action == 'label_cleared' }}`, and keeps the name `Gate files` for those two actions; the existing `concurrency` rule cancels an in-flight WIP run when the pull request leaves WIP; and this needs Gitea 28.x, as `docs/adoption.md` states, because older Gitea evaluates neither `name:` nor the compound `always()`

#### Scenario: Archive after a clean main merge
- **WHEN** on GitHub the commits after an approving record are a merge of `main` that brought in another change's edit to `openspec/specs/harness/spec.md`, then a documents-only archive commit that also changes that file, so it is a PR file at the head
- **THEN** `Merge check` keeps the record and names no content commit
- **AND** a merge of `main` that touches a PR file outside the documents, such as a `.go` file or `.agents/contracts/developer.md`, still fails with `review record at <sha> is older than content commit <sha>; request re-review`

### Requirement: MCP process attribution

`ateam doctor` and the session-start hook SHALL warn only about `ateam mcp` processes that serve the current repository, and SHALL compare a server's build with checkout `HEAD` only in the ateam checkout.

#### Scenario: Foreign MCP process

- **WHEN** a live `ateam mcp` process is not in this root's registry and its working directory is readable and is neither this root nor a linked worktree of it
- **THEN** doctor lists it in `running_mcp_processes` with `repo: other` and emits no warning for it, and the session-start hook prints no line for it

#### Scenario: Unregistered MCP process in this repository

- **WHEN** a live `ateam mcp` process is not in this root's registry and its working directory is this root, or its working directory cannot be read
- **THEN** doctor and the hook warn about it as before

#### Scenario: Older-than-HEAD comparison outside the ateam checkout

- **WHEN** doctor or the session-start hook runs in a checkout whose root `go.mod` does not declare `module github.com/c360studio/ateam`
- **THEN** the hook prints no `MCP server PID n (build x) is older than HEAD; restart the client` line
- **AND** doctor does not compare a server's build with checkout `HEAD`; it compares with the on-disk `bin/ateam` build, as it does when there is no `HEAD`

### Requirement: Adopter rules parity

`ateam doctor` SHALL check an adopter's rule files for agreement with each other, and its protocol for the markers the harness depends on, without requiring ateam's own section titles or protocol headings.

#### Scenario: Adopter rule sections that agree

- **WHEN** `AGENTS.md` and `.agents/rules-index.md` have the same numbered rule sections, with the same titles in the same order and the same row count per section, whatever the titles, their number, or the heading level used in each file (per file, the one heading level whose numbered sections own table rows; other numbered headings are ignored), and whatever the table's header wording, separator alignment (a separator row has at least one `-`; an all-blank row is a row), indentation or spacing after `|`
- **THEN** doctor reports no rules-parity violation

#### Scenario: Ambiguous rule heading levels

- **WHEN** numbered `## N.` and numbered `### N.` sections in the same file both own table rows
- **THEN** doctor reports a violation for that file saying the rule sections are ambiguous and that only the rule section headings should be numbered, and does not certify parity by picking one level

#### Scenario: Adopter rule sections that disagree

- **WHEN** a numbered section's title, position, or row count differs between `AGENTS.md` and `.agents/rules-index.md`
- **THEN** doctor reports a violation naming the section and the file in which it differs

#### Scenario: Adopter rule section without table rows

- **WHEN** a numbered rule section in `AGENTS.md` or `.agents/rules-index.md` has no table rows, even when the other file agrees
- **THEN** doctor reports a violation naming the section and the file

#### Scenario: Protocol markers

- **WHEN** `.agents/protocol.md` lacks any of `Deliverable`, `non-goals`, `Definition of Done`, `Stop boundary`, `ateam state handoff`, or `openspec/changes/archive/`
- **THEN** doctor reports a violation naming the missing obligation and where the upstream template puts it, and its headings are not checked

### Requirement: Adopter skills and adapter aliases

`ateam doctor` SHALL apply its canonical-skill checks only to the nine skills ateam generates (`pickup`, `handoff`, `preflight`, `ponytail`, `review-pr`, `design`, `coordinate`, `prepare`, `cleanup`), and SHALL check other skills and adapters only for links that resolve.

#### Scenario: Adopter skill

- **WHEN** `.agents/skills/` holds a skill that is not one of the nine canonical skills and that no canonical adapter aliases
- **THEN** doctor requires no numbered heading, procedure markers, adapters, line cap or checkbox rule for it, and lists it under `adopter_skills` in its JSON output (an empty list when there is none)

#### Scenario: Dangling adapter link

- **WHEN** a `.claude/skills/<x>/SKILL.md` or `.gemini/commands/<x>.toml` adapter links to a path under `.agents/skills/` that is not a regular file (a link naming only a skill means its `SKILL.md`; a link starting `./` or `../` resolves from the adapter's own directory, a bare one from the repository root)
- **THEN** doctor reports a violation naming the adapter and the missing target (`<adapter>: links to missing <target>`), and does not report the link as an alias

#### Scenario: Adapter alias

- **WHEN** an adapter named `<x>` links to an existing `.agents/skills/<y>/SKILL.md` with `<y>` different from `<x>` (an adapter's skill is the one its first `.agents/skills/` link names, and a trailing `.` is not part of the name)
- **THEN** doctor lists `alias: .claude/skills/<x> -> .agents/skills/<y>` (or `alias: .gemini/commands/<x>.toml -> .agents/skills/<y>`) under `skill_aliases` in its JSON output without a violation, and when `<x>` is a canonical skill its canonical checks read `.agents/skills/<y>/SKILL.md` and also `.agents/skills/<x>/SKILL.md` (Codex and Antigravity read `.agents/skills/` directly, so the generic file is checked even when both adapters alias elsewhere), and its adapter must link to `<y>` and say "fully"

#### Scenario: Canonical adapters resolving to different skills

- **WHEN** the Claude and Gemini adapters of a canonical skill resolve to different skills, for example the Claude adapter aliases `<y>` and the Gemini adapter links to the generic `<x>`
- **THEN** doctor applies that canonical skill's checks to each resolved `SKILL.md` and to the generic `.agents/skills/<x>/SKILL.md`, and a canonical adapter that is missing or has no `.agents/skills/` link must link to the generic file as before

### Requirement: Hooks registered outside the project settings

`ateam doctor` SHALL accept ateam's hooks registered outside the project's client settings files only when `ATEAM_HOOK_SCOPE=user` is set, and SHALL report which file satisfied each client's hook check under `hook_sources` in its JSON output (an object keyed by client agent, `{}` when none passed).

#### Scenario: Claude hooks at user scope

- **WHEN** `ATEAM_HOOK_SCOPE=user` is set and `.claude/settings.json` has no ateam hooks, but `.claude/settings.local.json` or `~/.claude/settings.json` (read in that order) carries every required `ateam hook --event <event>` command and `--agent claude`
- **THEN** doctor reports no Claude hook violation and names the file that carried the hooks; Codex reads `~/.codex/hooks.json` and Gemini `~/.gemini/settings.json` the same way

#### Scenario: Partial, malformed or split local or user-scope hooks

- **WHEN** `ATEAM_HOOK_SCOPE=user` is set, the project file lacks the hooks, and no single local or user-scope file is valid JSON carrying every required event and the client's `--agent` (hooks split across files count as missing)
- **THEN** doctor reports the project file's violations and each local or user-scope file's, for example `~/.claude/settings.json: invalid JSON` or `~/.claude/settings.json: missing hook command for event <event>`

#### Scenario: Knob unset

- **WHEN** `ATEAM_HOOK_SCOPE` is unset and `.claude/settings.json` has no ateam hooks
- **THEN** doctor reports `missing hook command for event <event>` for `.claude/settings.json`, as before, whatever the local and user-scope files contain

#### Scenario: Gemini context.fileName

- **WHEN** `.gemini/settings.json` sets its context file (the nested `context.fileName`; the top-level `contextFileName` is not read) to anything other than `AGENTS.md`, or sets none while either the knob is unset or `~/.gemini/settings.json` is missing, invalid or lacks `context.fileName: "AGENTS.md"`
- **THEN** doctor reports `<file>: missing context.fileName AGENTS.md` naming the file whose value was checked (the project file when it sets a value, as Gemini gives project settings precedence; `~/.gemini/settings.json` when the knob is set, the project file sets none, and that file parses), whichever file carried the hooks

#### Scenario: Unknown knob value

- **WHEN** `ATEAM_HOOK_SCOPE` is set to anything other than `user` (compared case-insensitively, surrounding space ignored)
- **THEN** doctor reports `ATEAM_HOOK_SCOPE=<value>: unknown value; set it to user or unset it` and reads only the project files

#### Scenario: Client without user-scope hooks

- **WHEN** `ATEAM_HOOK_SCOPE=user` is set and a client's project hook file lacks the ateam hooks and doctor reads no user-scope hook file for that client (Antigravity's `.agents/hooks.json`)
- **THEN** doctor reports that the client has no user-scope hooks doctor reads (`.agents/hooks.json: ATEAM_HOOK_SCOPE=user, but agy has no user-scope hooks doctor reads`), rather than passing

#### Scenario: Hook commands match exactly under their native event

- **WHEN** a hook file's only command for a required event names a different event (`--event turn-ended` for `turn-end`), sits under a native event key other than the one that maps to that event (a `turn-end` command under `SessionStart`), or carries the client's `--agent` only outside a hook command (a permissions entry `Bash(ateam hook --agent claude:*)` while the hooks say `--agent codex`)
- **THEN** doctor reports `missing hook command for event <event>` or `missing --agent <client> in hook commands` for that file and does not name it under `hook_sources`, with or without `ATEAM_HOOK_SCOPE=user`

### Requirement: Merge check notes an unapproved OpenSpec change

On a code pull request, the merge check SHALL print a note for each OpenSpec change directory the pull request touches whose `proposal.md` at the head lacks a filled `Approved-by:` header, and the note SHALL NOT change the exit status.

#### Scenario: Unapproved change on a code pull request

- **WHEN** a code pull request adds files under `openspec/changes/foo/` and `openspec/changes/foo/proposal.md` at its head has `Approved-by:` with no value
- **THEN** the merge check prints `merge-check: note: OpenSpec change foo has no Approved-by; the spec was not human-reviewed` and its exit status is what it would be without the note

#### Scenario: Approved change

- **WHEN** the touched change's `proposal.md` has `Approved-by: Owner (2026-10-26)`
- **THEN** the merge check prints no note for it

#### Scenario: Archived change and unreadable proposal

- **WHEN** the pull request touches `openspec/changes/archive/2026-10-26-foo/` whose `proposal.md` is missing, or the read of a touched `proposal.md` fails
- **THEN** the merge check prints a note naming the change or the path, and a failed read does not make the check unavailable

### Requirement: Merge check requires an approving review verdict

The merge check SHALL accept the latest review record only when it carries exactly one `Verdict: APPROVE` line outside fenced code blocks, and SHALL ignore fenced code blocks when it identifies a review record and its designated commit. Only a line whose label is exactly `Verdict:` SHALL count as a verdict line; the value after it SHALL match case-insensitively.

#### Scenario: Rejecting record blocks

- **WHEN** the latest review record names the reviewer and one commit and says `Verdict: REQUEST CHANGES`
- **THEN** the merge check reports a blocking finding naming that verdict and exits non-zero

#### Scenario: Missing or repeated verdict blocks

- **WHEN** the latest review record has no unfenced `Verdict:` line, or more than one
- **THEN** the merge check reports a blocking finding naming what it found and exits non-zero

#### Scenario: Later approval supersedes

- **WHEN** a `Verdict: REQUEST CHANGES` record is followed by a record from the same reviewer with `Verdict: APPROVE` naming the head
- **THEN** the merge check accepts the review record

#### Scenario: Fenced text is not a record

- **WHEN** a comment's only `reviewed-by:`, `Reviewed at`, or `Verdict:` line is inside a ``` or ~~~ fence
- **THEN** the merge check does not count that line

#### Scenario: Tool output with a lowercase label is not a verdict

- **WHEN** the latest record carries `Verdict: APPROVE` and, unfenced, a tool's `verdict: detection (...)` line
- **THEN** the merge check accepts the record, and a record whose only verdict line is `verdict: approve` fails as having no `Verdict:` line

### Requirement: Opt-in design track

A non-trivial change SHALL declare the `quick` or `design` track at Clarify. `ateam state spec-check` SHALL warn, without failing, when a change's `design.md` exceeds 120 lines. `ateam init` SHALL write the `design` canonical skill with its Claude and Gemini adapters, and `ateam doctor --check` SHALL fail when the canonical `design` skill is missing. `ateam init` SHALL ship Clarify and design guidance in which approving a proposal accepts the recommended option of each decision.

#### Scenario: Design over the length limit

- **WHEN** a change's `design.md` has 121 or more lines
- **THEN** `ateam state spec-check` prints a warning naming `openspec/changes/<id>/design.md`, its line count, and the limit of 120, and still exits 0; at 120 lines, or with no `design.md`, it prints no such warning

#### Scenario: Design skill parity

- **WHEN** `ateam init` runs on an empty directory
- **THEN** it writes `.agents/skills/design/SKILL.md`, `.claude/skills/design/SKILL.md`, and `.gemini/commands/design.toml`
- **AND** `ateam doctor --check` fails once `.agents/skills/design/SKILL.md` is removed

#### Scenario: Init ships the design rules

- **WHEN** `ateam init` runs where no `openspec/config.yaml` exists
- **THEN** it writes `schema: spec-driven` and a `rules: design:` block identical to ateam's own `openspec/config.yaml`, so `openspec instructions design` lists them
- **AND** an existing `openspec/config.yaml` stays byte-for-byte unchanged

#### Scenario: Init ships approval of the recommended options

- **WHEN** `ateam init` runs on an empty directory
- **THEN** the written `.agents/protocol.md`, `.agents/skills/design/SKILL.md` and `openspec/config.yaml` each say that every open question names a recommended option and that a proposal's decisions section opens with "Approving accepts the recommended option of each decision unless you name another."
- **AND** the protocol says a different pick is written into the document and approved at its new digest

### Requirement: Default-branch handoff freshness follows the remote tip

For any session other than its holder's, a handoff in a default-branch slot SHALL be stale when its checkpoint differs from the default branch's remote-tracking tip already on disk, unless the checkpoint is the local HEAD and the local branch is ahead of that tip. A deliberate handoff written with no resolvable session id SHALL warn, and a slot refusal SHALL name the holder's writer-lease state when it is known.

#### Scenario: Checkpoint behind origin does not hold the slot

- **WHEN** `claude@main` holds a handoff at checkpoint `A`, local `main` is at `A`, and `origin/main` is at a later commit `B`
- **THEN** the handoff is stale with reason `origin/main moved from A -> B` and a new handoff from another session is written

#### Scenario: Unpushed local main keeps its handoff fresh

- **WHEN** the handoff's checkpoint is local `main`'s HEAD and local `main` is ahead of `origin/main`
- **THEN** the handoff is fresh and still refuses another session's write

#### Scenario: Holder's own session keeps its handoff across compaction

- **WHEN** the holder's session compacts or starts again with local `main` unpulled and `origin/main` ahead of the checkpoint
- **THEN** the handoff keeps its five fields and is shown at session start, while another session can still replace it

#### Scenario: Handoff without a session id warns

- **WHEN** a deliberate handoff is written and no session id resolves
- **THEN** the writer is told the handoff will hold its slot against every session

#### Scenario: Refusal names the holder's writer lease

- **WHEN** a handoff is refused because another session's fresh handoff holds the slot and the writer lease belongs to that session
- **THEN** the refusal says whether that lease is live, with its pid, or exited; it says nothing about a lease it cannot attribute

#### Scenario: An Antigravity tool shell supplies its session id

- **WHEN** a deliberate handoff is written from a shell whose environment sets `ANTIGRAVITY_CONVERSATION_ID` and no `ATEAM_SESSION_ID`, `CLAUDE_SESSION_ID`, `CLAUDE_CODE_SESSION_ID`, `CODEX_SESSION_ID` or `GEMINI_SESSION_ID`
- **THEN** the handoff records that value as its session id and no `without a session id` warning is printed
- **AND** when `ATEAM_SESSION_ID` is also set, its value is the session id

### Requirement: Read another agent's handoff without changing ownership

Pickup SHALL show an attributed, bounded goal preview for every other handoff slot it lists, and `ateam state read-handoff <agent>@<branch>` and `ateam_state(action="read_handoff", slot=...)` SHALL print one named slot's five fields without writing `.ateam/state.json`, touching the writer lease, changing the caller's agent or session, or posting to a forge.

#### Scenario: Pickup previews another agent's goal

- **WHEN** pickup runs as `codex` on `main` and the cache holds a live `claude@main` handoff
- **THEN** pickup prints `Last Handoff: none for codex@main` and `other handoffs: claude@main (<age>[, PR #<n>]): <goal>`, the goal clipped to 104 bytes on a word boundary with `…`

#### Scenario: Reading a named slot is read-only

- **WHEN** a Codex session runs `ateam state read-handoff claude@main` or `ateam_state(action="read_handoff", slot="claude@main")`
- **THEN** it prints the slot's five-field prompt, looking in the current checkout's cache and then linked worktrees' caches
- **AND** the cache bytes, the writer lease, and the caller's resolved agent and session are unchanged, and no forge call is made

#### Scenario: Stale and missing slots

- **WHEN** the named slot is stale under the handoff staleness rules
- **THEN** its fields are printed under `STALE — <reasons>` and the command exits 0
- **AND WHEN** no cache holds the named slot, the command exits 1 (MCP tool error) and lists the slot keys that exist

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

### Requirement: Build provenance names the binary the hooks run

`ateam version`, `ateam doctor`, and the session-start hook SHALL label a binary installed with `go install <module>@<tag>` by its tag, never `unknown`. Doctor SHALL report the `PATH` binary the hooks run as `hook_binary` beside `disk_build`. In the ateam checkout, every stale-binary warning SHALL name the binary's path and the commands that replace it. Pickup SHALL report how many commits local `main` trails `origin/main`.

#### Scenario: Module install reads as its tag

- **WHEN** the binary carries main-module version `v0.3.3` and no stamped commit or `vcs.revision`
- **THEN** `ateam version` prints `ateam v0.3.3 (module)`, and the session-start hook in the ateam checkout names `v0.3.3` instead of saying the binary has no build provenance

#### Scenario: Hook binary differs from the checkout build

- **WHEN** doctor runs in the ateam checkout and the `ateam` on `PATH` reports a different build from `./bin/ateam`
- **THEN** `hook_binary` carries the `PATH` binary's path, version, and build, and a warning names both binaries and how to replace the `PATH` one

#### Scenario: Hook binary matches

- **WHEN** the `PATH` `ateam` and `./bin/ateam` report the same build
- **THEN** doctor emits no hook-binary warning

#### Scenario: Local main behind origin

- **WHEN** local `main` trails `origin/main` by 2 commits
- **THEN** pickup's `main` worktree line and the `[ateam]` summary show `behind=2`, and neither shows `behind` when the two are even

### Requirement: Merge check runs on pull-request state events

`Merge check` SHALL run in its own workflow (`.github/workflows/merge-check.yml` and its Gitea twin), separate from `CI`, on the pull-request events that change its inputs, and SHALL be a required context of its own beside `Required` and `Gate files`. `Required` SHALL need only `Verify`. While a code pull request awaits its review, the job SHALL be skipped under a name that is not a required context, decided by a probe job built from the base.

#### Scenario: The reviewer's description edit re-runs the merge check

- **WHEN** a ready code pull request's head carries a review record comment and the reviewer then edits the description to add `reviewed-by:`
- **THEN** the `edited` event runs `Merge check` against the head with no manual rerun, and it passes

#### Scenario: An open flake issue does not fail Required

- **WHEN** an issue labelled `class:flake` is open and a pull request that does not close it gets a green `Verify`
- **THEN** `Required` passes and `Merge check` fails, naming the open issue

#### Scenario: Pinned merge-check workflow

- **WHEN** `.github/workflows/merge-check.yml` is evaluated against the merge-gate contract
- **THEN** it triggers only on `pull_request` (`opened`, `synchronize`, `reopened`, `ready_for_review`, `edited`), runs one queued run per pull request (`concurrency.group` per pull request number, `cancel-in-progress: false`, so no cancelled `Merge check` sits beside a pass at one head), has the two jobs `awaiting` and `merge-check` on `ubuntu-24.04` with only `contents: read`, `issues: read`, and `pull-requests: read` (plus `checks: read` on GitHub's `awaiting`), each built from the base commit; `awaiting` is named `Merge check probe`, skips drafts, and publishes `ateam review gate --awaiting "$PR_NUMBER"`'s `awaiting=` answer as its output; `merge-check` needs it and runs `scripts/merge-check.sh "$PR_NUMBER"` with `ATEAM_REQUIRED_CHECKS: Required,Merge check,Gate files`, under `if: ${{ always() && !github.event.pull_request.draft && needs.awaiting.outputs.awaiting != 'true' }}` and a `name:` expression that yields `Merge check (draft, skipped)` on a draft, `Merge check (awaiting review record, skipped)` while awaiting, and `Merge check` otherwise, though GitHub shows a skipped job's raw expression instead

#### Scenario: A draft pull request carries no Merge check

- **WHEN** a draft pull request is opened, pushed, or edited
- **THEN** the merge-check job is skipped under a name that is not a required context, as for `Verify` on a draft

#### Scenario: A ready pull request awaiting its review record carries no failed Merge check

- **WHEN** a ready code pull request is opened, marked ready, pushed, or edited, its description has no `reviewed-by:` line, and no successful `Merge check` stands at its head, whether or not a review record comment exists at that head or an earlier one
- **THEN** the merge-check job is skipped under a name other than `Merge check` (on GitHub, the raw `name:` expression, because GitHub does not evaluate a skipped job's `name:`), no failed `Merge check` is posted, and the absent required context keeps the pull request from merging

#### Scenario: The probe reads the forge and fails closed

- **WHEN** the `awaiting` job runs `ateam review gate --awaiting` for a ready pull request
- **THEN** it answers `awaiting=true` only for a code pull request with no `reviewed-by:` line and no successful `Merge check` at its head (GitHub check run, Gitea commit status, matched by exact name), reading the forge when it runs so a rerun sees the current state; a documents-only pull request, one with a line, or one with a standing pass at its head is judged in full, and a failed probe leaves no answer, so `Merge check` runs in full

#### Scenario: Removing the line after an approval fails instead of keeping the pass

- **WHEN** a passing `Merge check` stands at a head and the `reviewed-by:` line is then removed from the description without a push
- **THEN** the `edited` event runs `Merge check` in full, because a successful `Merge check` stands at the head, and it fails on the missing line

#### Scenario: A documents-only pull request is judged without a review

- **WHEN** a ready pull request changes only documents and has no `reviewed-by:` line and no review record
- **THEN** `Merge check` runs in full and passes its review check, as `ateam review gate` passes a documents-only pull request

#### Scenario: A rejection after an approval at the same head is delivered by a rerun

- **WHEN** a passing `Merge check` follows an approving record and description line, and a later record at the same head carries `Verdict: REQUEST CHANGES`
- **THEN** the reviewer reruns the whole latest merge-check run for that head (not `--failed`) and observes it failing on the rejecting record, or reports that it lacked permission to rerun

### Requirement: Handoff releases only the caller's writer lease

`ateam state handoff` and `ateam_state(action="handoff")` SHALL remove `.ateam/writer.json` only when the lease is live and names the caller by session ID or, without one, by terminal (the herdr pane rule) or a client/own PID recorded in this host and PID namespace. The ownership decision, the save, and the removal SHALL run under the state lock that every lease write holds. Any other lease SHALL stay byte-identical and SHALL remain the cached writer.

#### Scenario: Another session's live lease survives a handoff

- **WHEN** `writer.json` holds a live lease for session A (any agent) and session B saves a handoff through the CLI or MCP
- **THEN** the handoff is saved, `writer.json` is byte-identical, and the cached writer equals it

#### Scenario: The caller's own lease is released

- **WHEN** `writer.json` holds a live lease for the caller's session and the handoff succeeds
- **THEN** `writer.json` is removed and the cached writer is empty

#### Scenario: A refused handoff releases nothing

- **WHEN** the handoff is refused because another session's fresh handoff holds the slot
- **THEN** neither `.ateam/state.json` nor `writer.json` changes

#### Scenario: A lease written during the handoff survives

- **WHEN** a lease write starts after the handoff has decided ownership and before it would remove the lease
- **THEN** the write waits for the state lock, and the replacement lease exists after the handoff returns

#### Scenario: A failed release is reported

- **WHEN** the handoff is saved but `writer.json` cannot be removed
- **THEN** the CLI exits 1 and MCP returns an error, each saying that the handoff was saved and the writer lease was not released

#### Scenario: The caller's hc terminal releases its lease

- **WHEN** no caller session id resolves, the caller is not in a herdr pane, and `writer.json` holds a live lease that records no `herdr_pane_id` and whose `hc_terminal_id` equals the caller's `HC_TERMINAL_ID`
- **THEN** the handoff removes `writer.json`

#### Scenario: The caller's herdr pane releases its lease

- **WHEN** no caller session id resolves, `HERDR_ENV=1`, and `writer.json` holds a live lease whose `herdr_pane_id` equals the caller's `HERDR_PANE_ID`
- **THEN** the handoff removes `writer.json`

#### Scenario: A PID from another host or PID namespace proves nothing

- **WHEN** no caller session ID resolves, no terminal identity matches under the existing herdr-pane rule, and a fresh lease's PID equals the caller's client/own PID, but its host or PID namespace differs or its host is absent
- **THEN** the handoff keeps `writer.json` byte-identical and the lease remains the cached writer, as `ateam state writer` reports it `unknown`

### Requirement: Optional external task lease display
When `.ateam/task-lease.json` or the path in `ATEAM_TASK_LEASE_FILE` exists, pickup and session-start SHALL print one line naming its issue, holder, expiry, and source. ateam SHALL NOT write, refresh, or clear the file, and the file SHALL NOT affect the writer lease, the handoff slot, or prune. A missing file SHALL change no output. A malformed file SHALL produce one warning and SHALL NOT fail pickup or the hook.

#### Scenario: Fresh and expired lease
- **WHEN** the file is valid
- **THEN** pickup prints `Task lease: issue #<n> holder=<holder> expires=<rfc3339> (source <source>)`
- **AND** the line ends with `expired` only when `expires_at` is past

#### Scenario: Path override
- **WHEN** `ATEAM_TASK_LEASE_FILE` holds an absolute or root-relative path
- **THEN** pickup reads that path instead of `.ateam/task-lease.json`

#### Scenario: No lease file
- **WHEN** the file does not exist
- **THEN** pickup output is byte-for-byte what it would be without this feature

#### Scenario: Malformed lease file
- **WHEN** the file is not a regular file, is oversized, is not valid JSON, lacks a required field, carries a control character in a value, or has an unparsable `expires_at`
- **THEN** pickup prints one `WARNING: task lease file unreadable (<reason>)` line whose reason does not echo file content
- **AND** pickup exits as it would without the file

#### Scenario: Lease values cannot gate the writer lease
- **WHEN** a valid file's `holder` is the text of the different-writer warning
- **THEN** session-start still writes the writer lease

### Requirement: Task lease token in handoff Addresses
When the current handoff's `Addresses` carries `aip-lease:<id>`, with a case-insensitive prefix, and a valid task lease file is present, pickup SHALL print `handoff lease <id> is not the current task lease <id2>` when the IDs differ exactly. It SHALL print nothing on a match or when either side is absent, and SHALL make no network call.

#### Scenario: Token mismatch
- **WHEN** the handoff names `AIP-LEASE:abc` and the file's `id` is `def`
- **THEN** pickup prints one mismatch line naming both IDs

#### Scenario: Token match
- **WHEN** the handoff's token equals the file's `id`
- **THEN** pickup prints no mismatch line

### Requirement: Machine-readable writer state
`ateam state writer --json` SHALL print one object with `state` (`none`, `live`, `stale`, or `unknown`), a fixed-text `reason`, and any stored writer fields, and SHALL exit 0 for every state. The first scenario below that matches a lease, in the order written, SHALL decide `state`. A PID check SHALL count only when the lease's non-empty `host` and its `pid_ns` equal the caller's. The result is advisory and SHALL NOT claim or change ownership.

#### Scenario: No lease
- **WHEN** no writer lease exists
- **THEN** `state` is `none`

#### Scenario: Unreadable lease
- **WHEN** the lease file cannot be parsed
- **THEN** `state` is `unknown`

#### Scenario: Incomplete lease
- **WHEN** the lease has no agent or no `last_seen`
- **THEN** `state` is `unknown` at any age

#### Scenario: Writer elsewhere within the TTL
- **WHEN** a lease within the writer lease TTL names another host, another PID namespace, or no host
- **THEN** `state` is `unknown` whatever the PID's status here

#### Scenario: Writer elsewhere past the TTL
- **WHEN** a lease past the writer lease TTL names another host, another PID namespace, or no host
- **THEN** `state` is `stale`

#### Scenario: No PID recorded
- **WHEN** a lease from this host and PID namespace has no PID
- **THEN** `state` is `unknown` at any age

#### Scenario: Exited writer
- **WHEN** a lease from this host and PID namespace names an exited PID
- **THEN** `state` is `stale`

#### Scenario: Long turn
- **WHEN** a lease from this host and PID namespace is past the TTL and its PID is alive
- **THEN** `state` is `unknown`

#### Scenario: Live writer
- **WHEN** a lease from this host and PID namespace is within the TTL and its PID is alive, whichever session holds it, including the caller or none
- **THEN** `state` is `live`

### Requirement: Machine-readable version and capabilities
`ateam version --json` SHALL print the version, the commit, and a `capabilities` list naming `state-writer-json` and `task-lease-file`. `ateam version` without the flag SHALL print its existing text.

#### Scenario: Capability list
- **WHEN** a client runs `ateam version --json`
- **THEN** the output parses as JSON and `capabilities` contains `state-writer-json`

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

### Requirement: Review record in the forge cache and pickup
`ateam state sync` SHALL fetch the comments of open pull requests whose head branch has a local worktree, inside the existing comment budget, and keep the newest review record's sha, verdict, agent, model and effort on the PR card. Pickup and session-start SHALL print that record on the worktree's line from the cache alone, with no network call.

#### Scenario: Record line
- **WHEN** the cache holds a record for the worktree's PR
- **THEN** the worktree line ends with `review record at <sha>, <verdict>, <agent> (<model>, <effort>)`

#### Scenario: Record present
- **WHEN** the cache holds a record whose sha equals the worktree head
- **THEN** the worktree line ends with the record and no `stale`

#### Scenario: Record stale
- **WHEN** the worktree head is not the record's sha
- **THEN** the worktree line ends with the record and `stale`

#### Scenario: No record or budget exhausted
- **WHEN** the PR has no record comment, or the comment fetch exceeded the budget
- **THEN** the worktree line is byte-for-byte today's and sync does not fail

#### Scenario: Model or effort the policy does not list
- **WHEN** the record's model is not in the checkout's `.agents/review-policy.json` `model_tiers` for its agent, or its effort is not in that agent's `effort_bands`
- **THEN** the cache and the worktree line carry `unlisted` in its place, and a listed value is carried in the policy's spelling

### Requirement: Informational commit statuses on the PR head
`ateam state sync`, per open pull request with a local worktree, a posting handoff, for its branch's open pull request, and `ateam review notify`, for the commit its record names, SHALL set ateam's informational commit statuses with the write token, never from a hook and never as a required check. A status SHALL be posted only when it differs from the latest with its context on that sha. A failed write SHALL NOT change an exit code.

#### Scenario: Proposal approved or awaiting approval
- **WHEN** the PR touches an OpenSpec change whose `proposal.md` at the head has `Approved-by:` filled and no open `OPEN-Q` hold
- **THEN** `ateam/proposal` is `success` naming the approver without the digest token
- **AND** with `Approved-by:` empty or the hold open it is `pending` `awaiting owner approval (OPEN-Q)`

#### Scenario: Stale approval at the head
- **WHEN** a touched change's `Approved-by:` digest does not match its `proposal.md` and `design.md` at the PR head
- **THEN** `ateam/proposal` is `pending` `approval stale: <id>`

#### Scenario: No change touched
- **WHEN** the PR touches no directory under `openspec/changes/`
- **THEN** no `ateam/proposal` status is posted

#### Scenario: Handoff fresh or stale
- **WHEN** the newest handoff on the branch has a checkpoint equal to the PR head and a clean tree
- **THEN** `ateam/handoff` is `success`
- **AND** when the checkpoint differs from the head or the tree was dirty it is `pending`, and with no handoff nothing is posted

#### Scenario: Review record
- **WHEN** the newest review record names the PR head
- **THEN** `ateam/review-record` is `success` for `APPROVE`, `failure` for `REQUEST CHANGES`, and `pending` for any other verdict
- **AND** when the record names another sha it is `pending`, and with no record nothing is posted

#### Scenario: Only documents or main merges after the record
- **WHEN** on GitHub every commit after the record's sha is a non-merge commit changing documents only, or a merge of `main` touching none of the PR's code files, as `task merge:check` allows
- **THEN** `ateam/review-record` on the head carries the record's verdict state and names the record's sha
- **AND** a code commit, a merge touching a PR code file, a commit missing from the checkout, or any later commit on Gitea leaves it `pending` behind head

#### Scenario: Reviewer notify
- **WHEN** a reviewer runs `ateam review notify --record <file>` with commit statuses enabled
- **THEN** `ateam/review-record` is set on the record's sha as if that sha were the head, and no other context is written
- **AND** `--decline` writes no status, and a failed write prints one warning while the notify message is still delivered

#### Scenario: Unchanged status
- **WHEN** a context's state and description equal the latest status with that context on the head sha
- **THEN** that context is not posted again

#### Scenario: Write failure
- **WHEN** a status write fails
- **THEN** handoff and sync print one warning and exit as they would without statuses
- **AND** `ateam doctor` warns from the cache that the last commit status write failed, prints no token, and `--check` still passes on that warning alone

#### Scenario: Disabled
- **WHEN** `ATEAM_COMMIT_STATUSES=0` or `commit_statuses: false` is set, or a handoff runs with `--no-post` or `post: false`
- **THEN** no commit status is read or written

### Requirement: Read-only review session writes no writer lease
When `ATEAM_ROLE=review` is set in its environment, `ateam hook` SHALL NOT write or refresh the writer lease on `session-start`, `before-prompt`, or `turn-end`, and SHALL otherwise behave as for any session. Any other value, or no value, SHALL leave lease behavior unchanged.

#### Scenario: Reviewer in a writer's checkout
- **WHEN** a checkout holds another session's writer lease and a session with `ATEAM_ROLE=review` runs session-start, before-prompt, and turn-end there
- **THEN** the lease file is byte-for-byte unchanged

#### Scenario: Role unset or another value
- **WHEN** `ATEAM_ROLE` is unset or is any value other than `review`
- **THEN** the three events write the lease as before

### Requirement: Committed team settings file
`ateam` SHALL read optional team settings (`merge_method`, `default_branch`, `commit_statuses`, `forges`, `ateam_version`, `ateam_command`, `queue`) from the committed, non-gate, strictly decoded version-1 file `.agents/ateam.json`. A missing file SHALL change no behaviour and no `ateam init` output. The file SHALL NOT accept keys that can weaken a merge gate.

#### Scenario: Missing file
- **WHEN** `.agents/ateam.json` does not exist
- **THEN** `ateam init` writes the same bytes as before and does not create the file
- **AND** `ateam doctor` reports nothing about it

#### Scenario: Absent keys take defaults
- **WHEN** the file omits a key
- **THEN** `merge_method` is `squash`, `commit_statuses` is `true`, and `default_branch` and `forges` behave as if no file existed

#### Scenario: Invalid file
- **WHEN** the file has an unknown key, a version other than 1, an out-of-range value, or trailing data
- **THEN** `ateam doctor --check` fails and names the file and the error
- **AND** `ateam init` returns the error
- **AND** hooks proceed with defaults

#### Scenario: Merge method renders the Close text
- **WHEN** `merge_method` is `merge` or `rebase` and `review_record` is not `aip`
- **THEN** the generated Close rule and protocol Close step name `gh pr merge --merge --auto` or `gh pr merge --rebase --auto`, and the matching Gitea `do` value `merge` or `rebase`
- **AND** `ateam doctor` warns when `.agents/protocol.md` does not name the configured method

#### Scenario: Configured default branch
- **WHEN** `default_branch` is set
- **THEN** only that branch counts as the default branch for worktree labels, prune, handoff freshness, and ahead/behind counts
- **AND** when it is unset, `main` and `master` both count as the default branch, as today

#### Scenario: Commit statuses precedence
- **WHEN** `ATEAM_COMMIT_STATUSES` is `0` or `1`
- **THEN** it overrides `commit_statuses` on that machine
- **AND** otherwise `commit_statuses: false` disables commit statuses, and an absent key leaves them enabled

#### Scenario: Committed forge list
- **WHEN** `forges` is set
- **THEN** it replaces auto-detection and any forge list edited locally
- **AND** the board's forge settings API refuses edits with a message that names the file
- **AND** an empty list is an error that says to omit the key to auto-detect
- **AND** when it is unset, forge detection and board edits behave as before
- **AND** once it is removed, or the file is deleted or invalid, the next refresh restores the board-edited list it replaced, else detects the forge again

#### Scenario: Configured ateam command
- **WHEN** `ateam_command` is set
- **THEN** it is one word of letters, digits, `_`, `.`, `/` and `-`, not starting with `-`, and the notify commands handed to a reviewer use it
- **AND** a value with a blank, a quote or `$` is an invalid file
- **AND** when it is unset, those commands say `ateam`

### Requirement: Doctor checks a declared ateam pin

Outside the ateam checkout, when `ateam_version` in `.agents/ateam.json` or the deprecated `.agents/ateam-version` declares a pin, `ateam doctor` SHALL report it, preferring the key. It SHALL add a violation when the running binary's release, or the release of the binary the Claude hook command resolves to, differs from it by exact string. It SHALL also add a violation when the pin is not one `v<major>.<minor>.<patch>` release. Without a pin, doctor's output SHALL be unchanged.

#### Scenario: Dev build against a release pin

- **WHEN** `.agents/ateam-version` holds `v0.3.9` and the hook command resolves to a binary reporting `v0.3.9-8-gbd6941f`
- **THEN** doctor reports a violation naming the hook binary's path, its version, and the pin, and exits non-zero

#### Scenario: Both binaries at the pin

- **WHEN** the pin is `v0.3.9` and both the running binary and the hook binary report `v0.3.9`
- **THEN** doctor adds no pin violation

#### Scenario: No hook binary on a CI runner

- **WHEN** the pin is `v0.3.9`, the running binary reports `v0.3.9`, and no hook binary resolves
- **THEN** doctor reports `hook_binary` as absent and adds no pin violation

#### Scenario: No pin declared

- **WHEN** neither `ateam_version` nor `.agents/ateam-version` exists
- **THEN** doctor's output carries no pin field and no pin finding

#### Scenario: Key and file disagree

- **WHEN** `ateam_version` is `v0.4.0` and `.agents/ateam-version` holds `v0.3.9`
- **THEN** doctor checks against `v0.4.0` and warns that the key wins over the file

### Requirement: Doctor reports Codex project hook trust
When `.codex/hooks.json` satisfies doctor's Codex hook check, `ateam doctor` SHALL read the Codex config (`$CODEX_HOME/config.toml`, else `~/.codex/config.toml`) and report `codex_hook_trust` in its JSON output as `trusted`, `untrusted`, or `not checked: <reason>`. It SHALL add a warning, never a violation, when any required Codex hook event lacks a `hooks.state` entry keyed by this checkout's absolute `.codex/hooks.json` path or, in a linked worktree, by its main checkout's.

#### Scenario: Checkout's hooks trusted
- **WHEN** the Codex config has a `hooks.state` key `<checkout>/.codex/hooks.json:<event>:…` for each of `session_start`, `user_prompt_submit`, `pre_compact`, and `stop`
- **THEN** doctor reports `codex_hook_trust: trusted` and adds no Codex trust warning

#### Scenario: Linked worktree of a trusted checkout
- **WHEN** doctor runs in a linked worktree and the Codex config has those keys under the main checkout's `.codex/hooks.json` path, the parent of the worktree's git common directory, and none under the worktree's own
- **THEN** doctor reports `codex_hook_trust: trusted` and adds no Codex trust warning

#### Scenario: Checkout's hooks not trusted
- **WHEN** one or more of those events has no key for this checkout's path nor, in a linked worktree, for its main checkout's path, including when only an unrelated checkout's path is trusted
- **THEN** doctor reports `codex_hook_trust: untrusted` and adds one warning naming the missing events and this checkout's path, telling the user to run `codex` here and approve the project hooks, and `--check` still passes on that warning alone

#### Scenario: Trust not checkable
- **WHEN** the Codex config is missing or is not valid TOML, or the Codex hooks were satisfied by `~/.codex/hooks.json` or failed doctor's hook check
- **THEN** doctor reports `codex_hook_trust: not checked: <reason>` and adds no Codex trust warning

### Requirement: Bounded board reads

`ateam_state` `board` and `ateam state board` SHALL accept an optional `scope` (`open`, `done`, `all`), `limit` and `after` cursor, return cards ordered by number descending then ID, and report per-column `counts` over all cards, the matching `total`, `next_after` and `complete`, alongside the existing sync and fallback fields. Invalid arguments SHALL fail the call.

#### Scenario: Paging traverses each card once

- **WHEN** a client pages a mixed open/done board with any `scope` and `limit`, following `next_after` until `complete` is true, while card columns change between pages
- **THEN** the concatenated pages contain every card that matches `scope` throughout the traversal exactly once, in order, and no card twice

#### Scenario: Omitted history stays visible

- **WHEN** a response's `scope` excludes `done` cards
- **THEN** `counts.done` reports how many there are, and `scope: "done"` returns them

#### Scenario: Invalid arguments fail

- **WHEN** `scope` is not one of `open`, `done`, `all`, `limit` is negative, or `after` does not parse
- **THEN** the call fails and names the argument, returning no cards

### Requirement: Task-scoped instruction reads

Canonical skills, role contracts and their `ateam init` templates SHALL name the protocol sections their workflow needs instead of requiring a full read of `.agents/protocol.md`, and every section they name SHALL exist in the shipped protocol template.

#### Scenario: Pointers resolve

- **WHEN** a shipped skill or contract template names a protocol section `§ n`
- **THEN** the shipped protocol template has a `## n.` heading

#### Scenario: No unconditional full read

- **WHEN** an agent starts a pickup, handoff, preflight, design or review workflow
- **THEN** its skill and contract direct it to named sections, not to the whole protocol

#### Scenario: A protocol without the numbered sections

- **WHEN** a skill or contract tells the agent to read numbered protocol sections
- **THEN** it also says `If your protocol has no such numbered sections, read all of it.`, so an adopter's own protocol is read whole rather than not at all

### Requirement: Approve an OpenSpec change from the board

`ateam serve` SHALL accept `POST /api/openspec/approve` with a change, its branch (a valid git branch name) and the approval digest the board showed. It SHALL read the files at the branch head commit, refuse a digest that differs from theirs, and write the owner approval edit in one forge commit refused when `proposal.md`, `design.md` or `tasks.md` changed after that read, never to a local worktree or the default branch. The approver is the write token's login.

#### Scenario: Approve a change holding on OPEN-Q

- **WHEN** the owner approves a change whose `tasks.md` holds `Hold: OPEN-Q proposal awaits owner approval`
- **THEN** the branch gains the bound `Approved-by:` header for the read `proposal.md` and `design.md` and the hold is removed in the same commit

#### Scenario: Stale or unheld change

- **WHEN** `proposal.md`, `design.md` or `tasks.md` changed on the branch after it was read, or the change has no approval hold, or the branch is the default branch
- **THEN** the endpoint returns 409 for the stale file and 400 otherwise, and writes nothing

#### Scenario: Shown text differs from the branch head

- **WHEN** the request's digest differs from the digest of `proposal.md` and `design.md` read at the branch head, as when the worktree holds an unpushed edit or the branch moved since the worktree pulled
- **THEN** the endpoint returns 409 telling the owner to push or pull, refresh, then approve again, and writes nothing
- **AND** a request with no digest gets 400 before any forge call

#### Scenario: Branch that is not a git branch name

- **WHEN** the branch is `@` or `HEAD`, starts with `-`, holds `..`, `@{`, a space, a control character or any of `~ ^ : ? * [ \ #`, or has a slash-separated part that is empty, starts with `.`, or ends with `.` or `.lock`
- **THEN** the endpoint returns 400 before any forge call and writes nothing

#### Scenario: Approval does not hold the board lock across forge calls

- **WHEN** an approval is waiting on the forge
- **THEN** other board reads and writes are served without waiting for it, and the approval's forge write is still refused with 409 when a file it read changed meanwhile

### Requirement: Proposal decisions section and spec text length

`ateam state spec-check` SHALL fail when an open change has a `design.md` and its `proposal.md` lacks a `## Decisions you are making by approving` section holding a bullet, and SHALL warn, without failing, when the change has no `design.md`. It SHALL fail on a delta Requirement body over 500 characters, measured as OpenSpec measures it, and SHALL warn on a bullet with fewer than 5 words outside code spans and numbers and on a scenario step over 60 words.

#### Scenario: Missing decisions section on the design track

- **WHEN** an open change has `design.md` and its `proposal.md` has no `## Decisions you are making by approving` section, or the section has no bullet
- **THEN** `ateam state spec-check` names the change's `proposal.md` and the heading to add, and exits 1

#### Scenario: Missing decisions section on the quick track

- **WHEN** an open change has no `design.md` and its `proposal.md` has no decisions section
- **THEN** `ateam state spec-check` prints a warning naming the change's `proposal.md` and still exits 0

#### Scenario: Decision bullet without plain words

- **WHEN** a decisions bullet reads ``- `MaxQueue` = 64``
- **THEN** `ateam state spec-check` warns that the bullet needs plain words and still exits 0
- **AND** a bullet with 5 or more words outside code spans and numbers draws no warning

#### Scenario: Long delta Requirement or scenario step

- **WHEN** an ADDED or MODIFIED Requirement body in an open change is 501 characters
- **THEN** `ateam state spec-check` names the spec file, the Requirement and its length, and exits 1
- **AND** a 61-word scenario step draws a warning naming the spec file, Requirement and scenario, and the run still exits 0
- **AND** at 500 characters and 60 words, or in a REMOVED section, it reports nothing
- **AND** a fenced code block, or a `**Name**:` metadata line beside other body text, does not count toward the 500, and a heading inside a fence neither ends the body nor starts a Requirement

### Requirement: Design-track trigger paths

When a repository declares `design_paths` globs, `ateam state spec-check` SHALL compare the changed paths against a base and fail when a changed path matches a glob and the diff adds or modifies no `design.md` under `openspec/changes/`. With no resolvable base, it SHALL print that the check did not run.

#### Scenario: Trigger path without a design

- **WHEN** the diff against the base touches a path matching a `design_paths` glob and no `openspec/changes/**/design.md`
- **THEN** spec-check exits non-zero, naming the path and the glob

#### Scenario: Trigger path with a design

- **WHEN** the same diff also adds or modifies a `design.md` under `openspec/changes/`
- **THEN** the design-paths check passes

#### Scenario: No base

- **WHEN** no `--base` is given and no default-branch merge base resolves
- **THEN** spec-check prints `design paths: not checked` and the check does not fail

### Requirement: Whole-repository review marker

`ateam review whole --at <sha>` SHALL record a whole-repository review as an annotated `review/whole/<date>-<short sha>` tag at a default-branch commit and push it to `origin` unless `--no-push` is given. `ateam state pickup` SHALL print `since-review=` with the first-parent commits and diff lines from the newest such tag to the default branch's remote tip, `never` without one, or `unknown` when git cannot list that history, and SHALL never fail on it.

#### Scenario: No review recorded

- **WHEN** a repository has no `review/whole/` tag
- **THEN** the pickup line shows `since-review=never` and pickup exits 0
- **AND** when `git rev-list` fails on the remote tip, the pickup line shows `since-review=unknown`, never `never`

#### Scenario: Commits and lines since the newest review

- **WHEN** a `review/whole/` tag points at a default-branch commit and two first-parent commits adding 3 lines and deleting 1 follow it on the remote tip
- **THEN** the pickup line shows `since-review=2 commits, +3/-1 lines` with the tag's date
- **AND** with two tags, the counts start from the one latest in first-parent history

#### Scenario: Recording a review

- **WHEN** `ateam review whole --at <sha> --no-push` runs on a default-branch commit
- **THEN** it creates the annotated tag at `<sha>` and leaves `origin` unchanged
- **AND** a commit not on the default branch is refused with a non-zero exit and no tag

### Requirement: Shared computed next issue

`ateam state next` SHALL name the first issue in the earliest open milestone's `Order:` line that is open, has no open `Depends on:` issue, carries neither `status:needs-decision` nor `status:blocked`, and is not claimed by an open PR, printing why each earlier issue was skipped. It SHALL name nothing, with a reason, when that milestone, a milestone it waits on, or the dependencies cannot be determined, and never an issue no `Order:` line places. Pickup SHALL show `next=` from the cache.

#### Scenario: Claimed and dependent issues are skipped

- **WHEN** the earliest milestone's description reads `Order: #1 -> #2 -> #3`, an open PR body says `Closes #1`, and #2 has a comment `Depends on: #1`
- **THEN** `ateam state next` names #3, with #1 skipped as claimed and #2 skipped as waiting on #1

#### Scenario: Claims by URL, by repository, and on an epic-labelled PR

- **WHEN** the earliest milestone's description reads `Order: #1 -> #2 -> #3 -> #4`, one open PR labelled `type:epic` says `Closes #1`, another says `Closes https://github.com/o/r/issues/2` from repository `o/r`, and a third says `Fixes other/repo#3`
- **THEN** #1 and #2 are skipped as claimed, since a URL claims only when its host and `<owner>/<repo>` are the PR's own and `<owner>/<repo>#n` only on the PR's own host, #3 is named, and no PR is listed as an unplaced issue whatever its labels

#### Scenario: Milestone order follows After lines

- **WHEN** milestone B's description reads `After: A` and A has an open issue in its `Order:` line
- **THEN** the next issue comes from A, and none comes from B while A has an open ordered issue

#### Scenario: The order cannot be determined

- **WHEN** two open milestones with `Order:` lines both lack an `After:` line naming an open milestone
- **THEN** the pickup line shows `next=none (milestone order ambiguous)` and pickup exits 0

#### Scenario: Unplaced issues are listed, never named

- **WHEN** an open issue has no milestone, or is in a milestone but absent from its `Order:` line
- **THEN** `ateam state next` lists it as unplaced and never names it next

#### Scenario: Emphasised Order line

- **WHEN** milestone A's description reads `**Order:** #1 -> #2` and milestone B's reads `After: A` and `Order: #3`
- **THEN** `ateam state next` names #1 from A

#### Scenario: A lossy Order line is refused

- **WHEN** a milestone's description reads `Order: #1 > #2` or `Order: #1, #2 and #3`
- **THEN** the milestone is listed under `no order:` and none of its issues is named next

#### Scenario: A milestone waited on has no order

- **WHEN** milestone A has open issues and no readable `Order:` line, and milestone B's description reads `After: A` and `Order: #3`
- **THEN** `ateam state next` names nothing, with the reason `milestone has no order` and milestone A

### Requirement: Queue health checks

`ateam state queue-check` SHALL list, from the forge cache, each `status:blocked` issue whose `Depends on:` issues are all closed or that has none, each `status:needs-decision` issue with a recorded decision, each unplaced open issue, each milestone over `queue.max_milestone_issues` open issues, each open milestone with none, and each `After:` line naming no open milestone. The pickup line SHALL show `queue=<n>`, or `queue=unavailable` without the data. No command SHALL fail on a finding.

#### Scenario: A blocker that has closed

- **WHEN** an open issue carries `status:blocked` and `Depends on: #5`, and #5 is not in the open set
- **THEN** `ateam state queue-check` reports the issue as blocked on a closed dependency and exits 0

#### Scenario: Unplaced issues are findings

- **WHEN** an open issue has no milestone, or is in a milestone whose `Order:` line omits it
- **THEN** it is reported as unplaced and counted in `queue=`

#### Scenario: An After: line naming no open milestone

- **WHEN** open milestone B's description reads `After: Old title`, whether or not B holds open issues, and no open milestone has that title in any case
- **THEN** `ateam state queue-check` reports B, quoting `Old title`, counts it in `queue=`, and exits 0
- **AND WHEN** the line names an open milestone in another case, or one with no open issues left, B is not reported for it

#### Scenario: Findings never fail a check

- **WHEN** the cache holds findings
- **THEN** `ateam state pickup` and `ateam doctor --check` exit 0, and doctor prints the count

### Requirement: Session start takes the writer lease from the lease itself

Session-start SHALL decide whether another writer is active from the cached writer lease, never from rendered text, and SHALL print the different-writer warning from the same decision. A lease from another host, another PID namespace, or no host, within the writer lease TTL, SHALL count as another writer without a PID check. When another writer is active, session-start SHALL NOT write the writer lease, and before-prompt and turn-end SHALL NOT refresh it.

#### Scenario: Cached text carrying the warning

- **WHEN** a cached decision or handoff field holds the different-writer warning text on its own line and no other writer is active
- **THEN** session-start writes the writer lease

#### Scenario: Recent lease from elsewhere

- **WHEN** another session's lease within the TTL names another host or PID namespace, whatever its PID's status here
- **THEN** session-start prints the warning, and that lease stays in place through session-start, before-prompt and turn-end

#### Scenario: Old lease from elsewhere

- **WHEN** another session's lease past the TTL names another host or PID namespace
- **THEN** session-start prints no warning and writes the writer lease

#### Scenario: Unreadable lease

- **WHEN** `.ateam/writer.json` cannot be read or decoded, with or without an existing state cache
- **THEN** session-start and pickup print `WARNING: writer lease unreadable: <error>` and exit 0, and session-start still writes the writer lease as it would with no lease

### Requirement: Optional coordinator role

`ateam init` SHALL write a coordinator contract and a canonical `coordinate` skill. The coordinator SHALL route milestone work from `ateam state next` through developer and reviewer runs, and SHALL stop at every owner gate. It SHALL never fill `Approved-by:`, apply `gate-change-approved`, write `reviewed-by:`, or change labels or milestones.

#### Scenario: Init writes the coordinator files

- **WHEN** `ateam init` runs in an empty directory
- **THEN** it writes `.agents/contracts/coordinator.md`, `.agents/skills/coordinate/SKILL.md`, `.claude/skills/coordinate/SKILL.md` and `.gemini/commands/coordinate.toml`, and `ateam doctor --check` applies the canonical-skill checks to `coordinate`

#### Scenario: Owner gates are batched and counted

- **WHEN** a coordinated pull request reaches an owner gate
- **THEN** the coordinator stops that unit, puts the question in one message with every other pending owner question, and the pull request body's `owner-prompts:` line counts each message that first asked about it
- **AND WHEN** a later message repeats a gate already asked and still unanswered, that pull request's `owner-prompts:` line is unchanged

#### Scenario: Review is requested only on green required checks

- **WHEN** a developer run hands off a coordinated pull request at ready-for-review
- **THEN** the shipped developer contract allows a `ready` handoff only once every required check at the pull request head other than `Merge check` has passed, and the shipped `coordinate` skill reads those checks before `ateam review request`
- **AND** on a pull request touching a gate file, `Gate files` is excused as well while it waits for the owner's approval, which the developer asks for last; no other check is excused, and the pull request still merges only once `Gate files` passes at its head
- **AND** the shipped developer contract names the wait for a running check as `gh pr checks <n> --watch --required` (on Gitea, the head statuses branch protection requires), counts a required check missing from its output as not passed, and says not to wait on every check, since ateam's `ateam/*` statuses can stay `pending` past the `ready` handoff
- **AND WHEN** any other of them failed or is still running, the coordinator messages the developer run instead of requesting review

#### Scenario: Developer handoffs surface what the owner must see

- **WHEN** a developer run hands off or rewrites its pull request body
- **THEN** the shipped developer contract puts owner-owed actions in the handoff Goal, names the track with the reason for `quick`, states a gate-file claim only as the line `scripts/gate-files.sh` printed or, in a repository without that script, as its absence at the commit named, and keeps any `owner-prompts:` line unchanged
- **AND** the shipped protocol defines a gate file as a path the repository's `scripts/gate-files.sh` matches, behind a required `Gate files` check, so a repository without that script has no gate files, no `Gate files` check to wait on and no `gate-change-approved` to ask for
- **AND** the shipped `coordinate` skill's owner message lists those owed actions and repeats each proposal's track

#### Scenario: Wake-up reasons cover every developer signal

- **WHEN** the shipped `coordinate` skill starts a developer run
- **THEN** its launch prompt sends the wake-up line once the draft PR is open and after every handoff, with the reason `claimed`, `ready`, `blocked`, `question`, `holding` or `closed`, and the shipped developer contract sends a design-track proposal's open questions as `question` naming the `design.md` section
- **AND WHEN** a wake-up arrives for a handoff the coordinator has already read, the skill has it acknowledge the wake-up and do nothing else
- **AND** the launch prompt carries the wake-up as a literal command: a manifest's `[notify]` command with the coordinator's own id for `{return_to}` and the message as its last argument, or its tool text
- **AND** the shipped developer contract counts a send the host accepted as accepted, not as read; when the host refuses it because the coordinator is blocked, or the coordinator is gone, or the send failed any other way, the run neither resends nor forces it

#### Scenario: Missed wake-ups are reconciled from handoffs

- **WHEN** the owner answers the coordinator, or the host reports that a run the coordinator started blocked, errored or exited
- **THEN** the shipped `coordinate` skill runs `ateam state sync` and reads every in-flight handoff newer than its last read, reading that run's terminal when the host reported it, and queues no timed fallback wake-up

#### Scenario: Coordinator launches under the herdr app outlive the coordinator and are findable

- **WHEN** the shipped `coordinate` skill starts a developer or judge run under the herdr app
- **THEN** it starts it with `hc run --bg --json --outlive-parent`, a `--name` unique to the launch (`dev-<n>-<S>` or `judge-<n>-<S>`, `<S>` the launch's unix seconds), `--label role=developer` or `role=judge` and `--label issue=<n>`
- **AND** it passes the model and effort flags `herdr.toml` `[launch]` gives that agent's reviewer, with the prompt last, then reads the terminal to confirm the task arrived; the run outlives the coordinator while staying its child
- **AND** a developer run starts without `env ATEAM_ROLE=review`, a judge run starts with it so its hooks take no writer lease, and a proposal judge starts with `--cwd` the developer's worktree, which its prompt also names
- **AND** a claude run gets no permission flag, and the shipped developer contract hands off as `blocked` an action its host refuses, never retrying it

#### Scenario: Unattended agy runs need the owner's per-machine opt-in

- **WHEN** the shipped `coordinate` skill would start an agy developer or judge on any host, the herdr app and Enjoy included
- **THEN** it starts it only while the coordinator's environment sets `ATEAM_AGY_UNATTENDED=1`: under the herdr app with `agy --dangerously-skip-permissions --model M --effort E -i '<prompt>'` and no sandbox, on another host with that host's launch tool
- **AND** otherwise it puts the prompt in the owner message for the owner to start, says the opt-in is unset and names the adoption guide section, and starts no other agent in agy's place
- **AND** the coordinator never answers agy's folder-trust dialog, and `docs/adoption.md` states that the opt-in grants the owner's full user rights with no sandbox and that the dialog needs one answer per directory agy starts in
- **AND** `docs/adoption.md` states that the variable must be in the environment the host started the coordinator with, so a shell profile edited after the herdr core started changes nothing until `hc server restart --fresh` runs from a terminal outside herdr

#### Scenario: Proposal approvals offer only working routes and are not re-asked

- **WHEN** the shipped `coordinate` skill asks the owner to approve a proposal
- **THEN** the message gives the developer run's conversation link, or under the herdr app its terminal name as `hc attach <name>` and as the terminal to select in the app, before the pull request and offers approval through the coordinator, in that developer conversation, or by the owner's own commit, leaving out a route the developer reported its host refused
- **AND** before sending, the skill syncs and reads the branch and pull request, and drops a gate already answered
- **AND** the shipped developer contract writes `Approved-by:` only on the owner's own words, quoting them in the commit, and hands off as `blocked` when its host refuses the edit
- **AND** the coordinator passes an approval on only when the owner's own words name that proposal's digest, and never adds a digest itself

#### Scenario: Gate-file approvals and refused auto-merge arms go to the developer run

- **WHEN** a coordinated pull request waits on the owner's gate-file approval
- **THEN** the shipped `coordinate` skill's owner message names the developer run's conversation or terminal as the only place for the owner's yes
- **AND WHEN** a developer run's host refuses arming auto-merge, the shipped developer contract hands off as `blocked` naming the refusal, and the skill offers the owner confirming in that run or arming it themselves

#### Scenario: Unattended reviewers post with the forge CLI

- **WHEN** a reviewer runs the shipped `review-pr` skill
- **THEN** the skill posts the record with `gh` (on Gitea, `tea` or the API), not a connector tool an unattended run cannot approve

### Requirement: Judge approvals under the hold-my-beer opt-in

A `Judged-by:` line in `proposal.md` SHALL count as approval only while `.agents/review-policy.json` sets `hold_my_beer: true`. It SHALL bind to the same digest as `Approved-by:`, which leaves both lines out, and SHALL never be shown as the owner's. While the opt-in is off, `spec-check` SHALL fail a filled `Judged-by:`. With Ponytail mode on, the shipped judge contract SHALL approve a design only when it is the simplest correct one.

#### Scenario: Judged approval with the opt-in on

- **WHEN** the policy sets `hold_my_beer: true`, `Approved-by:` is empty, and `Judged-by: codex (gpt-6-astra, high) sha256:<current digest>` is filled
- **THEN** `spec-check` passes, the queue labels the change judged, and `ateam/proposal` reads `judged by codex (gpt-6-astra, high)`

#### Scenario: Judged approval with the opt-in off

- **WHEN** the policy lacks `hold_my_beer` and `Judged-by:` is filled
- **THEN** `spec-check` exits 1 naming the change and `judged approval without hold_my_beer`

#### Scenario: The digest ignores both approval lines

- **WHEN** a `Judged-by:` or `Approved-by:` line is filled or emptied and nothing else changes
- **THEN** the digest `spec-queue` prints is unchanged

#### Scenario: Merge check names a judged change

- **WHEN** a code pull request touches a change whose `proposal.md` has an empty `Approved-by:` and a filled `Judged-by:`
- **THEN** the merge check notes that the change was judged by the named agent, not owner-reviewed, and its exit status is unchanged

#### Scenario: Init ships the simplicity question

- **WHEN** `ateam init` runs in an empty directory
- **THEN** `.agents/contracts/judge.md` tells a judge, when `ateam state mode` reports `on`, to answer for a proposal, design question or developer's question both whether it is correct and whether it is the simplest correct design, walking the Ponytail decision ladder in `AGENTS.md` for each decision
- **AND** to name each mechanism no binding rule, owner ruling or accepted design requires, with replacement wording that removes it, and to write no `Judged-by:` line while one remains
- **AND** to ask first whether a mechanism needs to exist when earlier rulings on the same change argued its details

### Requirement: Doctor checks the verify target
`ateam doctor` SHALL add a violation when the repository root has no `Taskfile.yml`, or has one whose task list, as `ateam task` discovers it, names no `verify` task, because the shipped skills and protocol run `task verify` by name.

#### Scenario: No Taskfile
- **WHEN** `ateam doctor --check` runs in a repository with no `Taskfile.yml` at its root
- **THEN** it reports the violation `Taskfile.yml: missing; the shipped skills and protocol run task verify` and exits non-zero

#### Scenario: Taskfile without a verify task
- **WHEN** the root `Taskfile.yml` defines `check` and no `verify`
- **THEN** it reports the violation `Taskfile.yml: no verify target; the shipped skills and protocol run task verify` and exits non-zero

#### Scenario: Verify task present
- **WHEN** the root `Taskfile.yml` defines `verify`, or includes a file that defines it in a way the Task executable lists as `verify`
- **THEN** doctor adds no verify-target violation

#### Scenario: Generated instructions name no other task target
- **WHEN** `ateam init` writes its files into an empty repository
- **THEN** no written file names a `task` target other than `verify`, and the README Quick start's sample `verify` target runs `ateam state spec-check`, `ateam test-spec` and `ateam doctor --check`

#### Scenario: Generated instructions name no script init does not ship
- **WHEN** `ateam init` writes its files into an empty repository
- **THEN** no written file names a `scripts/` path other than `scripts/gate-files.sh`, whose every mention is conditional on the script existing, and the generated `merge:check+review` rows cite `ateam review gate`

### Requirement: Recorded decision lines

An issue's recorded decision SHALL be the first matching line of its newest comment that has one, else of its body, else a label starting `decision:`, skipping placement-only records, else the newest placement-only record, stored whole. After trimming whitespace and leading `*` or `_`, a line SHALL match when it starts, ignoring case, with `Decision:` or `Ruling:`, or with `Owner decision` or `Owner ruling` and contains a `YYYY-MM-DD` date. Q3 SHALL NOT report a placement-only record.

#### Scenario: A dated owner ruling is recorded

- **WHEN** an issue's newest comment has the line `**Owner ruling (2026-10-30):** keep the cap`
- **THEN** that line is the issue's recorded decision

#### Scenario: An undated owner phrase is not a decision

- **WHEN** a `status:needs-decision` issue's body has the line `Owner decision needed: pick A or B` and no comment has a matching line
- **THEN** the issue has no recorded decision and `ateam state queue-check` does not report it as decided

#### Scenario: The existing prefixes still match

- **WHEN** an issue comment has the line `Decision: use Gitea v1 issues`
- **THEN** that line is the issue's recorded decision

#### Scenario: A placement record is recorded but does not resolve Q3

- **WHEN** a `status:needs-decision` issue in milestone `v0.4.17 Cleanup` has only the comment line `Owner decision 2026-12-03 (recorded by claude on the owner's approval): placed in v0.4.17 Cleanup.`
- **THEN** that line is the issue's recorded decision and the session-start summary lists it
- **AND** `ateam state queue-check` does not report the issue as decided
- **AND** a line is a placement record when its text after its first `:`, trimmed of whitespace, `*` and `_`, starts, ignoring case, with `placed in`, `placed on`, `placed at` or `scheduled in`, and it contains the first word of the issue's milestone title as a whole word; it is placement-only when it has no `Decision:` or `Ruling:` after that first `:`

#### Scenario: A substantive ruling wins over a newer placement

- **WHEN** an issue's newest comment is a placement record and an older comment, or a later line of the same comment, has `Ruling: keep the cap`, and every line of each comment is scanned
- **THEN** `Ruling: keep the cap` is the issue's recorded decision and `ateam state queue-check` reports a `status:needs-decision` issue as decided

#### Scenario: A ruling on the placement line wins

- **WHEN** a `status:needs-decision` issue in milestone `v0.4.17 Cleanup` has only the comment line `Owner decision 2026-12-07: placed in v0.4.17 Cleanup. Ruling: keep the cap.`
- **THEN** the entire line `Owner decision 2026-12-07: placed in v0.4.17 Cleanup. Ruling: keep the cap.` is the recorded decision and queue-check reports the issue as decided
- **AND** the session summary and the Q3 message display `Ruling: keep the cap.`
- **AND** an accompanying marker is authoritative even if its own text matches placement syntax; display starts at that marker before the 120-character display limit, without changing the stored value or its classification

#### Scenario: A standalone marker line with placement syntax is a placement

- **WHEN** a `status:needs-decision` issue in milestone `v0.4.17 Cleanup` has only the comment line `Ruling: placed on hold until v0.4.17 gate fixes land.`
- **THEN** that line is the recorded decision and queue-check does not report the issue as decided

#### Scenario: A combined line wins over an older ruling and is kept whole

- **WHEN** a `status:needs-decision` issue in milestone `v0.4.17 Cleanup` has an older comment `Ruling: proceed with the work` and a newer comment `Owner decision 2026-12-07: placed in v0.4.17 Cleanup. Ruling: placed on hold until v0.4.17 gate fixes land.`
- **THEN** the newer line, whole, is the recorded decision, queue-check reports the issue as decided, and the summary and the Q3 message display `Ruling: placed on hold until v0.4.17 gate fixes land.`
- **AND** a combined placement-and-ruling line is stored whole and classified before any display transformation

#### Scenario: A placement word without the issue's milestone is a ruling

- **WHEN** an issue in milestone `v0.4.17 Cleanup` has the comment line `Ruling: placed on hold until the gate lands`
- **THEN** that line is a substantive recorded decision

### Requirement: Gate reads retry transient forge failures

`scripts/gate-files.sh` SHALL try each forge read up to four times, waiting 5, 15, then 40 seconds between attempts, before exiting 2 naming the read. `ateam review gate`, for the `Merge check` and its probe, SHALL retry each read on the same schedule unless the forge answered with a 4xx status, and SHALL NOT retry an answer of the wrong shape. The probe step SHALL print the gate's output before exiting with its non-zero status.

#### Scenario: A read that fails briefly passes

- **WHEN** the pull request files read answers HTTP 500 twice and then lists the files
- **THEN** `Gate files` and `Merge check` reach the same verdict as with no failure

#### Scenario: A read that keeps failing stays unavailable

- **WHEN** the pull request files read answers HTTP 500 on every attempt
- **THEN** the check makes four attempts and exits 2 naming the read, never counting it as no gate file or a pass

#### Scenario: A 4xx answer is read once

- **WHEN** `ateam review gate` reads a proposal.md that answers HTTP 404, or Gitea branch protection that answers HTTP 403
- **THEN** it makes one attempt and treats the answer as it does today

#### Scenario: A failed probe names its read

- **WHEN** `ateam review gate --awaiting` exits non-zero in the probe step
- **THEN** the step log shows the gate's `merge-check: unavailable: …` line before the step fails with the same status

### Requirement: Merge check on pull_request_target

On GitHub Actions, `ateam review gate` SHALL treat `pull_request_target` as a pull-request run and apply the same rules as `pull_request`, including the awaiting probe. On Gitea Actions it SHALL stop with exit 1 naming why, as any other unhandled event does.

#### Scenario: Base-branch trigger on GitHub

- **WHEN** `GITHUB_ACTIONS=true` and `GITHUB_EVENT_NAME=pull_request_target` on a GitHub repository
- **THEN** the gate reads the pull request and applies the review and known-flake checks as for `pull_request`

#### Scenario: Base-branch trigger on Gitea

- **WHEN** the same event is set on a Gitea repository
- **THEN** the gate exits 1 and says `pull_request_target` is not supported on Gitea

### Requirement: Coordinator merge plan

The shipped `coordinate` skill SHALL merge coordinated pull requests in the order they hand off `ready`, a pull request touching a gate file last until its release and first from then until it merges, and SHALL release one approved pull request at a time. It SHALL request review of a pull request sharing a changed file with an earlier one only after that one has merged. The shipped developer contract SHALL arm auto-merge on a coordinated pull request only on the coordinator's message.

#### Scenario: Units sharing a file are reviewed in turn

- **WHEN** two coordinated pull requests change the same file and the later one hands off `ready` while the earlier one is open
- **THEN** the shipped `coordinate` skill tells the later one to wait, and requests its review only after the earlier one has merged and the later one has merged `main` into its branch

#### Scenario: Auto-merge waits for the coordinator

- **WHEN** a coordinated pull request's review record approves
- **THEN** the shipped developer contract has the developer archive the change and arm auto-merge only on the coordinator's message, and the shipped `coordinate` skill sends that message to one approved pull request at a time, telling the next to merge `main` and arm after each merge

#### Scenario: A gate-file pull request goes last

- **WHEN** an approved coordinated pull request touches a gate file
- **THEN** the shipped `coordinate` skill releases it only once it is the first approved pull request in the order, and asks the owner for its approval only after its developer has merged `main` and handed off naming its live head
- **AND WHEN** another pull request is approved while the released gate-file pull request waits for that approval, the skill releases the other one only after the gate-file pull request has merged

#### Scenario: A mid-run scope change reaches the owner

- **WHEN** `ateam state next` or the milestone's `Order:` line differs from the coordinator's last handoff
- **THEN** the shipped `coordinate` skill names the change in its next owner message

### Requirement: MCP state acts on the caller's checkout

`ateam_state` and `ateam_task` SHALL accept an optional `dir` naming the root of the server's main checkout or of a linked worktree and SHALL act on it. A `dir` that is not such a root SHALL be refused before state is read or written. Without `dir`, when the caller's writer lease, its process alive at any age, is in exactly one other checkout of the repository and not in the server's, `handoff` SHALL be refused naming that checkout and other `ateam_state` actions SHALL warn naming it.

#### Scenario: Handoff from a linked worktree with dir

- **WHEN** the server runs in the main checkout and a session calls `ateam_state` `handoff` with `dir` set to its linked worktree on branch `claude/x`
- **THEN** the handoff is saved under `claude@claude/x` in the worktree's cache and posted on that branch's open PR

#### Scenario: dir outside the repository's checkouts

- **WHEN** `dir` is a subdirectory of a checkout, another repository, or a missing path
- **THEN** the tool returns `isError: true` naming `dir`, and the cache and `writer.json` are unchanged

#### Scenario: Registered worktree path reused by another repository

- **WHEN** a linked worktree was moved with a plain rename and an unrelated repository was created at its old path, which the repository's worktree registration still names
- **THEN** a `dir` naming that path is refused before any read, write or task run, a writer lease there is not counted as one of the caller's checkouts, and the MCP server's exit cleanup leaves that repository's files in place

#### Scenario: Handoff without dir while the session works in a worktree

- **WHEN** no `dir` is given and the caller's writer lease is only in one linked worktree, its process alive, even when it was last refreshed more than 10 minutes ago
- **THEN** `handoff` returns `isError: true` naming that worktree and saves and posts nothing
- **AND** `pickup` answers for the server's checkout with a warning line naming that worktree

#### Scenario: No lease elsewhere

- **WHEN** no `dir` is given and the caller's lease is in the server's checkout, in no checkout, or in more than one
- **THEN** every action behaves as before, with no warning

### Requirement: Optional herdr app terminal identity in the writer lease
When `HC_TERMINAL_ID` is non-empty, the writer lease SHALL record it from the environment as `hc_terminal_id`, and pickup output SHALL name that terminal in the writer line and the different-writer warning unless a herdr pane is recorded beside it. The herdr CLI's pane identity is recorded only as *Optional herdr CLI pane identity in the writer lease* says.

#### Scenario: Pane variable without herdr
- **WHEN** `HERDR_PANE_ID` is set, `HERDR_ENV` is not `1`, and `HC_TERMINAL_ID` is not set
- **THEN** the lease records no terminal or pane identity

#### Scenario: hc terminal recorded
- **WHEN** `HC_TERMINAL_ID=t2` is set and `HERDR_ENV` is not
- **THEN** the lease records `hc_terminal_id` `t2` and no herdr pane

#### Scenario: Different writer inside herdr
- **WHEN** a recent lease from another session carries an hc terminal id and no herdr pane id
- **THEN** the pickup warning names that terminal

### Requirement: Optional herdr CLI pane identity in the writer lease
When `HERDR_ENV` is `1` and `HERDR_PANE_ID` is non-empty, the writer lease SHALL record the pane as `herdr_pane_id`, and pickup SHALL name it in preference to an hc terminal. Without a deciding caller session id, every caller check SHALL use the caller's innermost terminal: a pane caller matches only by `herdr_pane_id`, never by hc terminal; any other caller matches by `hc_terminal_id` only a lease with no `herdr_pane_id`; anything else falls through to the PID check.

#### Scenario: Pane recorded inside herdr
- **WHEN** `HERDR_ENV=1` and `HERDR_PANE_ID=p-2` are set
- **THEN** the lease records `herdr_pane_id` `p-2`

#### Scenario: Pane id without HERDR_ENV
- **WHEN** `HERDR_PANE_ID` is set and `HERDR_ENV` is not `1`
- **THEN** the lease records no herdr pane

#### Scenario: Different writer in a herdr pane
- **WHEN** a recent lease from another session carries a herdr pane id and an hc terminal id
- **THEN** the pickup warning names the herdr pane

#### Scenario: Sibling pane sharing an hc terminal
- **WHEN** no caller session id resolves, a live lease records `herdr_pane_id` `p-A` and `hc_terminal_id` `t2`, and the caller has `HERDR_ENV=1`, `HERDR_PANE_ID=p-B` and `HC_TERMINAL_ID=t2`
- **THEN** a handoff leaves `writer.json` byte-identical and pickup still warns of the other writer

#### Scenario: Outer terminal against a pane's lease
- **WHEN** no caller session id resolves, a live lease records `herdr_pane_id` `p-A` and `hc_terminal_id` `t2`, and the caller has `HC_TERMINAL_ID=t2` and no `HERDR_ENV`
- **THEN** the lease is not the caller's by terminal identity

#### Scenario: Pane caller against a lease without a pane
- **WHEN** no caller session id resolves, a live lease records only `hc_terminal_id` `t2`, and the caller has `HERDR_ENV=1`, `HERDR_PANE_ID=p-B` and `HC_TERMINAL_ID=t2`
- **THEN** the lease is not the caller's by terminal identity

### Requirement: Milestone-scoped next issue

`ateam state next --milestone <value>` SHALL apply the next-issue rules, whatever any `After:` line says, to the open milestone titled `<value>`, compared case-insensitively, or else to the one whose title starts with `<value>` and a space. When none or several match, it SHALL name no issue and exit 1. It SHALL name nothing, with the reason `milestone has no order`, when that milestone has open issues and no `Order:` line. Any argument `next` does not define SHALL exit 2 with usage on stderr.

#### Scenario: A named milestone is walked on its own

- **WHEN** two ordered milestones A and B leave the order ambiguous and `ateam state next --milestone b` runs
- **THEN** it names B's first startable issue, matching the title case-insensitively, and exits 0

#### Scenario: A named milestone without an order

- **WHEN** milestone B has open issues and no `Order:` line and `ateam state next --milestone B` runs
- **THEN** it prints `next: none (milestone has no order)`, names no issue, and exits 0

#### Scenario: An unknown argument fails

- **WHEN** `ateam state next --bogus` or `ateam state next extra` runs
- **THEN** it exits 2 with usage on stderr and prints no next issue, while `--help` prints usage and exits 0

#### Scenario: A unique title prefix resolves

- **WHEN** the open milestones are `v0.4.13 Review` and `v0.4.1 fixes` and `ateam state next --milestone v0.4.13` runs
- **THEN** it prints `milestone: v0.4.13 Review` and walks that milestone, and `--milestone v0.4.1` resolves to `v0.4.1 fixes` only
- **AND** `--milestone V0.4.13` resolves to `v0.4.13 Review` as `v0.4.13` does

#### Scenario: An unknown milestone is an error

- **WHEN** no open milestone's title is `nope` or starts with `nope ` and `ateam state next --milestone nope` runs
- **THEN** it prints `next: none (no such milestone: nope)` and exits 1

#### Scenario: An ambiguous prefix is an error

- **WHEN** the open milestones are `v1 a` and `v1 b` and `ateam state next --milestone v1` runs
- **THEN** it prints a reason starting `ambiguous milestone: v1` that names both titles, and exits 1

#### Scenario: An open milestone with no open issue

- **WHEN** the synced open-milestones list holds `A` and no open issue is in `A`, and `ateam state next --milestone A` runs
- **THEN** it prints `next: none (no open issue in milestone)` and exits 0

### Requirement: Named milestone routing in coordinate and judge

`ateam init` SHALL ship a coordinator contract and `coordinate` skill that, when the owner names a milestone, run `ateam state next --milestone <title>` and route `milestone has no order` as a milestone-order gate that takes precedence over stopping when `next` names nothing. It SHALL ship a judge contract that writes `Compare: not applicable` only for a ruling on no implementing run, and that edits `After:` lines after an order edit only where its question and evidence establish the precedence.

#### Scenario: Init ships the missing-order gate

- **WHEN** `ateam init` runs in an empty directory
- **THEN** `.agents/contracts/coordinator.md` and `.agents/skills/coordinate/SKILL.md` step 1 both name `ateam state next --milestone`, the milestone-order gate and its precedence over the stop rule, say every other reason `next` names nothing still stops the run, and `ateam doctor --check` parity holds

#### Scenario: Init ships the bounded order repair

- **WHEN** `ateam init` runs in an empty directory
- **THEN** `.agents/contracts/judge.md` names `Compare: not applicable (no run ruled on)` for a ruling on no implementing run, a successful `ateam state sync` before reading `ateam state next` after an `Order:` edit, `After:` edits only where the question and its evidence establish the precedence, and "cannot decide" for an ordering they do not establish

### Requirement: Default-branch checkout writes no writer lease
`ateam hook` SHALL NOT write or refresh the writer lease on `session-start`, `before-prompt`, or `turn-end` while the checkout is on the default branch (`default_branch` from `.agents/ateam.json`, else `main` or `master`), and SHALL otherwise behave as for any session. A checkout on any other branch, or detached, SHALL keep today's lease behavior.

#### Scenario: Session starts in the main checkout and moves to its worktree
- **WHEN** a session runs session-start, before-prompt, and turn-end in a checkout on `main`, then before-prompt in a linked worktree on `claude/topic`
- **THEN** the main checkout has no `.ateam/writer.json` written by that session, and the worktree's lease names the session

#### Scenario: Existing lease on the default branch is left alone
- **WHEN** a default-branch checkout already holds a writer lease and a session runs the three events there
- **THEN** the lease file is byte-for-byte unchanged

#### Scenario: Feature branch and detached checkout
- **WHEN** a session runs session-start on a feature branch or a detached checkout with no competing writer
- **THEN** it writes the writer lease as before

### Requirement: BLOCKED caveat comes only from a Hold line
`ateam state spec-queue` SHALL report an open task as `BLOCKED` only through a `Hold:` line whose leading token is not `HALT`, `RED`, or `OPEN-Q`. The words `blocked`, `blocking`, or `hold` in a task's own text SHALL add no caveat. The `HALT`, `RED`, `WONTDO`, and `OPEN-Q` word rules SHALL stay unchanged.

#### Scenario: Prose mention of blocked
- **WHEN** an open task's first line reads `- [ ] 2.1 Unblock the queue when #12 is no longer blocked`
- **THEN** spec-queue reports no caveat for that task

#### Scenario: Hold line still blocks
- **WHEN** an open task carries `Hold: waiting on #12`
- **THEN** spec-queue reports one `BLOCKED` caveat for that task

### Requirement: Prepare skill

`ateam init` SHALL write a canonical `prepare` skill with Claude and Gemini adapters. The skill SHALL ask only what it cannot read from the repository or forge, with two to four choices and one recommended; SHALL write no milestone, issue, order, dependency or label change before the owner approves one whole draft; and SHALL then record the approval as a dated `Owner decision` and run `ateam state queue-check` and `ateam state next --milestone` for each prepared milestone.

#### Scenario: Init writes the prepare skill

- **WHEN** `ateam init` runs in an empty directory
- **THEN** it writes `.agents/skills/prepare/SKILL.md`, `.claude/skills/prepare/SKILL.md` and `.gemini/commands/prepare.toml`, and `ateam doctor --check` applies the canonical-skill checks to `prepare`

#### Scenario: The shipped skill writes only after approval

- **WHEN** `ateam init` writes `.agents/skills/prepare/SKILL.md`
- **THEN** it names one draft approved once before any forge write, the `Owner decision` record, `ateam state queue-check` and `ateam state next --milestone`, and `ateam doctor --check` fails once `ateam state queue-check` or `Owner decision` is removed from it

### Requirement: Clean-up skill

`ateam init` SHALL write a canonical `cleanup` skill with Claude and Gemini adapters. The skill SHALL remove only by running verbatim the `approve:` line of an `ateam state prune --dry-run` preview the owner approved with one yes, SHALL print a refused command for the owner instead of retrying it, SHALL record each candidate's lease and handoff before removal, and SHALL call a session ended only for a `stale` lease with reason `pid exited`, closing none.

#### Scenario: Init writes the clean-up skill

- **WHEN** `ateam init` runs in an empty directory
- **THEN** it writes `.agents/skills/cleanup/SKILL.md`, `.claude/skills/cleanup/SKILL.md` and `.gemini/commands/cleanup.toml`, the skill byte-equal to this repository's copy, and `ateam doctor --check` applies the canonical-skill checks to `cleanup`

#### Scenario: The shipped skill removes only through an approved bounded prune

- **WHEN** `ateam init` writes `.agents/skills/cleanup/SKILL.md`
- **THEN** it names `ateam state prune --dry-run`, the `approve:` line, `ateam state writer --json` before removal and `unverified`, and `ateam doctor --check` fails once `ateam state prune --dry-run` or `ateam state writer --json` is removed from it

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

### Requirement: Merge gate judges only the default branch

`Merge check` and `Gate files` SHALL run only for pull requests whose base is the default branch (`branches: [main]` under `on.pull_request` in both forges' `merge-check.yml` and `gate-files.yml`). `ateam review gate` SHALL fail a pull request whose base branch differs from the repository's default branch, naming both, and SHALL read the rules (GitHub) or branch protection (Gitea) of the default branch by its name and name that branch in every rule line it prints.

#### Scenario: A side-base pull request earns no pass

- **WHEN** the merge-check and gate-files workflows of either forge are evaluated against the merge-gate contract
- **THEN** each restricts `on.pull_request` to `branches: [main]`

#### Scenario: The gate refuses a non-default base

- **WHEN** `ateam review gate <n>` runs for a pull request whose base is `release` in a repository whose default branch is `main`
- **THEN** it fails, naming `release` and `main`, before reading any rule

#### Scenario: A default branch not named main

- **WHEN** the default branch is `trunk` and the pull request's base is `trunk`
- **THEN** the gate reads `trunk`'s rules (GitHub) or branch protection (Gitea), never `main`'s

#### Scenario: Rule failures name the branch checked

- **WHEN** the default branch is `trunk` and its rules do not require the check, or let a head behind it merge
- **THEN** the failure line names `trunk`, never `main`

### Requirement: Gate verdicts are bound to the event head

`scripts/gate-files.sh`, given a head, and `ateam review gate` under Actions on a pull-request event, taking the head from the event payload, SHALL judge a pull request only while its live head equals the event's head commit, rereading on the gate retry waits while it differs and then exiting 2 naming both commits, never passing on another head's file list. Both forges' `gate-files.yml` SHALL pass `github.event.pull_request.head.sha`.

#### Scenario: A forge that lags the push catches up

- **WHEN** the event head is H and the first pull request read reports an older head, the next reports H
- **THEN** the check reaches the verdict it reaches for H with no lag

#### Scenario: A forge that never shows the event head

- **WHEN** the event head is H and every pull request read reports another head
- **THEN** `Gate files`, the probe and `Merge check` exit 2 naming H and the live head, never printing that the pull request touches no gate file or is documents only

#### Scenario: An Actions run without a readable event head

- **WHEN** `ateam review gate` runs under Actions on a pull-request event and `GITHUB_EVENT_PATH` is unset, unreadable, or its `pull_request.head.sha` is not a full commit sha
- **THEN** it exits 2 naming the event payload, never judging the live head unpinned

#### Scenario: A hand run without a head

- **WHEN** `scripts/gate-files.sh <pr>` runs with no head argument
- **THEN** it judges the live head and its verdict line names that head

### Requirement: One gate-file list

`scripts/gate-files.sh` SHALL hold the only machine-read list of gate files: `.agents/review-policy.json`, `scripts/merge-check.sh`, `scripts/gate-files.sh`, `.github/workflows/`, `.gitea/workflows/`, `internal/review/`, `.agents/hosts/`, `Taskfile.yml` and `cmd/ateam/review.go`. `AGENTS.md`, `.agents/rules-index.md`, protocol § 4 *Gate files* and this Requirement SHALL name the same set, and a test SHALL fail when any of them differs from the script.

#### Scenario: The build recipe Required runs is a gate file

- **WHEN** a pull request changes `Taskfile.yml` or `cmd/ateam/review.go`
- **THEN** `Gate files` fails until the owner's `gate-change-approved` label and a comment naming the live head are on it

#### Scenario: A copy of the list drifts

- **WHEN** a name is in the script and missing from `AGENTS.md`, `.agents/rules-index.md`, protocol § 4 or this Requirement, or the reverse
- **THEN** `task test:unit` fails naming the copy and the name

#### Scenario: The merge check's forge and token code is gated

- **WHEN** a pull request changes the forge detection or read-token code `ateam review gate` calls
- **THEN** the change is under `internal/review/` and `Gate files` waits for the owner

### Requirement: Approval digest covers the change's spec deltas

The approval digest SHALL cover each `specs/<capability>/spec.md` under the change directory, in path order, after `proposal.md` and `design.md`, and SHALL equal the two-file digest when the change has none. `spec-check`, `spec-queue`, the `ateam/proposal` status and the board approve endpoint SHALL use it. `tasks.md` SHALL stay outside it, because the approving edit, task ticks and review rounds edit it after approval.

#### Scenario: Spec delta edited after approval

- **WHEN** an in-flight change's `specs/<capability>/spec.md` is edited, added or deleted after `Approved-by:` was filled with the digest
- **THEN** `ateam state spec-check` exits 1 naming that file and the current digest, and `ateam state spec-queue` labels the change `stale approval`

#### Scenario: Change without spec deltas

- **WHEN** a change has no `specs/` directory
- **THEN** its digest is the same as before this Requirement

#### Scenario: Lifecycle edits after approval

- **WHEN** after approval the hold is removed, tasks are ticked or appended in `tasks.md`, or the change is moved to `openspec/changes/archive/`
- **THEN** the digest is unchanged

#### Scenario: Board approval with a spec delta

- **WHEN** the owner approves from the board a change with spec deltas and one of them differs at the branch head from what the board showed, or moves before the write
- **THEN** the endpoint returns 409 and writes nothing

### Requirement: Command-line help and doctor exit status

Every `ateam` command and subcommand SHALL print its usage and exit 0 on `-h`, `--help` or `help`, with no other effect, and usage SHALL name every command and `state` subcommand. `ateam doctor` SHALL exit 1 on a violation only with `--check`. `ateam review gate` SHALL read `--awaiting` in any position and exit 2 with usage on extra arguments, before any forge call.

#### Scenario: Help on a subcommand

- **WHEN** `ateam review --help`, `ateam review gate --help`, `ateam task --help`, `ateam mcp --help`, `ateam mutate --help`, `ateam doctor --help` or `ateam state sync --help` runs
- **THEN** it prints usage naming that command's subcommands or flags and exits 0
- **AND** no forge is contacted, no task runs, and no MCP server starts

#### Scenario: Doctor without and with check

- **WHEN** `ateam doctor` runs in a repository whose report has a violation
- **THEN** it prints the report with `"passed": false` and exits 0
- **AND WHEN** `ateam doctor --check` runs there, it prints the same report and exits 1

#### Scenario: Merge check arguments

- **WHEN** `ateam review gate 7 --awaiting` runs
- **THEN** it judges pull request 7 as the `--awaiting` probe, as `ateam review gate --awaiting 7` does
- **AND** `ateam review gate 7 8` and `ateam review gate --bogus 7` exit 2 with usage and contact no forge

### Requirement: Prefix-clean coordinator invocations

`ateam_state` SHALL expose the coordinator loop's `sync`, `next` and `queue_check` actions with the same results as `ateam state sync`, `ateam state next` and `ateam state queue-check`, and `ateam` SHALL accept a leading `-C <dir>` that runs the command as if started in `<dir>`, so a coordinator never needs `cd <dir> &&` before a command.

#### Scenario: MCP runs the coordinator loop

- **WHEN** a client calls `ateam_state` with `action` `sync`, `next` (optionally with `milestone`) or `queue_check`
- **THEN** the result is the text or JSON the matching CLI command prints, a forge-sync failure on `next` or `queue_check` appends the CLI's `WARNING: forge sync failed` line, and the call is a tool error exactly where the CLI exits non-zero (an unknown or ambiguous milestone, no sync yet)
- **AND** the `tools/list` estimate stays `< 300` tokens

#### Scenario: -C selects the checkout

- **WHEN** `ateam -C <dir> state pickup` runs from any directory and `<dir>` is a linked worktree root
- **THEN** it reports that worktree, exactly as `ateam state pickup` started in `<dir>`

#### Scenario: -C rejects a bad folder before running

- **WHEN** `-C` has no value, or names a path that does not exist or is not a directory
- **THEN** `ateam` exits 2 with a message naming the path and runs no command

### Requirement: Context-reduction tooling guidance

The documentation SHALL state, for each context-reduction tool and Claude Code setting the owner has reviewed, whether ATeam generates it, documents it as a per-person opt-in, or does not adopt it, with the reason. `ateam init` SHALL NOT install third-party tools, edit user-scope agent settings, or write a variable that project settings ignore or that has no effect on the models ATeam's review tiers list.

#### Scenario: Per-person opt-ins

- **WHEN** a reader looks up Code Mode, rtk or Context7
- **THEN** the guide shows the user-scope setup, its limits, and the version it was checked against, and no generated project file sets it

#### Scenario: Omitted settings

- **WHEN** a reader looks up the adaptive-thinking switch, the LSP-tool switch, the Explore variable or gortex
- **THEN** the guide names it as not adopted and gives the reason

### Requirement: Coordinator host capacity

The shipped `coordinate` skill SHALL, before starting any developer, judge or reviewer run, close finished helpers, then check its live sessions against a session cap, its live reviewers against a lower reviewer cap, and free disk against a floor. It SHALL hold a launch at a limit rather than drop it, keep a slot for a judge or reviewer, name a capacity deadlock, and never stop a running session or close a developer session before its `closed` handoff.

#### Scenario: A launch at a limit is held and named

- **WHEN** the coordinator would start a run while its live sessions are at the cap, or a reviewer while its live reviewers are at the reviewer cap, or while free disk is under the floor
- **THEN** the shipped skill holds that launch, names it and the limit it met in the next owner message, retries it at the next wake-up, and stops no running session

#### Scenario: One snapshot, helpers before developers

- **WHEN** the coordinator checks capacity under the herdr app
- **THEN** the shipped skill reads one `hc ls --json` snapshot, keeps the entries whose `parent` is the coordinator, and counts them by name (`dev-`, `judge-` and `review-pr-`), since that JSON carries no labels, closes eligible finished helpers first, starts held helpers that started units wait on before any developer, and starts a developer only while one slot under the session cap stays free for a judge or reviewer

#### Scenario: All developers waiting is a named capacity deadlock

- **WHEN** every counted live session is a developer waiting on a judge, a reviewer or the owner and the helper it needs is held at the session cap, or the session cap is below 2
- **THEN** the shipped skill names a capacity deadlock in the owner message with the actions that clear it (raise the cap on that machine, or end a session), stops retrying that launch until the owner answers or a session ends, and stops no session itself

#### Scenario: Overrides are per machine and validated

- **WHEN** `ATEAM_MAX_SESSIONS`, `ATEAM_MAX_REVIEWERS` or `ATEAM_MIN_FREE_GIB` is set in the coordinator's environment
- **THEN** the shipped skill uses it only when it is a whole number of at least 1, and otherwise the machine-derived default (sessions: CPU cores; reviewers: a quarter of the cores, at least one; floor: 10 GiB, a heuristic), and no committed file sets these limits

#### Scenario: Finished helpers are closed

- **WHEN** a judge's ruling has been posted, its wake-up has arrived and its terminal is idle, or a reviewer meets the same three conditions and its latest record approves, its pull request is closed, or it declined further rounds
- **THEN** the shipped skill ends and removes that terminal

#### Scenario: A developer is closed only after its closed handoff

- **WHEN** a developer run has handed off `closed`, its wake-up has arrived and its terminal is idle
- **THEN** the shipped skill ends and removes that terminal, and never ends or removes a developer session that has not handed off `closed`

#### Scenario: A reviewer that requested changes reviews the fixes

- **WHEN** a reviewer posts `Verdict: REQUEST CHANGES`, its wake-up arrives and its terminal goes idle, and the developer then fixes the findings and hands off `ready`
- **THEN** the shipped skill has kept that reviewer's terminal open, counting it toward both caps, and sends the next round to the same session through the `ateam review request --reviewer-session` line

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

### Requirement: OpenSensorHub driver profile

A repository whose committed team settings name the `osh` profile SHALL receive the `osh-driver`, `osh-node` and `osh-consys` agent skills and their client adapters from `ateam init`, checked by `ateam doctor` like every canonical skill. A repository naming no profile SHALL receive unchanged initialization output, an unknown profile name SHALL fail `ateam doctor --check`, and a repository whose settings drop the profile while its skills remain SHALL fail it too, naming each one.

#### Scenario: Profile named

- **WHEN** `.agents/ateam.json` holds `"profiles": ["osh"]` and `ateam init` runs
- **THEN** for each of `osh-driver`, `osh-node` and `osh-consys`, `.agents/skills/<name>/SKILL.md`, `.claude/skills/<name>/SKILL.md` and `.gemini/commands/<name>.toml` are written and `ateam doctor --check` passes skill parity

#### Scenario: No profile

- **WHEN** `.agents/ateam.json` names no profile
- **THEN** `ateam init` writes none of the three OSH skills and its output matches initialization without the setting

#### Scenario: Unknown profile

- **WHEN** `.agents/ateam.json` holds `"profiles": ["nope"]`
- **THEN** `ateam doctor --check` exits 1 naming the unknown profile

#### Scenario: Skill directions

- **WHEN** an agent reads the `osh-node` and `osh-driver` skills
- **THEN** it is directed to the official OpenSensorHub node template with `osh-core` pinned to tag `v2.0.5`, to initialize submodules in every new worktree, and to build and test the driver with the project's Gradle wrapper on Java 17

#### Scenario: Profile dropped, skills left

- **WHEN** `ateam init` ran with `"profiles": ["osh"]` and the setting is then removed
- **THEN** `ateam doctor --check` exits 1 naming each remaining OSH skill and suggesting its removal, and deletes nothing

### Requirement: T3 Code in-thread confidence card

With the `t3code` profile on, the pickup and handoff skills SHALL, only when the T3 Code `html_render` tool is available and `T3CODE_THREAD_ID` is non-empty, render one card with `html_render` after their text report, built from `.agents/skills/handoff/t3-card.html`, and SHALL write `not checked` for any fact not read in that turn. On any other host they SHALL render nothing. The template SHALL contain no script and no remote URL.

#### Scenario: Generated template stays static and small

- **WHEN** `ateam init` writes `.agents/skills/handoff/t3-card.html` with the `t3code` profile on
- **THEN** the file contains no `<script` and no `http`, is under 8,192 bytes, and contains the Proposal, Claim, Gates, Review and Merge rows and the not-verified region

#### Scenario: Paragraph only under the T3 condition

- **WHEN** `ateam init` writes the pickup and handoff skills with the `t3code` profile on
- **THEN** each contains exactly one card paragraph, which begins with the condition that `html_render` is available and `T3CODE_THREAD_ID` is non-empty and names `t3-card.html`

#### Scenario: Card rows and agent-written text

- **WHEN** a skill fills the card in a T3 thread
- **THEN** the card shows the Proposal, Claim, Gates, Review and Merge rows, and the handoff goal and done-when appear only in the region labelled `Agent-written (not verified)`

### Requirement: T3 Code is an opt-in profile where ateam governs

T3 Code support SHALL be enabled only when `.agents/ateam.json` names the `t3code` profile. Without it, `ateam init` SHALL write no T3 Code card, card paragraph or Claim sentence, and `ateam review request` and `ateam review notify` SHALL ignore `T3CODE_THREAD_ID` unless `ATEAM_HOST` names `t3code`. With it, the shipped Claim step SHALL direct a T3 thread to claim with `git worktree add` and bind the thread to that checkout, and SHALL NOT exempt T3 Code's worktree mode or `t3/` branches.

#### Scenario: No profile, no T3 output

- **WHEN** `ateam init` runs in an empty directory with no `t3code` profile
- **THEN** it writes no `.agents/skills/handoff/t3-card.html`, and no written file contains `T3CODE_THREAD_ID` or `T3 Code`

#### Scenario: Profile on

- **WHEN** `.agents/ateam.json` holds `"profiles": ["t3code"]` and `ateam init` runs
- **THEN** it writes the card, the pickup and handoff skills each carry the card paragraph, and the Claim step in both record modes says to claim with `git worktree add` and bind the thread to that checkout, never T3's worktree mode or `t3/` branches

#### Scenario: Detection follows the profile

- **WHEN** `T3CODE_THREAD_ID` is set and `ATEAM_HOST` is not
- **THEN** `ateam review request` selects `t3code` with the thread id as `return_to` only when the profile is on, and otherwise selects the next detected host or `cli`
- **AND WHEN** `ATEAM_HOST=t3code` is set without the profile
- **THEN** it selects `t3code`

### Requirement: Reviewer checks policy field

`.agents/review-policy.json` SHALL name the checks a reviewer must run and pass at the current head under `reviewer_checks`. The pre-v0.5.0 name `required_checks` SHALL be rejected as an unknown field. `reviewer_checks` is unrelated to `ATEAM_REQUIRED_CHECKS`, which names the forge status contexts the merge gate requires.

#### Scenario: Reviewer checks are enforced

- **WHEN** a policy with models sets `reviewer_checks: ["task verify"]`
- **THEN** `ParsePolicy` returns `ReviewerChecks` `["task verify"]`, and a review record lacking reviewer-sourced passing evidence for `task verify` at the current head is rejected with `reviewer check "task verify" lacks reviewer-executed passing evidence at current head`

#### Scenario: The removed name is rejected

- **WHEN** a policy sets `required_checks`, alone or beside `reviewer_checks`
- **THEN** `ParsePolicy` fails with `unknown or duplicate field "required_checks"`

### Requirement: Adoption fixtures and browser checks in CI

CI on both forges SHALL run the board's Playwright journeys in `Verify` and the committed adoption fixtures under `testdata/adoption/` in an `Adoption` job on Node 22 and Node 24, and `Required` SHALL need both jobs. Each fixture run SHALL use a temporary repository with no remote and no inherited forge credentials, and SHALL fail unless the fixture's own `verify` passes and each negative case fails with its expected message.

#### Scenario: Fixture checks and their negative cases

- **WHEN** `task adoption:check` runs a fixture tree
- **THEN** it installs with `npm ci`, runs `ateam init` and the tree's `task verify`, and fails unless removing a test's citation and citing a missing Requirement each fail `ateam test-spec` naming the test or heading, and a broken behaviour fails the named test

#### Scenario: Brownfield files survive initialization

- **WHEN** `ateam init` runs without `--force` in the brownfield fixture
- **THEN** the SHA-256 of its `AGENTS.md`, `package.json`, `package-lock.json` and scripts match their values before initialization

#### Scenario: Browser and fixture failures change the required result

- **WHEN** a board journey or a fixture check fails on a non-draft pull request
- **THEN** `Verify` or `Adoption` fails, `Required` fails, and the job uploads the Playwright traces or the kept fixture tree; on a draft both jobs are skipped under `(draft, skipped)` names

### Requirement: Claude pre-compact output

For `--agent claude`, `ateam hook --event pre-compact` SHALL still save its checkpoint and SHALL print the same output as an event with no context, because Claude Code rejects `hookSpecificOutput` for `PreCompact` and would use plain stdout as compaction instructions. The session-start hook that follows compaction restores the handoff as context.

#### Scenario: Claude pre-compact

- **WHEN** `ateam hook --event pre-compact --agent claude` runs with a handoff to save
- **THEN** `.ateam/state.json` holds the checkpoint and stdout matches the no-context output, with no `hookSpecificOutput` and no checkpoint text

### Requirement: Local engagement cost-accounting events

ATeam SHALL record turn-boundary, approval-outcome and handoff events as per-session timestamped JSONL files appended under the repository's version-controlled `metrics/` directory, keyed by the session, agent, branch and head commit identities ATeam already holds. Events SHALL NOT contain prompt text, token counts or currency amounts, and no event data SHALL leave the project's own git remote.

#### Scenario: Turn boundaries recorded by default

- **WHEN** a session-start or turn-end hook event runs in a repository with recording enabled
- **THEN** one event with timestamp, session, agent, branch, head SHA and mode appends to the metrics log
- **AND** a failing append leaves the hook's output and exit status unchanged

#### Scenario: Approval and handoff events

- **WHEN** a board approval succeeds or a handoff checkpoint writes
- **THEN** one event appends naming the change and approver, or the session, branch and checkpoint SHA

#### Scenario: Recording disabled

- **WHEN** the documented off switch is set in state
- **THEN** no events append, and existing behavior is unchanged

#### Scenario: No content, cost or egress

- **WHEN** any event is written
- **THEN** no prompt text, token count or currency amount appears in the log, the files live only under the version-controlled `metrics/` directory, and nothing is sent to any service outside the project's own git remote

### Requirement: Stats rollup command

`ateam stats` SHALL read the metrics files under the repository's `metrics/` directory and print one JSON object rolling events up per session — turn counts, durations, approvals and handoffs — and SHALL NOT write any file. A repository with no metrics files or no events SHALL print an empty rollup and exit 0. `ateam stats --help` SHALL print usage and exit 0 with no other effect, and top-level usage SHALL name the command.

#### Scenario: Rollup with events

- **WHEN** `ateam stats` runs after recorded turns, approvals and handoffs
- **THEN** it prints per-session rollups with turn counts, durations, approval counts and handoff counts, and writes no files

#### Scenario: Rollup without metrics

- **WHEN** `ateam stats` runs in a repository with no metrics files, or with empty ones
- **THEN** it prints an empty rollup with non-null empty shapes and exits 0

#### Scenario: Help on the command

- **WHEN** `ateam stats --help` runs
- **THEN** it prints usage naming the command's flags and exits 0, contacts no forge, and writes no files

