# Proposal: engagement-cost-accounting
Approved-by: Cameron S. Hunt (2026-12-11) sha256:5a82b1061cea

## Track

`design`: the change adds spec Requirements under the harness capability and a new exported CLI surface (`ateam stats`), both design-track triggers (`.agents/protocol.md:29`).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Recording posture.** Lightweight timing-and-identity events are recorded locally by default, with a documented off switch. They carry no prompt text, no token counts, no money, and are committed only inside the adopting project's own repository; no event data goes to any service outside that project's git remote. The alternative — requiring each adopting repo to opt in — leaves engagement cost capture dark until someone flips a switch per repo.
- **Event storage.** Events append to per-session JSONL files under the repository's version-controlled `metrics/` directory (`metrics/<session>.jsonl`); sessionless events (e.g. an approval with no writer lease held) go to `metrics/unkeyed-<hostname>.jsonl`. Projects commit these files through their normal workflow; hooks only write files and never run git. Per-session files mean concurrent machines never share a file, so git merges never conflict. This supersedes v0.1's single gitignored `.ateam/metrics.jsonl`: the collecting agent reads usage from the repo alone and never connects to working machines. The alternative — folding events into the state file — rewrites all of state on every turn and grows it without bound.
- **What ateam records.** ateam records when work happened, under which session, agent, branch and task; it never records tokens or cost. Cost is joined offline from host-side usage data by session id. The alternative — capturing tokens inside the harness — is foreclosed: ateam never sees provider traffic.
- **Rollup shape.** `ateam stats` prints a JSON rollup per task to stdout and persists nothing new. The alternative — writing rollup files — adds a second durable surface with no consumer yet.
- **Retired-benchmark guard.** The guard tests from #565 stay untouched; the new wording avoids the retired phrases. The alternative — amending the guard's phrase list — loosens a protection this repo argued for.

## Why

Engagement work runs on agent-driven repos, but nothing records its cost durably: ateam holds the session–branch–task identity and the approval gates; host CLIs hold usage data; no join exists between them. A minimal, local, opt-out event log gives that join a source — per-turn timing keyed to identities ateam already owns — without reviving the experimentation-lab identity #565 retired. The harness spec's positioning requirement gains a scenario allowing documentation to describe this descriptive record of work, while the clause still forbids lab presentation and any claim to measure harness effects.

## What Changes

1. New append-only per-session event log under the tracked `metrics/` directory: turn boundaries, approval outcomes, handoffs.
2. New `ateam stats` rollup command printing one JSON object; top-level usage names it.
3. Spec deltas: a describing-scenario added to the positioning requirement; two requirements added (event log, stats rollup).
4. The adoption doc's Spend row corrected; guard tests untouched.

## Scope & Non-Goals

In: the four items above. Out: token or cost capture, prompt-content recording, any egress beyond the project's own git remote, rollup persistence, benchmark or experiment tooling, harness-effect measurement of any kind.