# Proposal: agy-review-alias-703
Approved-by: coby (2026-12-07) sha256:067ce1911522

## Track

`design`: it adds a spec Requirement and touches gate files (`internal/review/`, `.agents/hosts/enjoy.toml`).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **D1. Where the other names are read** (recommended: at each place the review code finds an agent name). A run, a pull request's `implemented-by:` or `reviewed-by:` line, or a review record that names Antigravity, by either of its two names, is read as gemini everywhere a gemini name is read today, and every message still says gemini. The other option rewrites the names in the text before reading it, which is shorter but changes the text quoted back in findings.
- **D2. Where the rule is written down** (recommended: a new Requirement in the model-review spec). The merge-check Requirement in the harness spec stays as it is and the new one says the other names count as gemini. The other option rewrites that long Requirement's sentence in place.

## Why

#703: an Antigravity (`agy`) run uses Gemini models, so in review it is a gemini run, but nothing says so. `agy:` or `antigravity:` run arguments and `reviewed-by: agy (...)` lines are refused, and the Enjoy host launches a gemini reviewer as provider `gemini`, while Enjoy lists Gemini models only under `antigravity`.

## What Changes

1. `internal/review`: run arguments and record lines read `agy` and `antigravity` as `gemini` (D1). Policy keys, effort bands and all output stay `gemini`.
2. `.agents/hosts/enjoy.toml` `[launch]`: one clause saying a gemini run starts with Enjoy provider `antigravity`.
3. `docs/model-review.md`: one sentence that `agy` and `antigravity` are read as `gemini`.
4. Spec delta: a model-review Requirement (D2).

## Scope & Non-Goals

- **In-bounds:** the files above and their tests.
- **Non-goals:** a host-to-provider mapping layer (`// shortcut:` it if a second host appears); policy keys or effort bands named `agy`; the `Judged-by:` line, which names no agent the code reads; Enjoy's `list_agents` (#641).

## Definition of Done

- `agy:` and `antigravity:` runs parse to the same run as `gemini:`, rank the same and count as the same agent under `cross_provider`; an unknown name is still refused. Mutation `detection`.
- A record line naming `agy` or `antigravity` passes the gate exactly where the same line naming `gemini` does.
- `ateam review request --dry-run` under the Enjoy host names provider `antigravity` for a gemini reviewer.
- `task verify` and `ateam doctor --check` green.
