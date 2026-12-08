# Proposal: redteam-fixes-11
Approved-by: cam-s-hunt (2026-12-08) sha256:1b0b5a422fab

## Track

`design`: it adds Requirements in three capabilities (`test-attribution`, `harness`, `model-review`) and changes what `task verify` and `ateam doctor --check` accept. See `design.md`.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **A `.gitmodules` entry hides a folder only when it is a real submodule checkout** (D1). `ateam test-spec` and `ateam state debt` skip a listed path only if it holds a `.git` entry, and ignore entries that point outside the repository. Listing an ordinary folder in `.gitmodules` no longer hides its tests from the merge gate. Nothing new runs in the hook.
- **The Java scanner follows two more Java lexical rules** (D2). A lone carriage return ends a `//` comment, and invisible "identifier-ignorable" characters inside an annotation name are ignored. Both forms compile with `javac` and currently let an uncited test pass. Unicode escapes stay undecoded and documented.
- **Every review request checks its return target** (D3). A `return_to` from `--return-to` or from the host (such as `T3CODE_THREAD_ID`) must match the session grammar before ateam builds a launch command, not only on a re-review. Values starting with `-` are rejected everywhere the grammar applies. A host that hands ateam a malformed id now gets exit 2 instead of a command.
- **Dropping the `osh` profile while its skills remain fails `ateam doctor --check`** (D4), naming each skill. This is the same as T3 profile drift. Doctor never deletes anything.
- **The Claude pre-compact hook stops sending output Claude Code rejects** (D5). It still saves the checkpoint, and prints what an event with no context prints. Session start after compaction already restores the handoff. Codex, Gemini and Antigravity output is unchanged.

## Why

On 2026-12-08, an adversarial review (Codex gpt-6-astra, high) of the fork's additions at PR #10's head `212b31f` confirmed seven findings. The owner also saw the pre-compact error in this session. Owner, 2026-12-08: "Do all three things", which accepts the follow-up PR for the findings and the pre-compact hook.

## What Changes

1. `internal/testspec/check.go` `Submodules`: keep a path only when `<root>/<path>/.git` exists and the path stays inside the root. `internal/state/shortcut.go` shares it.
2. `internal/testspec/java.go`: a carriage return ends a line comment, and CR-only line endings count as lines. Annotation names drop identifier-ignorable runes. Comment attachment appends, then reverses once (the quadratic prepend, finding 4).
3. `cmd/ateam/reviewlaunch.go`: validate `spec.ReturnTo` on every request. The `sessionID` grammar rejects a leading `-`.
4. `internal/bootstrap/profiles.go`: doctor reports leftover profile skills when the settings drop the profile.
5. `internal/hook/hook.go`: Claude `PreCompact` returns the empty output.
6. `internal/testspec/java_test.go`: the fuzz test gets an independent lexical oracle and asserts discovery counts (finding 6).
7. Generated instructions (`internal/bootstrap/templates.go`, `docs/adoption.md`): the Java recipe link becomes a full URL to this fork's guide, and the supported-language summary names Java (finding 7, and the PR #10 review).

## Scope & Non-Goals

- **In-bounds:** the files above, their tests, and the docs that describe them.
- **Non-goals:**
  - adding files to the gate-file list (owner, 2026-12-08: leave it);
  - intercepting T3's destructive git actions;
  - rejecting duplicate JSON keys in `.agents/ateam.json`;
  - decoding Java Unicode escapes;
  - upstreaming.

## Definition of Done

- Each finding has a test that fails before its fix: the adversarial review's reproductions plus the scenarios in the deltas. Mutation checks (`ateam mutate`) on D1–D5 report `detection`.
- `task verify` and `ateam doctor --check` are green.
- An approving `reviewed-by:` from codex (gpt-6-astra, high).
- The change is archived per the Close rule.
- The owner's `gate-change-approved` is at the final head, if a gate file is touched.
