# Design: context-tooling-3

Drafted by the read-only design role: provider `anthropic`, model `claude-opus-5-5`. Repository claims opened at
`e271c98`; Claude Code claims read from code.claude.com `.md` pages on 2026-12-07 against installed Claude Code
2.1.339; third-party claims from each project's README at its default branch the same day.

## Context

- **Generated settings.** `internal/bootstrap/templates.go:3-4` `claudeSettingsJSON` opens with `autoCompactWindow:
  500000`, mapped at `:494` to `.claude/settings.json`; this repository's `.claude/settings.json` is byte-identical
  to it today, by convention, not by a test. `internal/bootstrap/mcp.go:171-186` `checkContextConfigs` validates
  `autoCompactWindow`. Spec: `openspec/specs/harness/spec.md:678-691` *Default client context compaction limits*.
  Parity table row: `templates.go:476`, `.agents/README.md:22`.
- **ateam's hooks** are `SessionStart`, `UserPromptSubmit`, `PreCompact`, `Stop` (`.claude/settings.json`); none is
  `PreToolUse`, so Code Mode's hook limit does not touch them. rtk's Claude hook does rewrite shell commands.
- **Claude Code docs.**
  - `env-vars`: `ENABLE_TOOL_SEARCH`: "Unset or `true` defers MCP tools … `auto` … `auto:N` … `false` loads all
    tools upfront."
  - `env-vars`: `CLAUDE_CODE_DISABLE_ADAPTIVE_THINKING` applies to "Opus 4.6 and Sonnet 4.6"; "no effect on Fable
    models, Sonnet 5 and later, Haiku 5.5, or Opus 4.7 and later".
  - `settings-reference` § *Variables Claude Code ignores in `env`*: Code Mode is set "from your shell, user settings,
    or a `--settings` file, and not from managed, project, or local settings". `code-mode`: needs v2.1.323+.
  - `plugins/code-intelligence`: official plugins `gopls-lsp`, `pyright-lsp`, `rust-analyzer-lsp`, `swift-lsp`,
    `typescript-lsp`, `jdtls-lsp`, each needing its server binary. Project `enabledPlugins` enables but does not
    install. `ENABLE_LSP_TOOL` and any `*EXPLORE_INHERIT_CAP*` appear on no page.
- **Model tiers.** `.agents/review-policy.json` lists Claude `opus`, `claude-opus-5-5`, `fable`, `sonnet`,
  `claude-sonnet-5-5`, `haiku`, `claude-haiku-4-5`. Haiku 4.5 has no adaptive reasoning, so the switch does nothing
  there either.
- **rtk** v1.3.0: `rtk init -g` (Claude), `--codex`, `--gemini`, `--agent antigravity`; hook rewrites shell
  commands; `rtk bypass <cmd>` runs a command raw; `oss` edition is Apache-2.0 only.
- **gortex** v0.64.12: `gortex init` (per repo) writes `.mcp.json` and hooks; 100+ MCP tools. Not adopted (D7).
- **Context7** (`upstash/context7`, MIT, `@upstash/context7-mcp` 4.9.7): `npx ctx7 setup` installs a CLI-plus-skill
  or MCP mode; remote MCP `https://mcp.context7.com/mcp` with a per-person API key; two MCP tools
  (`resolve-library-id`, `query-docs`). Its search returned `/opensensorhub/osh-core` and `/websites/opensensorhub`,
  both updated 2026-12-01.
- **Piebald-AI/claude-code-lsps**: marketplace with plugins the official set lacks (`svelte-lsp`,
  `bash-language-server`, …); the repository has no licence file; its README suggests `npx tweakcc --apply`.

## Goals / Non-Goals

- Goal: each listed item lands where it takes effect, or is recorded with the reason it does not.
- Non-goals: as in `proposal.md`.

## Decisions

### D1. Variables in the generated project settings
- **(a) `env.ENABLE_TOOL_SEARCH: "true"` only, doctor validates `true|false|auto|auto:N` with N 0–100
  (recommended).** Cost: one template line, one branch in `checkContextConfigs`, tests. Blast radius: new
  repositories' `.claude/settings.json`; preserved files are not rewritten (existing Requirement).
- **(b) All five as given.** Two are ignored or inert in a project file, two are undocumented. Readers would take
  them as working settings.
- **Adopter seam:** nothing to do; an existing repository adds the line by hand if it wants it.

### D2–D4. Per-person, inert and unknown variables
- Code Mode goes in `~/.claude/settings.json` per person (doc only). Adaptive thinking and `ENABLE_LSP_TOOL` are
  documented as omitted, with the doc quotes above. The Explore variable waits for the owner ruling in the proposal.

### D5. LSP plugins
- **(a) Docs table plus this repository's `enabledPlugins` for `gopls-lsp@claude-plugins-official` and
  `typescript-lsp@claude-plugins-official` (recommended).** This repository's settings then differ from the
  template, which no test forbids (checked by task 2.1). The `jdtls-lsp` entry for OSH nodes belongs to the
  `osh` profile in `java-osh-1` and is noted there as a follow-up, not done here.
- **(b) Template enables all six.** Missing binaries show plugin errors for every adopter.
- **(c) Piebald first.** No licence file; third-party; adds the `tweakcc` suggestion. Kept as a fallback only.

### D6. rtk
- **(a) Optional per-machine tool in `docs/context-tooling.md` (recommended).** `oss` edition. Evidence rule:
  commands whose output is recorded as verification evidence run raw (`rtk bypass task verify`) unless a run shows
  rtk keeps the exit status and every failure line (task 3.2 checks this once).
- **(b) Wire it into `ateam init`.** Adds a third-party binary and global edits to a command that writes project
  files only.

### D7. gortex: owner ruling, not adopted. Recorded in the guide with the two conflicts.

### D8. Context7
- **(a) Per-person, user scope (recommended).** Cost: a guide section and one line in the `java-osh-1` skill.
  Blast radius: none in generated files. Two tools fit ateam's small-MCP stance; on Claude, tool search defers them.
- **(b) Project `.mcp.json` entry.** Keyless shared rate limit; changes an ateam-managed file in every adopter.
- **Adopter seam:** a person who skips it loses nothing ateam checks; agents fall back to web search and source.

## Risks / Trade-offs

- All four projects move fast; the guide names the versions read and links upstream docs rather than copying flags.
- rtk compression of test output can drop lines a reviewer needs; the evidence rule covers recorded runs only.
- Tool search does not exist on Codex or Gemini; gortex's tool count costs them context on every turn.

## Migration Plan

None. Existing repositories keep their preserved `.claude/settings.json`.

## Open Questions

- **Owner ruling: D4**, meaning of the Explore variable. Recommended: (a) omit until named.
