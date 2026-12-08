# Tasks: context-tooling-3

## 1. Approval

- [x] 1.1 Owner approves `proposal.md` and `design.md`: Cameron S. Hunt, 2026-12-07, "I approve PRs 2 and 4", at sha256:7b8a3711f790; recommended options accepted, so D4 is (a): the Explore variable is omitted.

## 2. Generated settings

- [x] 2.1 D1: add `"env": {"ENABLE_TOOL_SEARCH": "true"}` to `claudeSettingsJSON` (premise: `internal/bootstrap/templates.go:3-4`) and validate it in `checkContextConfigs` (premise: `internal/bootstrap/mcp.go:171-186`): accept `true`, `false`, `auto`, `auto:N` with integer N 0–100; report `.claude/settings.json: env.ENABLE_TOOL_SEARCH must be true, false, auto or auto:N (0-100)`. Accept: table test with `true`, `auto:5`, `auto:0`, `auto:100` passing and `yes`, `auto:`, `auto:101`, `auto:5.5`, a number passing as JSON number failing; mutation widening the range gives `detection`. Generated checks: not used; the grammar is four literal forms plus one bounded integer, covered at both bounds and just past them.
  Evidence: `claudeSettingsJSON` writes `env.ENABLE_TOOL_SEARCH: "true"`; `validToolSearch` in `internal/bootstrap/mcp.go`; `TestClientContextCompactionLimits` asserts the env holds only that key and adds 10 cases (`false`, `auto`, `auto:0`, `auto:100` pass; `auto:101`, `auto:`, `auto:-1`, `auto:5.5`, `yes`, JSON `true` fail). `task mutate:check` (`-expect mcp_test.go:429`): range widened to 101 → `detection`; non-string accepted → `detection`; digit-only check removed → `detection`. Generated checks: not used, as planned.
- [x] 2.2 D1, D5: this repository's `.claude/settings.json` gets the same `env` plus `enabledPlugins` for `gopls-lsp@claude-plugins-official` and `typescript-lsp@claude-plugins-official`. Confirm no test requires it to equal the template (premise: none found by `grep claudeSettingsJSON internal/bootstrap/*_test.go`). Accept: `ateam doctor --check` green; with `gopls` and `typescript-language-server` on `PATH`, `claude --debug` shows both plugins loaded and no ignored-variable warning.
  Evidence: `.claude/settings.json` carries the `env` block and `enabledPlugins` for both plugins; no test ties it to the template. Installed `gopls` 0.24.0 and `typescript-language-server` 6.1.0 on PATH and both plugins at project scope; `claude -p --debug-file` logged `ENABLE_TOOL_SEARCH=true, result=true`, `getAllLspServers returned 2 server(s)`, and no ignored-variable line.

## 3. Guide

- [x] 3.1 `docs/context-tooling.md`: one section per item (D1–D8) giving where it lives (project, per-person user settings, not adopted), the command, the version read, the upstream doc link, and the reason for each omission. Link it from `docs/adoption.md` and add a row under the parity table (`.agents/README.md:22`, `internal/bootstrap/templates.go:476`).
  Evidence: `docs/context-tooling.md`; `docs/adoption.md` § Context and token tooling; `MCP Tool Search` row in `.agents/README.md` and the template parity table.
- [x] 3.2 D6 evidence check: on this repository, run `task verify` once raw and once through rtk (`oss` edition) with one test deliberately failing in a scratch copy; record whether exit status and the failing test's lines match. Write the result into the guide's evidence rule.
  Evidence: rtk 1.3.0 `oss` (checksum verified), scratch clone with one always-failing test: `rtk go test` exit 1 = raw, failing test and assertion line kept; `rtk task test:unit` passed through unchanged (exit 201 both, 50 lines, same 17 failing tests). Written into the guide's evidence rule.
- [x] 3.3 D8: add a follow-up note to `java-osh-1` task 3.2 naming `/opensensorhub/osh-core` and `/websites/opensensorhub` and the "tag wins" rule; do not edit that change's approved text.
  Evidence: `java-osh-1` task 3.2d added on its branch (`8dd1335`); its approval digest is unchanged.

## 4. Verify and close

- [x] 4.1 `task verify` and `ateam doctor --check` green; evidence recorded here.
  Evidence: `task verify` exit 0 at `047a3f0` on a clean tree (after `npm ci` in `ui/`); `ateam doctor --check` exit 0, `"violations": []`.
- [x] 4.2 After the approving review record (codex gpt-6-astra high, APPROVE at 45c4ac8): apply the spec delta, archive this change in a document-only commit, and arm auto-merge.
