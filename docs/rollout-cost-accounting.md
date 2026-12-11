# Rollout: engagement cost-accounting capture

Capturing usage events shipped in ateam-java `main` at `c0331d9`
(PR #13, approved record at `10a171e`): per-session `metrics/*.jsonl` event
log plus the `ateam stats` rollup. Capture is done by the `ateam` hook
binary on each machine; it writes into the working repo's `metrics/`
directory, which it creates on demand. **A working repo needs no code
change to start capturing** — the binary does the writing.

This file is the git-tracked delivery copy of the rollout runbook: the
working agents being updated do not use Spektacular, so the knowledge
store is not a delivery channel to their machines — the checkout they pull
is. The upstream entry lives in the repo-tier `ateam-java` Spektacular
knowledge store at `learnings/rollout-cost-accounting.md`, where
consultant and orchestrator workflows can search it.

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
   an empty rollup where no logs exist yet).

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
  See the knowledge entry `gotchas/go-openat-portability` for the platform
  edge that round exposed.