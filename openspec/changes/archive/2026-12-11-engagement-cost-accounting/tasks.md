# Tasks: engagement-cost-accounting

## 1. Approval

- [x] 1.1 Owner approved the proposal: Cameron S. Hunt (2026-12-10) at sha256:df083eeccf39 (premise `.agents/protocol.md:28` — approval digest over proposal.md, design.md and spec deltas; Hold removed through the normal approval flow).

## 2. Implementation

- [x] 2.1 D1/D2: new `internal/state/metrics.go` — append-only JSONL writer and reader at `.ateam/metrics.jsonl` (superseded by 4.2: per-session files under the tracked `metrics/` directory), appending under the existing lock (premise `internal/state/state.go:1779-1810,1816-1838`; `.ateam/` gitignored at `.gitignore:1-4`; off switch stored in existing state, no new config surface). Accept: AppendEvent appends one event under lock with O_APPEND; ReadEvents skips a corrupt trailing line without failing; unit tests cover append, read and lock contention.
- [x] 2.2 D3: turn-boundary events from the hooks — session-start and turn-end append `{ts,event,session,agent,branch,sha,mode,issue?}` when recording is on, issue only when a task lease exists (premise `internal/hook/hook.go:160-196,320-327`; Input fields `hook.go:21-29`; identity resolution `hook.go:145-147`; task lease `internal/state/tasklease.go:26-38`; latency budget `cmd/ateam/main.go:729-732`). Accept: a failing or slow append changes neither hook output nor exit status; disabled recording appends nothing; handler tests green.
- [x] 2.3 D3: approval and handoff events (premise board approval `internal/web/server.go:871-991`, stdout-only log `:977-978`; handoff writes `internal/hook/hook.go:296-309` and `internal/state/state.go:475-491`). Accept: a successful approval appends one event naming the change and approver; a handoff write appends one event carrying session, branch and checkpoint SHA; no new forge calls on either path.
- [x] 2.4 D5: `ateam stats` — one JSON object rolling events up per session (turn counts, durations, approvals, handoffs), empty non-null rollup when no log exists (premise dispatch switch with no stats case `cmd/ateam/main.go:66-106`; JSON report pattern `main.go:809-830`; usage must name every command `openspec/specs/harness/spec.md:2265`). Accept: `--help` exits 0 with no other effect; top-level usage names the command; a missing log prints an empty rollup and exits 0; no files written.
- [x] 2.5 D4: adoption-doc wording — the Spend row (`docs/adoption.md:236`) says ateam keeps a local, content-free timing/identity record with an off switch, records no tokens or cost, sets no budget, and nothing leaves the machine; the retired phrases (`internal/bootstrap/nobench_test.go:14`) stay absent from every scanned file. Accept: nobench tests pass unmodified; `task verify` green.

## 3. Close

- [x] 3.1 After the approving review record: apply the spec delta to `openspec/specs/harness/spec.md`, then archive this change to `openspec/changes/archive/2026-12-11-engagement-cost-accounting/` in one document-only commit (premise `Taskfile.yml:44-52`; `AGENTS.md:92,103`). Accept: `task spec:check` passes before and after; the archive commit is document-only. Done 2026-12-11: delta applied to canonical (MODIFIED block byte-identical to the delta; ADDED requirements appended at the spec tail); `task spec:check` green before and after (sole pre-existing SvelteKit 93-word warning).

## 4. Amendment v0.2

Version-controlled event storage: a separate collecting agent gathers usage statistics from the repository alone and never connects to working machines. Tasks 2.1–2.5 completed under v0.1; 4.2 supersedes their storage location.

- [x] 4.1 Owner re-approved the amended proposal: Cameron S. Hunt (2026-12-11) at sha256:5a82b1061cea, recorded on `proposal.md` over the amended documents (v0.1 record: sha256:df083eeccf39, 2026-12-10).
- [x] 4.2 D1 rework: `internal/state/metrics.go` routes each event to `metrics/<session>.jsonl` under the tracked `metrics/` directory; sessionless events append to `metrics/unkeyed-<hostname>.jsonl`; `ReadEvents` globs `metrics/*.jsonl` and merge-sorts by timestamp; no legacy `.ateam/metrics.jsonl` fallback (nothing shipped). `ateam stats` usage text names the `metrics/` directory. Accept: hooks and web handlers write unchanged apart from path routing; tests cover per-session routing, the sessionless bucket, directory read with merge sort, and all existing behaviours at the new paths.
- [x] 4.3 D5/adoption wording: the `docs/adoption.md` Spend row describes version-controlled per-session timing/identity events in `metrics/`, committable only inside the project's own repository and readable by collection agents from the repo alone; spec-delta scenarios already amended in 4.1. Accept: nobench tests pass unmodified; wording carries no retired phrase.
- [x] 4.4 `task verify` green on a clean tree.