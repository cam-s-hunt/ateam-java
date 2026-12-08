# Design: agy-review-alias-703

Drafted in the developer run: claude, opus (`claude-opus-5-5`), medium effort, at `6fac218`.

## Context

- `internal/review/compare.go:15` `ParseRunSpec` accepts a provider only through `supportedProvider` (`internal/review/policy.go:256`), which is `claude`, `codex` or `gemini`. Its callers: `cmd/ateam/review.go:73` (`--implementer`/`--reviewer` flags of compare, request and notify), `internal/review/gate.go:261`, `:728`, `:734`, `:829`, `internal/review/aiprecord.go:77`, `internal/review/recordcomment.go:69`.
- `supportedProvider` also validates policy tier entries (`internal/review/policy.go:233`); policy keys must stay `gemini` (owner scope on #703), so it cannot itself accept `agy`.
- `internal/review/gate.go:974-982`: every agent-name pattern (`gateAgent`, `gateModel`, `gateRunsRe`, `gateGroupRe`, `gateByRe`) is `claude|codex|gemini`. They feed `gateAgents` (`:1015`), `gateGroups` (`:1040`), `recordAgent` (`:1119`) and through them `gateIsRecord` (`:1109`), the `reviewed-by:` check at `:670` and the `cross_provider` "others" list at `:633`.
- Client names already alias: `internal/state/state.go:690` `normalizeAgentKey` maps `antigravity` to `agy`; `internal/hook/hook.go:432` reads both as `agy` (added in 9f11a42, #33).
- `docs/model-review.md:56` already tells an agy run to write `reviewed-by: gemini (...)`; nothing accepts `agy` there.
- `.agents/hosts/enjoy.toml` `[launch]` fills `{agent}` with the review name, so a gemini reviewer is launched as Enjoy provider `gemini`.
- `Judged-by:` is read only as a filled header line (`internal/state/approval.go:84`); no code reads an agent name from it, so issue scope item 1's `Judged-by:` needs no change.

## Goals / Non-Goals

- Goals: `agy` and `antigravity` are input aliases of `gemini` in every review reader; output stays `gemini`.
- Non-goals: a host-to-provider mapping layer; aliases in policy keys; the hook and state client names.

## Decisions

**D1. Where aliases are read (recommended: a).**
(a) One helper maps a lower-cased name to its review name (`agy`, `antigravity` → `gemini`); the five patterns add `agy|antigravity`, and each capture site (`gateAgents`, `gateGroups`, `recordAgent`) and `ParseRunSpec` pass the name through it. Cost: one helper, five pattern edits, four call sites. Blast radius: only text that names an alias as a whole word (the letter-or-digit boundary in `gateAgents` and `recordAgent` still applies). Forecloses nothing.
(b) Replace whole-word `agy`/`antigravity` with `gemini` in the line text before parsing. Cost: smaller. Blast radius: every finding that quotes the line shows `gemini` where the author wrote `agy`, and a text rewrite must repeat the boundary rules the patterns already hold. Forecloses quoting the author's own words.
(c) Only `ParseRunSpec`. Cheapest, but `reviewed-by: agy (...)` stays refused, failing #703's Definition of Done.
Adopter seam: a repository writing `gemini` sees no change; one writing `agy` stops getting a refusal. Doing nothing keeps agy runs refused unless the author knows to write `gemini`.

**D2. Where the rule is specified (recommended: a).**
(a) A new model-review Requirement *Antigravity names read as gemini*. Cost: one Requirement, three scenarios. Leaves the harness merge-check Requirement (`openspec/specs/harness/spec.md:699`, `:709`) naming `claude`, `codex`, `gemini`, which stays true as the canonical names.
(b) MODIFY the harness merge-check Requirement in place. Cost: a delta repeating a very long Requirement and its scenarios; any later edit to it conflicts with this one.
Adopter seam: none; specs are this repository's.

## Preserved behaviour

Policy validation, effort bands, eligible-reviewer output, every message text, the `cross_provider` "others" list (`gemini` stays the one name), and Enjoy's `{agent}` placeholder.

## Risks / Trade-offs

- A line such as `implemented-by: claude (opus, high) on branch agy/x` now names a second agent with no group and fails as ungrouped, as the same line with `gemini/x` does today. Risk is small: the lines name runs, not branches.
- `agy` written alongside `gemini` on one line dedupes to one agent, so two groups (`gemini (...)`, `agy (...)`) are two gemini runs, as intended.

## Migration Plan

None.

## Open Questions

None needing an owner ruling beyond D1 and D2's recommended options.
