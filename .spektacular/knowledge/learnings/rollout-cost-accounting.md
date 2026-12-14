---
tags: [ateam, metrics]
---

# Rollout: engagement cost-accounting capture

Capturing usage events shipped in ateam-java `main` at `c0331d9`
(PR #13, approved record at `10a171e`): per-session `metrics/*.jsonl` event
log plus the `ateam stats` rollup. Capture is done by the `ateam` hook
binary on each machine; it writes into the working repo's `metrics/`
directory, which it creates on demand. **A working repo needs no code
change to start capturing** — the binary does the writing.

**Audience and reach.** The working agents being updated do not use
Spektacular — only ateam. The knowledge store is therefore not a delivery
channel to the machines being rolled out; their only channel is the
git-tracked checkout. Operational instructions for the fleet belong in
git-tracked files (the repo's `docs/`), not in store entries. This entry
serves the consultant and orchestrator workflows that do use Spektacular.

## Per machine (required)

1. Update the ateam checkout:
   `git -C <ateam-checkout> pull --ff-only origin main`
2. Rebuild the binary the hooks invoke. Generated hook configs call a bare
   `ateam` on PATH, so the installed executable is what matters:
   `cd <ateam-checkout> && task build`
   If the binary on PATH is not the checkout's `bin/ateam`, follow the exact
   command `ateam doctor --check` prints under its stale-binary warning — it
   names the replacement path (`ln -sf` from the checkout, or
   `GOBIN=<dir> go install ./cmd/ateam`).
3. Confirm the new binary is live: `ateam doctor --check` (stale-binary
   warning gone; zero violations) and `ateam stats` (new subcommand; prints
   an empty rollup where no logs exist yet). Then confirm the invocation
   channel the live session actually uses — next section.

## Verify the invocation channel, not just PATH

Updating the `ateam` on PATH is not always updating the binary a live
session invokes. Observed 2026-12-14 on the host running this store: global
Claude settings carried `ATEAM_BIN` pointing at a host wrapper that execs a
vendored release under `~/.local/share/ateam-host/<version>/ateam` (adding
a forge token at run time) — neither the PATH binary nor the checkout. That
vendored build predated capture (`ateam v0.4.1 (host-lo)`; `ateam stats` →
unknown command), so after the PATH swap doctor was clean and `stats`
worked, yet the live channel had no capture code to run.

Doctor's running-session entries are the tell: `build_commit: "unknown"`
with `repo: "other"` means the active channel is a vendored or host build,
not the checkout. Before expecting `metrics/*.jsonl` on a machine, resolve
what the hooks actually exec — `ATEAM_BIN`, any wrapper's target, the hook
configs — and bring that channel current too, or wait for a host release
carrying capture.

## Per working repo

4. Nothing required to start capturing. Optional: template-derived repos
   that track ateam-java can pull `main` for the docs, specs, and archived
   change.
5. Opt out (only where a repo must not record): set `"metrics_off": true`
   in `.ateam/state.json`. The switch is re-checked under the lock on every
   append, so flipping it mid-approval still wins.
6. The metrics files are tracked, not ignored. They appear as untracked
   `metrics/*.jsonl` and enter history through the project's normal commit
   workflow. Check the repo's `.gitignore` does not exclude `metrics/`.

## Verify (first session on each updated machine)

7. Run a session with at least one turn, then confirm:
   - `metrics/<session>.jsonl` exists carrying session-start, turn-start
     and turn-end events — identity and timing only, no prompt text, tokens,
     or cost.
   - `ateam stats` rolls it up per session.
   - Sessionless events (handoffs, unattributed approvals) land in
     `metrics/unkeyed-<hostname>.jsonl`.
   - Doctor probes record nothing.

## Notes

- The collector agent needs the repo alone — no machine access — which is
  the v0.2 design's point.
- A machine that updates late causes no harm: capture simply starts at its
  next session after the binary is current. Nothing breaks or backfills.
- macOS is a documented host; if a machine cannot build the updated
  checkout, stop and escalate rather than leaving a stale binary in place
  silently — a stale binary is exactly the gap that lost review round 6.
  See [[gotchas/go-openat-portability]] for the platform edge that round
  exposed.