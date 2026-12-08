# Design: redteam-fixes-11

## Context

Opened in this run on branch `claude/redteam-fixes` (based on PR #10's head `212b31f`):

- Submodules: `internal/testspec/check.go:80` `Submodules` reads `path =` values from root `.gitmodules` and trusts them; `check.go:142` skips each one in the walk. `internal/state/shortcut.go:77,86` reuses it for the debt scan. Added in `2a9d3be` (PR #2).
- Java lexer: `internal/testspec/java.go:298` `lexJava`. `:304` counts lines by `\n` only. `:316` ends a `//` comment at `\n` only, so a lone `\r` leaves the next line inside the comment. `:351` builds identifiers from letters, digits, `_` and `$`, so U+200C splits `@Te‌st` into two tokens and the annotation is not `Test`.
- Attachment: `java.go:116` prepends each comment by copying the slice (quadratic).
- Fuzz oracle: `internal/testspec/java_test.go:120` `TestJavaFailsClosed` and `:146` `FuzzJavaLexer` check only the shape of returned declarations; a newline-in-literal mutant survived.
- Return target: `cmd/ateam/reviewlaunch.go:250` takes `--return-to`, `:109` `hostOrExit` supplies the host's (for T3, `T3CODE_THREAD_ID`), and `:260` checks it against `:562` `sessionID` only under `--reviewer-session`. The grammar allows a leading `-`.
- OSH drift: `internal/bootstrap/profiles.go:62` `expectedSkills` adds profile skills only while named, so leftovers are ignored. `:132` `checkT3Profile`, wired at `internal/bootstrap/bootstrap.go:254`, is the T3 equivalent.
- Pre-compact: `internal/hook/hook.go:318` builds `PreCompact` output with `hookSpecificOutput`. `:463` already special-cases Codex (#519). Claude Code rejected that output in this session (schema lists no `PreCompact`). Its docs say PreCompact stdout becomes compaction instructions, and `systemMessage` is discarded. Tests: `internal/hook/hook_test.go:108,379,791,983`.
- Generated text: `internal/bootstrap/templates.go:180,290` emit `see #java-repositories`, which no generated file contains; `:335` omits Java from the supported-language summary.

## Goals / Non-Goals

**Goals:** close the seven confirmed findings and the pre-compact error, with a failing-first test for each.

**Non-Goals:**
- more gate files (owner: leave the list);
- T3 git-action interception;
- duplicate JSON keys;
- Java Unicode-escape decoding;
- upstreaming.

## Decisions

**D1. What proves a submodule.**
- (a) *Recommended:* the listed path holds a `.git` entry (git writes a `.git` file in each submodule checkout, and git cannot commit a `.git` entry), and the path stays inside the root. Cost: one `os.Lstat` per entry, still no process, so the hook budget holds.
- (b) Read gitlinks from the index with `git ls-files -s`. Exact, but it adds a process to the debt scan on the hook path, and needs a fallback when git is absent.
- (c) Keep trusting `.gitmodules`. Forecloses nothing, but leaves the hole.

*Adopter seam:* an uninitialized submodule (empty dir) is now walked, but it has no files. A vendored copy without `.git` is now scanned, so run `git submodule update --init` as the Java guide already says.

**D2. Java lexical forms.**
- (a) *Recommended:* treat `\r`, `\n` and `\r\n` as line terminators for comments and line counts, and drop identifier-ignorable runes (`Character.isIdentifierIgnorable`: U+0000–0008, U+000E–001B, U+007F–009F, and category Cf) while reading identifiers. Cost: about 20 lines plus tests.
- (b) Reject any file containing a lone `\r` or a Cf rune. Simpler, but it fails legitimate files.

*Adopter seam:* none, unless a repository relies on those forms hiding tests.

**D3. Return-target validation.**
- (a) *Recommended:* check `spec.ReturnTo` right after it is resolved, on every request. Tighten `sessionID` to forbid a leading `-` (also used by notify and `--reviewer-session`). Cost: a moved check plus a regex.
- (b) Quote it at interpolation. Grammar-agnostic, but every host consumes it differently (argv, tool text).

*Adopter seam:* a host whose environment id contains a space or starts with `-` now gets exit 2 naming `--return-to`. T3 thread ids and herdr ids are UUID- or number-shaped.

**D4. OSH profile drift.**
- (a) *Recommended:* a doctor violation per leftover profile skill, as `checkT3Profile` does, suggesting deletion or re-adding the profile. Cost: about 15 lines.
- (b) A warning only: `--check` stays green, so drift persists unseen in CI.

*Adopter seam:* a repository that dropped `osh` but kept the skills fails `doctor --check` until it deletes them or names the profile again.

**D5. Claude pre-compact output.**
- (a) *Recommended:* return the no-context output for Claude `PreCompact`, alongside Codex's special case. The checkpoint is still written, and post-compaction session start re-injects the handoff.
- (b) Print the checkpoint as plain stdout, which Claude uses as compaction instructions. That steers the summary with status text, which is not an instruction, and is untested against Claude's summarizer.

*Adopter seam:* the error line disappears. Nothing else changes for Codex, Gemini or Antigravity.

## Risks / Trade-offs

- D1 trusts the working tree: a local, untracked `lib/.git` file hides `lib/` on that machine. CI checks out fresh, so the merge gate is unaffected.
- D2 makes line numbers move for files with CR-only endings (they were wrong before).
- D3 can break a host emitting odd ids. It fails closed, with a message naming the fix.

## Migration Plan

None. The fixes apply on upgrade. Doctor names any OSH leftovers.

## Open Questions

None needing a ruling beyond D1–D5.
