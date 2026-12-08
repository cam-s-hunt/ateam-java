## ADDED Requirements

### Requirement: T3 Code is an opt-in profile where ateam governs

T3 Code support SHALL be enabled only when `.agents/ateam.json` names the `t3code` profile. Without it, `ateam init` SHALL write no T3 Code card, card paragraph or Claim sentence, and `ateam review request` and `ateam review notify` SHALL ignore `T3CODE_THREAD_ID` unless `ATEAM_HOST` names `t3code`. With it, the shipped Claim step SHALL direct a T3 thread to claim with `git worktree add` and bind the thread to that checkout, and SHALL NOT exempt T3 Code's worktree mode or `t3/` branches.

#### Scenario: No profile, no T3 output

- **WHEN** `ateam init` runs in an empty directory with no `t3code` profile
- **THEN** it writes no `.agents/skills/handoff/t3-card.html`, and no written file contains `T3CODE_THREAD_ID` or `T3 Code`

#### Scenario: Profile on

- **WHEN** `.agents/ateam.json` holds `"profiles": ["t3code"]` and `ateam init` runs
- **THEN** it writes the card, the pickup and handoff skills each carry the card paragraph, and the Claim step in both record modes says to claim with `git worktree add` and bind the thread to that checkout, never T3's worktree mode or `t3/` branches

#### Scenario: Detection follows the profile

- **WHEN** `T3CODE_THREAD_ID` is set and `ATEAM_HOST` is not
- **THEN** `ateam review request` selects `t3code` with the thread id as `return_to` only when the profile is on, and otherwise selects the next detected host or `cli`
- **AND WHEN** `ATEAM_HOST=t3code` is set without the profile
- **THEN** it selects `t3code`

## MODIFIED Requirements

### Requirement: T3 Code in-thread confidence card

With the `t3code` profile on, the pickup and handoff skills SHALL, only when the T3 Code `html_render` tool is available and `T3CODE_THREAD_ID` is non-empty, render one card with `html_render` after their text report, built from `.agents/skills/handoff/t3-card.html`, and SHALL write `not checked` for any fact not read in that turn. On any other host they SHALL render nothing. The template SHALL contain no script and no remote URL.

#### Scenario: Generated template stays static and small

- **WHEN** `ateam init` writes `.agents/skills/handoff/t3-card.html` with the `t3code` profile on
- **THEN** the file contains no `<script` and no `http`, is under 8,192 bytes, and contains the Proposal, Claim, Gates, Review and Merge rows and the not-verified region

#### Scenario: Paragraph only under the T3 condition

- **WHEN** `ateam init` writes the pickup and handoff skills with the `t3code` profile on
- **THEN** each contains exactly one card paragraph, which begins with the condition that `html_render` is available and `T3CODE_THREAD_ID` is non-empty and names `t3-card.html`

#### Scenario: Card rows and agent-written text

- **WHEN** a skill fills the card in a T3 thread
- **THEN** the card shows the Proposal, Claim, Gates, Review and Merge rows, and the handoff goal and done-when appear only in the region labelled `Agent-written (not verified)`
