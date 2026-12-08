# Tasks: svelte-js-ts-contract-349

## 1. Approval

- [x] 1.1 Owner approved `proposal.md` and `design.md` at sha256:ec5060074125 (2026-12-08), recommended options.

## 2. Reconcile downstream issues

- [x] 2.1 Edit #350 to D3 and D4 (premise `internal/testspec/vitest.mjs:13,125`, `check.go:113,149-153`). Accept: its acceptance criteria name per-file resolution, the root-bounded refusal and the four added extensions.
- [x] 2.2 Edit #351 to D5 (premise `vitest.mjs:33,49` and the uncited-Playwright probe in `design.md` § Context). Accept: its criteria name the declaration forms, the one-hop `.extend` rule and the fail-closed wrapper message.
- [x] 2.3 Edit #352 to D6 (premise `ui/vite.config.ts:4-6`, `ModelRoutingPanel.test.ts:2`). Accept: Chromium only, `ateam serve` on built assets, Vitest `test.include` narrowed.
- [x] 2.4 Edit #353 to D1, D2, D7 and D8 (premise `docs/adoption.md:12,29,37-74`, `.agents/protocol.md:55`). Accept: recipe calls project scripts; npm only; Node 22 and 24; Stryker table; type/build failure is `invalid`.
- [x] 2.5 Edit #354 to D1, D2 and D9 (premise `.github/workflows/ci.yml:41-51`, `.gitea/workflows/ci.yml:41-50`). Accept: the four fixture trees, Node 22 and 24, Chromium install, gate-file approval named.
- [x] 2.6 Check each issue's `Depends on:` / `After:` lines match D's ordering (#350 before #351 before #352; #353 alongside #350; #354 last). Done: each issue's `Depends on:` line matches (#350 and #353 on #349; #351 on #349, #350; #352 on #349, #351; #354 on all five); none changed.

## 3. Close

- [x] 3.1 After the approving review record, archive this change in a document-only commit and hand off `holding`. Archived after the approving record (codex (gpt-6-astra, medium), APPROVE at 39ad098). Non-blocking notes: the task 2.6 note corrected here; the approved D7 wording "changes no existing file" (proposal) and "No file is rewritten" (design Migration Plan) overstate, since `ateam init` appends missing `.gitignore` entries (`internal/bootstrap/bootstrap.go:203-241`). Left as approved (editing would move the digest); #353's D7 criterion carries the corrected wording.
