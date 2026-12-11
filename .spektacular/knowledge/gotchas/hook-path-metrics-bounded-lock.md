---
tags: [ateam, metrics, go]
---

# Hook-path writes never take the state lock unbounded

Everything the hook process does is held to a 100ms hard ceiling — and that ceiling is measured, not enforced by a timer: `ateam doctor` times hook execution, warns above the 10ms target budget (`hookLatencyBudgetUs`) and fails `--check` above 100ms (`hookLatencyMaxUs`). A hook that blocks delays the agent's own output and trips the check, so cost-accounting appends are best effort by design. Within an append, only the state-lock acquisition is bounded: `state.AppendEvent` waits at most `metricsLockBudget` (50ms) for the lock and skips the event with `ErrMetricsLockBusy` rather than waiting on a lock held longer. Once the lock is held, the append's own work — the off-switch state read and the metrics file write — is not separately bounded; it is fast local I/O, but it adds to the hook's total latency that doctor measures. Hook-path callers drop the error entirely — a failing or skipped append never changes a hook's output or exit status.

Why it surprises: `WithLock`-style acquisition everywhere else in `internal/state` blocks until the lock is free, and the metrics log shares that same `state.lock` file. New writers on the hook path that reach for the plain blocking lock, or that surface append errors to the user, break the latency contract.

What to do instead: on any path a hook can reach, append through `state.AppendEvent` — the 50ms budget covers lock acquisition only, so keep the append's own work minimal — and ignore its error; if a caller genuinely needs to know the event landed, it must be off the hook path. The authoritative off-switch re-check (`metrics_off`) already runs under the lock inside `appendEventUnderLock`, so a disable that lands mid-write is always observed — do not re-implement that check at the call site.