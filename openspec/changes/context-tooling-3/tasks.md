# Tasks: context-tooling-3

## 1. Approval

- [x] 1.1 Owner approves `proposal.md` and `design.md`: Cameron S. Hunt, 2026-12-07, "I approve PRs 2 and 4", at sha256:7b8a3711f790; recommended options accepted, so D4 is (a): the Explore variable is omitted.

## 2. Generated settings

- [ ] 2.1 D1: add `"env": {"ENABLE_TOOL_SEARCH": "true"}` to `claudeSettingsJSON` (premise: `internal/bootstrap/templates.go:3-4`) and validate it in `checkContextConfigs` (premise: `internal/bootstrap/mcp.go:171-186`): accept `true`, `false`, `auto`, `auto:N` with integer N 0–100; report `.claude/settings.json: env.ENABLE_TOOL_SEARCH must be true, false, auto or auto:N (0-100)`. Accept: table test with `true`, `auto:5`, `auto:0`, `auto:100` passing and `yes`, `auto:`, `auto:101`, `auto:5.5`, a number passing as JSON number failing; mutation widening the range gives `detection`. Generated checks: not used; the grammar is four literal forms plus one bounded integer, covered at both bounds and just past them.
- [ ] 2.2 D1, D5: this repository's `.claude/settings.json` gets the same `env` plus `enabledPlugins` for `gopls-lsp@claude-plugins-official` and `typescript-lsp@claude-plugins-official`. Confirm no test requires it to equal the template (premise: none found by `grep claudeSettingsJSON internal/bootstrap/*_test.go`). Accept: `ateam doctor --check` green; with `gopls` and `typescript-language-server` on `PATH`, `claude --debug` shows both plugins loaded and no ignored-variable warning.

## 3. Guide

- [ ] 3.1 `docs/context-tooling.md`: one section per item (D1–D8) giving where it lives (project, per-person user settings, not adopted), the command, the version read, the upstream doc link, and the reason for each omission. Link it from `docs/adoption.md` and add a row under the parity table (`.agents/README.md:22`, `internal/bootstrap/templates.go:476`).
- [ ] 3.2 D6 evidence check: on this repository, run `task verify` once raw and once through rtk (`oss` edition) with one test deliberately failing in a scratch copy; record whether exit status and the failing test's lines match. Write the result into the guide's evidence rule.
- [ ] 3.3 D8: add a follow-up note to `java-osh-1` task 3.2 naming `/opensensorhub/osh-core` and `/websites/opensensorhub` and the "tag wins" rule; do not edit that change's approved text.

## 4. Verify and close

- [ ] 4.1 `task verify` and `ateam doctor --check` green; evidence recorded here.
- [ ] 4.2 After the approving review record: apply the spec delta, archive this change in a document-only commit, and arm auto-merge.
