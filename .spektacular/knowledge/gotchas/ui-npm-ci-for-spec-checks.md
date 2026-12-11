---
tags: [spec, npm]
---

# Spec checks need `npm ci` inside ui/ on a fresh checkout

`ui/node_modules` is not committed, and `task test-spec` / `task verify` fail with
"typescript is not installed for ui/e2e/board.spec.ts: run npm ci in ui" until dependencies
are installed. Any fresh clone or new worktree therefore needs `npm ci` run inside `ui/`
before the spec checks pass — this is a setup step, not a code failure. (The npm esbuild
postinstall warning during `npm ci` is benign: tsc, vitest and svelte-check install and the
checks pass anyway. For repos that cannot build from tracked files alone, declaring
`worktree_setup` in `repo.yaml` makes the registry run this automatically per worktree.)