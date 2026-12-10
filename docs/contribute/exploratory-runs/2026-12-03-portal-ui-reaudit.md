# Portal UI Re-Audit (Phase 5)

> **简体中文：** [阅读中文镜像](../../zh-CN/contribute/exploratory-runs/2026-12-03-portal-ui-reaudit.md)
> **Audience:** Portal and `@buildmax/gui` contributors, the maintainer · **Status:** pending triage — N1 fixed on 2026-12-10; N2–N9 open

This is the Portal half of the phase 5 re-audit in the
[UI experience program](../../design/ui-experience-program.md). It re-runs the
phase 0 journeys after every phase 3 rework task merged, and compares the result
with the
[2026-10-06 Portal baseline](https://github.com/icloudbb/buildmax/blob/718a6ab3969d35bdba7f66013d8ccfefe7549af8/docs/contribute/exploratory-runs/2026-10-06-portal-ui-journey-audit.md)
(finding IDs P1–P27 refer to it). The Desktop half is
[2026-12-03-desktop-ui-reaudit.md](2026-12-03-desktop-ui-reaudit.md).

**The operator was an Agent with repository knowledge, not a new person.** It
knew the routes, the fixtures, and which task carried each baseline finding. It
judged every step by what is on screen and used the code only to explain a
result. This is evidence about the product, not the non-author operator journey
(Q7).

## Charter

| Field | Value |
|---|---|
| Journeys | The baseline's seven: first sign-in and Space orientation; create an Issue and run it to a result; diagnose a failed run from the Issue and from Administration; author and run a Workflow; set up a Schedule; find a shared Artifact or File; invite a member and change their role. |
| Why | The program is done when every baseline Blocker and Major is resolved or accepted and a re-audit finds no new Blocker or Major. |
| Roles and starting data | `nora@buildmax.local`: a new account with only its personal Space. `alice@buildmax.local`: owner of "BuildMax QA" and System Administrator, with the `./make kind fixtures --runs` data. |
| Success | Each journey finishes through visible controls, and each step says what state the work is in and what to do next. |
| Capture | Key screens at 390, 768, and 1280 px in light and dark themes, and a 简体中文 pass at 1280 px. |
| Scope and mutations | Only an owned ephemeral cluster. Created there: an Agent, three Issues, a Workflow and one run, a Schedule; a role change that was reverted; one refused invitation. |
| Model | The in-cluster mock model only (free, deterministic). |
| Budget | About 50 minutes of operation. |

## Environment

- **Source:** `main` at `c9ca3ac4`, after phase 3's last tasks (48, 50) and
  the flaky-test fixes merged; clean tree.
- **Deployment:** ephemeral kind cluster `buildmax-eph-ee6518fa`, created with
  `BUILDMAX_KIND_EPHEMERAL=1 ./make kind up` from that commit, so its images are
  that source. Portal at `http://localhost:52509`. Seed data from
  `./make kind fixtures --runs`.
- **Browser:** headless Chromium from the repository's Playwright install,
  driven one command at a time by a copy of the
  [Portal driver](../../../.buildmax/skills/drive-portal/SKILL.md) extended to
  capture the unmodified viewport and to set width, theme, language, and the
  OS color scheme. Clicks are Playwright locator clicks, so they are
  hit-tested.
- **Preparation, not journey:** login codes minted with
  `./make kind login <email>`, as in the baseline.
- **Date:** 2026-12-03, 19:09–19:40 (UTC+8).

## Explored

1. **First sign-in.** Nora lands on **Issues** with "Waiting on you" above the
   list: nothing waits, and **Create an Issue** is offered. The sidebar items
   are links with `aria-current`. No console errors, signed out or in. No
   overflow at any width.
2. **Issue to result.** The New Issue form says nothing can run it yet and
   offers **Create an Agent**. The Agent was created from the form, and the
   form came back with the Agent selected and the title and description kept.
   **Run agent** stayed on the Issue and showed the run in progress, then
   "Latest run: Succeeded" with the Agent's reply. Overview, Results, and Runs
   agree. The Task is named after the Issue, before and after a reload.
3. **Failed run.** "Unblock the QA endpoint report" (fixture, executor
   QA Blocked Agent) shows on the Issue, the Task, its Details, and Run
   details: "This Agent's Secret grant is disabled", which Secret, and
   **Open the Agent to fix its Secret grant** as the primary action. The broken
   grant is flagged next to **Run agent** before a run. Run details explains
   why there is no trace, and no 404 is logged. Administration lists the cause
   with a next step and human labels, raw values as secondary text.
4. **Workflow.** **New Workflow** opens a full page. Steps are "Step 1",
   Agents are listed by name, and Issue access is in words. A draft says
   "Publish this Workflow to run it." After **Publish**, the run succeeded.
   The run page says the Workflow declares no overall result and labels the
   step's **Output** above its input.
5. **Schedule.** The form defaults the timezone to the browser's. An invalid
   cron and an invalid zone were both reported at once, in words. A valid
   entry previews "Next runs (Asia/Shanghai)". The row offers **Edit**,
   **Pause**, and **Delete**, and the header shows only **Pause all**.
6. **Shared Artifact or File.** Files opens at "All files", and an opened
   folder is in the URL after a reload. Artifacts marks the shared one
   ("Public link · expires …") and offers **Shared only** and a name search.
7. **Members.** The pending invitation names `dave@buildmax.local`. An
   unknown email is refused in the person's terms. A role change asks for
   confirmation, says "Saved", and persists. It was reverted. At 390 px the
   eight settings tabs wrap.
8. **Chinese pass.** Landing, failed Issue, Issue with result, Workflow run,
   Schedules, Files, Chat, Space settings, the role confirmation, and
   Administration were read in 简体中文 at 1280 px. No page overflowed.
9. **Landing for a member of several Spaces.** Alice's first page was her
   personal Space, which said nothing was waiting. See N1.

## Baseline Findings

| Baseline | Grade | Now |
|---|---|---|
| P1 Issue result told five ways | Major | Resolved: one **Latest run** answer, matching Results and Runs; the Workflow run says why it has no overall result. |
| P2 Raw error and futile retry | Major | Resolved: cause and fix in the person's terms, fix first; the known broken grant is flagged before a run. |
| P3 No path from Issue to an executor | Major | Resolved: the form explains and creates an Agent, keeping the draft. |
| P4 Invitations by opaque ID | Major | Resolved: the invitee's email. |
| P5 Administration raw identifiers | Minor | Resolved in Administration. Residual: Space settings' Overview still shows the raw quota tier `pro`, in both languages, while Administration shows "Pro". |
| P6 Canceled runs counted as failures | Minor | Resolved in code: `successRate` counts only succeeded and failed. Not observable on screen with the mock. |
| P7 Files root "home", folder not in URL | Minor | Resolved. |
| P8 Unstable Task naming | Minor | Resolved: Tasks are named by origin; a generated title is secondary. |
| P9 Running leaves the Issue | Minor | Resolved. The Issue's status still does not change on its own, which task 24 left to people by design. |
| P10 Dense, developer-term Workflow authoring | Minor | Resolved in the editor. Residual: the run page's graph and step headings still name the step by its machine ID (`step_7739633c`). |
| P11 Step output unlabeled | Minor | Resolved. |
| P12 Weak schedule form | Minor | Resolved. See N3 for the list's time. |
| P13 Operator-facing invite error | Minor | Resolved. |
| P14 Role change without confirmation | Minor | Resolved: a browser confirmation, then "Saved". See N2 at 390 px. |
| P15 Agent copy contradicts scope | Minor | Resolved. |
| P16 Sidebar not navigation | Minor | Resolved: links with `aria-current="page"`. |
| P17 Raw IDs in work views | Minor | Resolved except that Run details opens with the raw run ID as its first line. |
| P18 Raw Markdown snippets | Cosmetic | Resolved. |
| P19 Shared Artifacts unfindable | Minor | Resolved. |
| P20 Settings tabs hidden at 390 px | Minor | Resolved: they wrap. |
| P21 Repeated titles | Cosmetic | Resolved. |
| P22 1.3 MB script, uncompressed | Minor | Accepted to R5, as the program decided. Re-measured: 1,367,907 bytes, still uncompressed on kind. |
| P23 403 and 401 noise | Cosmetic | Resolved: no console errors signed out or in. |
| P24 Default-blue admin links | Cosmetic | Resolved. |
| P25 Plural grammar | Cosmetic | Resolved. |
| P27 Theme ignores the OS | Cosmetic | Resolved: with no saved choice, a dark OS preference starts dark. |

## New Findings

| Severity | Count |
|---|---|
| Blocker | 0 |
| Major | 1 |
| Minor | 4 |
| Cosmetic | 4 |

N4, N5, and N8 are the residuals of P10, P5, and P17, listed here so they are
triaged.

### Major

**N1. A member of several Spaces lands where nothing waits and is told so,
while their work waits in another Space.** *State legibility; the program's D6
outcome.*

- Screen: first page after sign-in.
- Reproduction:
  1. Sign in as `alice@buildmax.local` in a fresh browser.
- Actual:
  - Portal opens Alice's personal "My Space" on **Issues**. "Waiting on you"
    says "Nothing in this Space is waiting on you."
  - Switching to "BuildMax QA" shows six items waiting on her: an owned Issue
    whose run failed, two failed runs, a run waiting for her answer, and two
    Workflow requests.
  - The Space switcher gives no sign that another Space has work waiting.
- The section is Space-scoped by decision 5 of the
  [navigation record](../../design/portal-navigation-and-space-context.md#landing-on-the-work-that-needs-you),
  and its copy says "in this Space", so it is accurate. But the outcome D6
  promises, that a person sees the work waiting on them without looking for
  it, holds only when they land in the right Space. This is the baseline's own
  persona. Desktop's Home, which reads every Space, shows all six items to the
  same account.
- Expected: the first page leads a member to their waiting work wherever it
  is. For example, land in a Space with work waiting, or name the other
  Spaces that have some. This needs a maintainer decision because it revisits
  decision 5.
- Evidence: `a01-alice-landing-1280-light`, `a02-qa-landing-1280-light`,
  `a02-qa-landing-zh-1280`.

### Minor

**N2. At 390 px a role change's "Saved" message is laid out off screen.**

- Screen: Space settings → Members, at 390 px.
- Reproduction: change a member's role and accept the confirmation.
- Actual: "Saved. `carol@buildmax.local` is now admin." is placed beside the
  member's row, outside the card's width. It is invisible unless the panel is
  scrolled sideways, and it makes the panel horizontally scrollable.
- Evidence: `a28-role-saved-390-light`.

**N3. The Schedules list shows the next run in the browser's zone, without a
label, while the form previews it in the schedule's zone.**

- Screen: Schedules list and the schedule form.
- The form's preview reads "Next runs (Asia/Shanghai) · Mon, Dec 7, 2026,
  09:00 AM". The row reads "next 12/7/2026, 9:00:00 AM", formatted by
  `useTimestamp()` in the browser's zone, with seconds.
- When the two zones differ, one schedule shows two clock times and only one
  of them names its zone. Desktop fixed the same gap as D11.
- Confirmed by code. Not reproduced on screen: the browser's zone had the same
  UTC offset as the schedule.

**N4. The Workflow run page names steps by machine ID** (the P10 residual).

- The graph node title is `step_7739633c` and the step heading reads
  "Step 1 step_7739633c", while the editor calls the same step "Step 1".

**N5. Space settings shows the raw quota tier** (the P5 residual).

- Overview reads "Quota tier: pro" and "配额等级：pro"; Administration shows
  "Pro". "Your role" is translated.

### Cosmetic

- **N6.** At 390 px **New Issue** sits flush against the "Waiting on you" card.
- **N7.** In the Workflow editor a single-step canvas zooms in until the node
  is larger than the canvas.
- **N8.** Run details opens with the raw run ID as its first line (the P17
  residual).
- **N9.** Files still uses emoji folder and file icons (📁, 📄) and ▶/▼
  glyphs among line icons. The baseline's style recommendation named them.

### Chinese Interface

- **Layout:** no page overflowed at 1280 px.
- **Untranslated text:** fixture data, server-originated text (Task prompts,
  Workflow request prompts), the quota tier in N5, and cron expressions and
  IANA zone names, which are values.
- The role confirmation, Administration's causes and next steps, the failure
  explanation, and the schedule errors are all translated.

## Not Exercised Or Not Observable

- Chat with a message sent, and any real model. Every run used the mock, so
  generated titles read "deployment smoke ok".
- Okta/OIDC and password sign-in; Desktop-to-Portal sign-in approval.
- File and Artifact upload (native file chooser).
- Answering a Workflow request or a run's question.
- Canceling a run (P6 is checked in code only).
- A browser in a different timezone from the schedule (N3 is checked in code
  only).
- Screen readers, keyboard-only operation, and 200% zoom.
- Production ingress compression (P22).

## Cleanup

- The ephemeral cluster is removed with `./make kind down` after this report.
- The driver browsers were closed. Screenshots stay under the gitignored
  `.artifacts/ui-reaudit-20261203/`.

## Follow-Up

- **N1** is fixed. The maintainer decided on 2026-12-10 to revise decision 5
  of the navigation record: Portal now lands on a global page of the work
  waiting on the person across every Space they belong to, read from
  `GET /api/needs-me`.
- **N2–N5** are small, separable fixes and can be one Portal task.
- **N6–N9** are cosmetic; fix them with N2–N5 or leave them.
