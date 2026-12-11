---
tags: [lint, go]
---

# revive caps functions at 80 statements; the hook and approve handlers sit at the ceiling

`revive.toml` sets `function-length` to 80 statements, and `task lint` runs revive with
`-set_exit_status`, so any function over the cap fails the lint gate and CI. The long-running
`handle` function in `internal/hook/hook.go` and `handleOpenSpecApprove` in
`internal/web/server.go` are already near 80 statements, so adding new logic inline — even a
few lines — tips them over and fails lint even though the change is behaviorally correct.

The working pattern: extract behavior-preserving helpers (the session-start scan in the hook,
the three-file read loop and the metrics append in the approve handler) and keep the new
call-site to one statement. Do this extraction *before* adding new logic when touching these
two functions, not as a lint-failure cleanup afterwards.