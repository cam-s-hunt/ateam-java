# Proposal: context-tooling-3
Approved-by: Cameron S. Hunt (2026-12-07) sha256:7b8a3711f790

## Track

`design`: changes the generated `.claude/settings.json` every adopting repository receives and adds a `harness` Requirement. No gate file. `design.md` holds the doc checks and options.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **D1. New repositories get MCP tool search pinned on** (recommended (a)). `ateam init` writes the tool-search switch into the project's Claude settings, and `ateam doctor` rejects a value Claude Code would not accept. It is already Claude Code's default; writing it keeps large tool servers deferred if that default changes. (b) write all five variables you listed: three would do nothing in a project file (see D3, D4).
- **D2. Code Mode is a per-person opt-in, documented, not committed** (recommended). Claude Code ignores this switch in project settings, so the guide shows it in each person's own user settings, with its limits: an unfinished tool hook refuses the call, and some features (Remote Control, Chrome, computer use) are unavailable.
- **D3. Two of your variables are left out, with the reason written down** (recommended). The adaptive-thinking switch has no effect on any Claude model ateam's review tiers list today (Opus 5.5, Sonnet 5.5, Haiku 5.5, Fable). The LSP-tool switch is undocumented: the LSP tool has been built in since Claude Code 2.0.74, and installing a language plugin is what turns it on.
- **D4. The Explore "inherit cap" variable does not exist; you choose what it should mean** (owner ruling; recommended (a)). (a) leave it out until you name the behaviour you wanted. (b) turn off the built-in Explore and Plan helpers entirely. (c) set the model or effort every helper agent uses (`CLAUDE_CODE_SUBAGENT_MODEL` / `CLAUDE_CODE_SUBAGENT_EFFORT`).
- **D5. Language plugins are listed per language; this repository turns on Go and TypeScript** (recommended (a)). The guide maps each language to its official Claude Code plugin (Go, Python, Rust, Swift, TypeScript, Java), with the third-party Piebald marketplace for languages the official set lacks, such as Svelte and Bash. `ateam init` turns none on, since it does not know a project's languages. (b) `ateam init` turns all six on: every adopter without, say, the Swift server binary sees plugin errors at startup.
- **D6. rtk is an optional, per-machine install** (recommended (a)). The guide gives its Apache-2.0 `oss` edition and its one-line setup for Claude, Codex, Gemini and Antigravity. It warns that verification evidence (`task verify`, mutation runs) is recorded from uncompressed output. (b) `ateam init` installs and configures rtk: it would add a third-party binary and edit each person's global agent settings.
- **D7. gortex is not adopted** (owner ruling 2026-12-07: "If gortex conflicts with ateam, then ignore gortex, ateam is our standard"). It conflicts: its per-repository setup rewrites the MCP and hook files `ateam doctor` checks, and its 100+ tools work against ateam's two-tool MCP budget. The guide records this decision so no one adds gortex later without knowing.
- **D8. Context7 is an optional, per-person documentation source** (recommended (a)). The guide shows its command-line-plus-skill setup, or its two-tool MCP server registered in each person's user settings with their own API key, never committed. The OSH driver skill (change `java-osh-1`) names the OpenSensorHub libraries Context7 indexes and says the `v2.0.5` source wins where they differ, since Context7 indexes the latest code. Queries go to Upstash's service, so the guide says to send library questions only, not repository code. (b) commit a Context7 entry to every project's MCP file: it shares one rate limit with no key, and changes a file `ateam doctor` checks.

## Why

Issue #3: the owner asked that these tools and settings, and Context7, be captured where appropriate. Checked against code.claude.com docs and Claude Code 2.1.339; findings in the issue.

## What Changes

- `internal/bootstrap/templates.go` `claudeSettingsJSON`: `env.ENABLE_TOOL_SEARCH`; `internal/bootstrap/mcp.go` `checkContextConfigs`: value check.
- `.claude/settings.json` (this repository): same `env`, plus `enabledPlugins` for `gopls-lsp` and `typescript-lsp`.
- `docs/context-tooling.md` (new), linked from `docs/adoption.md` and the `.agents/README.md` parity table.
- Spec delta on `harness`.

## Scope & Non-Goals

- **In-bounds:** the files above.
- **Non-goals:** gortex (D7); installing rtk, Context7, language servers or plugins from `ateam init`; `tweakcc` (it patches the Claude Code binary); rtk's BUSL-licensed pipeline engine and proxy; Codex and Gemini equivalents of tool search; measuring token savings (ateam measures nothing itself).

## Definition of Done

- Template and doctor check covered by tests with literal values; the value check shown able to fail by `task mutate:check` (`detection`).
- In a scratch repository: `ateam init` output contains the `env` block, and `claude --debug` shows no ignored-variable warning for it. This repository loads both LSP plugins with `gopls` and `typescript-language-server` on `PATH`.
- `task verify` and `ateam doctor --check` green; change archived per the Close rule.
