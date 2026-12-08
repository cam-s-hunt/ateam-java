# Context and token tooling

This page records each context- or token-reducing tool and Claude Code setting the owner reviewed (issue #3), where it
lives, and why. Checked on 2026-12-07 against the Claude Code docs at code.claude.com and Claude Code 2.1.339. These
tools change quickly: read the linked upstream docs before you depend on a flag named here.

| Item | Where it lives | `ateam init` writes it |
| --- | --- | --- |
| `ENABLE_TOOL_SEARCH` | Project `.claude/settings.json` `env` | Yes, `"true"` |
| LSP code-intelligence plugins | Project `enabledPlugins`, per language | No |
| Code Mode | Each person's user settings | No |
| rtk | Each person's machine | No |
| Context7 | Each person's machine | No |
| `CLAUDE_CODE_DISABLE_ADAPTIVE_THINKING` | Not adopted | No |
| `ENABLE_LSP_TOOL` | Not adopted | No |
| `CLAUDE_CODE_DIABLE_EXPLORE_INHERIT_CAP` | Not adopted | No |
| gortex | Not adopted | No |

## MCP tool search (`ENABLE_TOOL_SEARCH`)

When tool search is on, Claude Code loads MCP tool definitions on demand instead of putting all of them in context
at the start. `true` is already Claude Code's default. `ateam init` still writes `"env": {"ENABLE_TOOL_SEARCH":
"true"}` into a new `.claude/settings.json`, so the setting stays on if that default changes. Accepted values are
`true`, `false`, `auto`, and `auto:N`, where N (0 to 100) is the percentage of the context window that tool
definitions must use before search turns on. `ateam doctor --check` rejects any other value. An existing repository
keeps its preserved file; add the `env` block by hand if you want it. Codex and Gemini have no equivalent setting.
Source: [environment variables](https://code.claude.com/docs/en/env-vars).

## LSP code-intelligence plugins

A language-server plugin gives Claude go-to-definition, find-references and symbol lookup, which cost less context
than searching and reading whole files. Since Claude Code 2.0.74 the LSP tool is built in. Installing a plugin for
your language turns it on, and the plugin needs its language server binary on `PATH`. Project `enabledPlugins` turns a
plugin on for everyone who trusts the folder, but each person still installs it with `claude plugin install
<plugin>@claude-plugins-official --scope project`.

| Language | Plugin (`claude-plugins-official`) | Server binary |
| --- | --- | --- |
| Go | `gopls-lsp` | `gopls` (`go install golang.org/x/tools/gopls@latest`) |
| Python | `pyright-lsp` | `pyright-langserver` (`pyright` package) |
| Rust | `rust-analyzer-lsp` | `rust-analyzer` (rustup component) |
| Swift | `swift-lsp` | `sourcekit-lsp` (Swift toolchain) |
| TypeScript / JavaScript | `typescript-lsp` | `typescript-language-server` (npm) |
| Java | `jdtls-lsp` | `jdtls` (Eclipse JDT LS; needs a Java 21+ runtime) |

`ateam init` turns none of these on, because it does not detect a project's languages. If it turned on all six,
everyone missing one of the server binaries would get plugin errors at startup. This repository turns on `gopls-lsp`
and `typescript-lsp`. For a language the official set lacks, such as Svelte or Bash, the third-party
[Piebald-AI/claude-code-lsps](https://github.com/Piebald-AI/claude-code-lsps) marketplace has a plugin. That repository
has no licence file. Do not run the `npx tweakcc --apply` patch its README suggests: it modifies the installed Claude
Code binary. Source: [code intelligence](https://code.claude.com/docs/en/plugins/code-intelligence).

## Code Mode (`CLAUDE_CODE_EXPERIMENTAL_CODE_MODE`)

In Code Mode, Claude writes JavaScript that runs several tool calls together and returns only the result. Claude Code
ignores this variable in project and local settings. To turn it on, set it to `1` in your shell, in
`~/.claude/settings.json` `env`, or in a `--settings` file. It needs Claude Code v2.1.323 or later. Limits that matter
here:

- A `PreToolUse` hook that does not finish refuses the call. ateam's hooks do not use `PreToolUse`; rtk's hook does.
- Remote Control, Claude in Chrome and computer use are not available in a Code Mode session.
- A Code Mode session can be resumed only with Code Mode on.

Source: [Code Mode](https://code.claude.com/docs/en/code-mode).

## rtk

[rtk](https://github.com/rtk-ai/rtk) (checked: v1.3.0) is a hook that rewrites shell commands such as `go test`,
`git`, `./gradlew` and `mvn` so they print compact output. It supports Claude Code, Codex, Gemini and Antigravity.
Install the `oss` edition, which is licensed under Apache-2.0 only. The default edition adds a BUSL-1.1 pipeline
engine. Install it per machine, then run `rtk init -g` for Claude, with `--codex` or `--gemini` for those agents, or
`--agent antigravity`. Telemetry stays off until you opt in. `ateam init` does not install rtk.

**Evidence rule.** Verification evidence records the exact command and its exit status (protocol § 2 step 4).
Checked with rtk 1.3.0 (`oss`) on 2026-12-07, using a scratch copy of this repository with one test that always fails:

- `rtk go test ./internal/mutate` exited 1, as the raw run did. Its compact output still named the failing test and
  its assertion line, and gave an `rtk recall <id>` handle for the full output.
- `rtk task test:unit` passed the command through unchanged: exit 201 in both runs, and the same 50 output lines and
  17 failing tests.

So the exit status rtk reports can be recorded as evidence. When evidence quotes output, such as a mutation verdict or
a failure line, take it from `rtk bypass <command>` or `rtk recall <id>`, not from the compact summary.

## Context7

[Context7](https://github.com/upstash/context7) (MIT; checked: `@upstash/context7-mcp` 4.9.7) returns current library
documentation, which keeps out-of-date API guesses out of the context. Set it up per person with `npx ctx7 setup`,
which installs either a CLI plus a skill (no MCP) or its two-tool MCP server in your user settings. Use your own API key
and never commit it. With Claude Code's tool search on, the two tools load only when needed. Queries go to Upstash's
service, so ask about libraries only and never paste repository code. Context7 indexes OpenSensorHub as
`/opensensorhub/osh-core` and `/websites/opensensorhub`. Those track the latest code, so a pinned release's own source
wins where they differ.

## Not adopted

- **`CLAUDE_CODE_DISABLE_ADAPTIVE_THINKING`** affects only Opus 4.6 and Sonnet 4.6. It has no effect on any Claude
  model in `.agents/review-policy.json` (Opus 5.5, Sonnet 5.5, Haiku 4.5 and 5.5, Fable).
- **`ENABLE_LSP_TOOL`** is not documented. The LSP tool has been built in since Claude Code 2.0.74; a plugin turns it
  on.
- **`CLAUDE_CODE_DIABLE_EXPLORE_INHERIT_CAP`** does not exist under this spelling or as `…DISABLE…`. The nearest
  documented variables are `CLAUDE_CODE_DISABLE_EXPLORE_PLAN_AGENTS`, which turns off the built-in Explore and Plan
  agents, and `CLAUDE_CODE_SUBAGENT_MODEL` / `CLAUDE_CODE_SUBAGENT_EFFORT`, which set the model and effort for every
  subagent. The owner left it out (2026-12-07).
- **[gortex](https://github.com/zzet/gortex)** is not adopted (owner, 2026-12-07: "If gortex conflicts with ateam, then
  ignore gortex, ateam is our standard"). Its per-repository `gortex init` rewrites the `.mcp.json` and hook files
  `ateam doctor` checks. Its 100+ MCP tools also go against ateam's two-tool MCP budget.
