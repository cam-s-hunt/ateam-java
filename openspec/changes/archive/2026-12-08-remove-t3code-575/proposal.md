# Proposal: remove-t3code-575
Approved-by: cglusky (2026-12-08) sha256:f3ed2f3910a7

## Track

`design`: it deletes the gate file `.agents/hosts/t3code.toml`, removes a `harness` Requirement, and touches two capabilities (`harness`, `model-review`). See `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Everything ateam has that exists only for T3 Code goes, in one pull request** (D1). Inside a T3 Code thread, ateam no longer recognises the host: a review request falls through to the herdr, Enjoy or plain-terminal behaviour, the T3 reviewer launch file is gone, and pickup and handoff stop drawing their T3 card. Nothing changes on Enjoy, the herdr app, the herdr CLI or a plain terminal. Because the launch file is a gate file, the pull request needs your gate approval at the end.
- **Pickup keeps naming the owner of a worktree whose branch has no agent prefix** (D2). That lookup was added for T3 Code's branches but works for any branch a person or host made by hand, so only its T3 wording and examples change.
- **Repositories that already adopted ateam are told, not cleaned up** (D3). Refreshing them with `ateam init` drops the T3 paragraph from their pickup and handoff skills; a leftover T3 card file or launch file is left in place, harmless, and the host guide says it can be deleted. No new check or removal command is added.

## Why

Owner decision on #575, 2026-12-06: "remove T3 Code support for MVP. Supported hosts for MVP are Enjoy and the herdr app, on GitHub and Gitea." T3 Code was run live once (2026-11-07, Claude only) and every host change since has had to reason about it unrun.

## What Changes

1. `detectHost` drops the `T3CODE_THREAD_ID` case and its `return_to`; tests lose their T3 rows.
2. Delete `.agents/hosts/t3code.toml` (gate file) and `.agents/skills/handoff/t3-card.html` with its embed, template entry, card paragraph and tests.
3. Claim rule (`AGENTS.md`, `.agents/protocol.md`, bootstrap protocol templates): drop "T3 Code" and the `t3/<topic>` clause.
4. Docs: remove the T3 Code section and table rows from `docs/hosts.md`, the mentions in `README.md`, `docs/adoption.md`, `docs/daily-use.md`, and the coordinate skill's launch list; add one line saying T3 Code support was removed in this release and leftover files can be deleted.
5. Spec deltas: remove *T3 Code in-thread confidence card*; reword four Requirements that name T3.

## Scope & Non-Goals

- **In-bounds:** the files named in `design.md` § Context and `tasks.md`.
- **Non-goals:** archived OpenSpec changes (history stays as written); a doctor warning or init cleanup for leftover T3 files; #574's host support-level table (it will no longer list T3 Code); any change to Enjoy, herdr or herdr-cli behaviour.

## Definition of Done

- `git grep -i -E 't3 ?code|t3code|T3CODE|t3-card|t3card'` outside `openspec/changes/archive/` matches only the one removal note in `docs/hosts.md`.
- `TestDetectHost`: `T3CODE_THREAD_ID` alone selects `cli`; with `HC_TERMINAL_ID` it selects `herdr`. `task mutate:check` `detection` with the T3 case restored.
- `task verify`, `ateam doctor --check` green; the owner's `gate-change-approved` at the final head; change archived per the Close rule.
