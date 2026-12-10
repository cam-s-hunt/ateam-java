# Design: local engagement cost accounting

## D1 — Event storage

- **Append-only JSONL at `.ateam/metrics.jsonl`** (recommended). Cost: a new persistence pattern — the codebase today only does atomic temp+rename whole-file writes under one flock (internal/state/state.go:1779-1810, :1816-1838). Blast radius: one new file, gitignored (`.ateam/` at .gitignore:1-4); nothing existing reads it. Forecloses: requirements-time queries inside state.json consumers.
- **Events array inside `state.json`.** Cost: every turn rewrites the whole state under the lock; the array grows unbounded and corrupt-state recovery (state.go:1748) starts losing event history. Blast radius: touches every state consumer. Forecloses: independent rotation or deletion of event history.
- **Per-event sidecar files.** Cost: inode churn, slow reads, no ordering guarantee. Blast radius: same folder, more files. Forecloses: cheap full-log scans by `ateam stats`.

Adopter seam: one path constant; adopters who never run engagement work see one extra ignored file unless they use the off switch (D2).

## D2 — Recording posture

- **On by default, documented off switch** (recommended). Cost: every adopter gets local timing events whether they want them or not. Blast radius: hook hot path gains one append per turn. Forecloses: a strictly opt-in privacy story.
- **Opt-in via env/config.** Cost: engagement repos must remember to enable it; capture silently missing is the failure mode this whole effort is escaping. Blast radius: one config check per event. Forecloses: zero-config cost visibility.

Both keep events local-only, content-free, and never committed. The off switch sets a flag in existing state (no new config surface) and is honoured by the hook appenders.

## D3 — Event set

- **Minimal: turn boundaries, approval outcomes, handoffs** (recommended). Cost: gate-retry counts and prompt-length buckets stay uncaptured, so human-intervention metrics need Plane A/C. Blast radius: three append sites — turn-end (hook.go:320-327), approval success (server.go:871-991), handoff write (hook.go:296-309, state.go:475-491). Forecloses: per-turn model or retry analytics from ateam alone.
- **Extended: also gate retries, pre-compact, MCP checks.** Cost: more hot-path writes, more scenarios to spec and guard. Blast radius: every handler listed. Forecloses: the sub-10ms hook latency budget (cmd/ateam/main.go:729-732) headroom.

Each event: `{ts, event, session, agent, branch, sha, mode, issue?}` — issue only when a task lease exists (tasklease.go:26-38); no PR identity exists in local state, so PR join happens offline via branch.

## D4 — Retired-benchmark guard

- **Keep `nobench_test.go` untouched; avoid the retired phrases in new text** (recommended). Cost: new docs cannot literally say "not an experimentation lab" — they must phrase the distinction another way (the retires-phrases list is scanned in docs/adoption.md and generated instructions, nobench_test.go:14-46; openspec specs are not scanned). Blast radius: none to code. Forecloses: using the exact phrase in scanned files.
- **Amend the phrase list or delete guards.** Cost: re-opens the identity decision #565 settled; every future doc must re-litigate it. Blast radius: test suite + spec citation comments (nobench_test.go:16,58). Forecloses: nothing, but spends political capital in the repo.

## D5 — Stats output

- **`ateam stats` prints one JSON object, persists nothing** (recommended). Cost: no history survives a `.ateam/` wipe beyond the raw log itself (which does survive — it is the history). Blast radius: one command in the dispatch switch (main.go:66-106) following the doctor JSON-report pattern (main.go:813-830). Forecloses: server-side or cross-machine rollups until someone ships the log elsewhere.
- **Also write rollup files.** Cost: second durable surface, staleness questions, more spec scenarios. Blast radius: new output paths to gitignore/verify. Forecloses: nothing, but earns nothing yet.

Empty log prints an empty rollup with `"passed": true`-style non-null shapes, matching the doctor convention (main.go:809-812). Top-level usage must name the new command (harness spec :2265), so printUsage changes in the same commit.