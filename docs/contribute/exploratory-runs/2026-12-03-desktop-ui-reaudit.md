# Desktop UI Re-Audit (Phase 5)

> **简体中文：** [阅读中文镜像](../../zh-CN/contribute/exploratory-runs/2026-12-03-desktop-ui-reaudit.md)
> **Audience:** Desktop and `@buildmax/gui` contributors, the maintainer · **Status:** pending triage

This is the Desktop half of the phase 5 re-audit in the
[UI experience program](../../design/ui-experience-program.md). It re-runs the
phase 0 journeys after every phase 4 rework task merged, and compares the result
with the
[2026-10-06 Desktop baseline](https://github.com/icloudbb/buildmax/blob/718a6ab3969d35bdba7f66013d8ccfefe7549af8/docs/contribute/exploratory-runs/2026-10-06-desktop-ui-journey-audit.md)
(finding IDs D1–D20 refer to it). The Portal half is
[2026-12-03-portal-ui-reaudit.md](https://github.com/icloudbb/buildmax/blob/f801f7344e246a098999427623f4a124b20165e5/docs/contribute/exploratory-runs/2026-12-03-portal-ui-reaudit.md), at commit `f801f734`; its findings are all fixed.

**The operator was an Agent with repository knowledge, not a new person.** It
judged each step by what is on screen and used the code only to explain a
result. This is evidence about the product, not the non-author operator journey
(Q7).

## Charter

| Field | Value |
|---|---|
| Journeys | The baseline's six: first launch with no project; open a project and run a chat that edits a file; review the diff; use the terminal; create a local Schedule; sign in and reach the Issues view. Added: Home's "Waiting on you", which phase 4 shipped. |
| Why | The program is done when every baseline Blocker and Major is resolved or accepted and a re-audit finds no new Blocker or Major. |
| Starting data | A new `BUILDMAX_HOME` holding only a `settings.yaml` copied from the contributor's `testing-sandbox` (four real models), with no project, session, or sign-in. A throwaway Git repository `greeter` with three files and one commit. |
| Success | Each journey finishes through visible controls, and the state is legible at each step. |
| Capture | 390, 768, and 1280 px, and the native minimum 640×480, in light and dark themes, plus 简体中文 at 1280 px. |
| Model | A real model for the editing chat and one scheduled run. |
| Budget | About 40 minutes of operation. |

## Environment

- **Source:** `main` at `c9ca3ac4`, clean tree.
- **Desktop:** `wails dev -tags desktop` in `cmd/buildmax-desktop`, with
  `BUILDMAX_HOME` set to the new home and `BUILDMAX_CREDENTIAL_STORE=file`, on
  macOS. `./make run desktop-dev` was not used because it always uses
  `testing-sandbox`.
- **Browser:** headless Chromium driving the bridge at
  `http://localhost:34115`, through the same extended driver as the Portal
  half. Clicks are Playwright locator clicks, so they are hit-tested, unlike
  the Desktop driver's DOM clicks.
- **Server for sign-in:** the Portal half's ephemeral cluster at
  `http://localhost:52509`, as `alice@buildmax.local`, with a login code minted
  by `./make kind login` (preparation).
- **Date:** 2026-12-03, 18:57–19:35 (UTC+8).

## Model

- **GPT-5.6 Luna** (`openai/gpt-5.6-luna`, the home's default), for the
  baseline's prompt:

  > Edit src/main.go so main also prints "goodbye" on a second line, and
  > delete the TODO line from NOTES.txt. Keep the change minimal.

  - Trace: 3 LLM calls and 4 tool calls (Read, Read, Edit, Edit) in 19 s.
  - Tokens: 15,572 prompt (10,251 read from cache) and 233 completion.
  - The edit was correct.
- **One scheduled run** on the same model: 3,846 prompt and 12 completion
  tokens.
- **Cost:** unknown. Both traces record `cost_incomplete`.

## Explored

1. **First launch.** Home reads "Open a project to start", with one action.
   At 390 and 768 px the sidebar collapses and nothing overflows; the native
   window's minimum is 640×480. With no saved theme, a dark OS preference
   starts dark.
2. **Opening a project (assisted).** As in the baseline,
   `OpenFolderDialog` was replaced in the page to return the prepared folder.
   The name filled itself as "greeter".
3. **Chat that edits files.** The sent message appeared at once. The Edit
   approval showed a line diff with a "+" marker. After **Allow session**, the
   model's second change was also an Edit, so it needed no second approval
   (D5 was therefore not observed). The turn ended without a blank bubble.
4. **Diff review.** Explorer → **Changes** → `main.go` opened a diff tab:
   hunks with line numbers and "+", no Git headers, and a tint visible in both
   themes.
5. **Terminal.** `ls && go run ./src` printed the files, `hello`, and
   `goodbye`. After visiting Schedules and returning through the chat's row,
   the output was still there.
6. **Local Schedule.** At 1280×800 the dialog's footer was in view. It
   defaulted to the system zone, the open project, and "Default
   (GPT-5.6 Luna)". An empty submit focused the prompt with a worded error.
   An invalid cron and an invalid zone were each worded, and each error
   cleared when its field was fixed. The card shows the path's end, the cron
   with its zone, Next or "Paused", and "Model: GPT-5.6 Luna on this machine".
   The run at 19:05 shows "Succeeded" with its model. The schedule was then
   paused, and after sign-in it was deleted through its confirmation.
7. **Sign-in, Home, and Issues.** The sign-in page asks for the server first
   and has theme and language controls. For this server it offered a password,
   a login code, and Okta. After sign-in:
   - the paused local schedule's card said its next run would fail, because
     prompts now go to the server, and how to fix that;
   - Home showed "Waiting on you: 6 waiting" across Spaces, with Portal links;
   - **Issues** listed the owned Issue, and **Start chat** is examined in D3
     below.
8. **Chinese pass.** First launch, Schedules and the schedule dialog, Home
   with "Waiting on you", the chat, the diff tab ("main.go（变更）"), and
   Issues rendered in 简体中文 without overflow.

## Baseline Findings

| Baseline | Grade | Now |
|---|---|---|
| D1 Sent message hidden during the first turn | Major | Resolved. |
| D2 Approval card misstates the change | Major | Resolved: a line diff. |
| D3 Start chat does not open a chat | Major | **Not resolved after an app start.** See below. |
| D4 Silent model switch after sign-in | Major | Resolved: the card keeps its model and says the next run would fail and how to fix it. |
| D5 Enter can grant the broader approval | Minor | Resolved in code and covered by a test ("defaults every approval to allow once"). Not observed: the run asked once. |
| D6 Blank bubble | Minor | Resolved. |
| D7 Tool cards hide their arguments | Minor | Partly resolved. See below. |
| D8 Diff hard to read | Minor | Resolved. Revert and accept actions stay out of scope as new capability. |
| D9 Narrow windows break the layout | Minor | Resolved: the sidebar collapses, and the native minimum is 640×480. |
| D10 Dialog hides its buttons | Minor | Resolved. |
| D11 Schedule times hard to read | Minor | Resolved. Residual wording in N2. |
| D12 Raw, stale schedule errors | Minor | Resolved. |
| D13 Schedules list cuts off what matters | Minor | Resolved; cron stays raw, beside its zone and next run, by design. |
| D14 Sign-in page | Minor | Resolved. |
| D15 Issues header and empty state disagree | Cosmetic | Resolved; the Issue ID is secondary metadata. |
| D16 Terminal scrollback lost | Minor | Resolved. |
| D17 "Continue your work" on first launch | Cosmetic | Resolved. |
| D18 Emoji tab icon, duplicate hint | Cosmetic | Resolved. |
| D19 "(diff)" untranslated | Cosmetic | Resolved. |
| D20 Theme ignores the OS | Cosmetic | Resolved. |

### D3 (Major, still open). The first Start chat after the app starts opens no chat

- Screen: Issues → workbench.
- Reproduction:
  1. Sign in with a project that has saved tabs.
  2. Restart the app (here: reload the bridge page).
  3. Open the Issue from Home's "Waiting on you" or from **Issues**.
  4. With Project = greeter, choose **Start chat**.
- Actual: the workbench opens the project's saved tabs with its previous chat
  selected. No new chat tab appears and the message box is empty. The hint
  had promised "Starts a new chat with this issue in the message box".
- Reproduced three times, through both routes. Once the project has been
  entered in that run of the app, Start chat works: a "New Chat" tab opens
  with "Work on this issue from the "BuildMax QA" space. …" in the composer.
- Hypothesis, unverified: when the project's saved layout is restored at its
  first entry (`useChatStart` and the restore effect in `App.jsx`), the
  restored layout replaces the workspace after the new chat was added, or
  `seedWorkspace` never sees the pending start. Task 30's test seeds a
  restored layout directly, without the asynchronous restore.
- Evidence: `d33-issue-start-chat-1280-light`, and
  `d33b-issue-start-chat-sidebar-1280-light` for the working case.

### D7 (Minor, partly resolved). Tool cards clip their arguments

- Cards now show the end of the path ("Read …main.go)"), but they are still
  about 150 px wide with room to spare. "NOTES.txt" reads "…TES.txt)", the
  opening parenthesis is lost, and there is no tooltip.
- Evidence: `d08-chat-done-1280-light`.

## New Findings

| Severity | Count |
|---|---|
| Blocker | 0 |
| Major | 0 |
| Minor | 1 |
| Cosmetic | 2 |

**N1 (Minor). A failed run's comment on an Issue is the raw worker error.**

- Screen: Issues → an Issue whose run failed → Discussion.
- Actual: the Agent's comment reads "Run failed." and then
  `secret grant unavailable: worker API GET /api/worker/task-runs/<id>/secrets: secret is disabled (409)`.
  Portal renders the same comment as "This Agent's Secret grant is disabled",
  names the Secret, and offers the fix.
- The Desktop Issue view has no other failure explanation or Portal link.
  Home's item for the same Issue does open Portal.
- Evidence: `d32-issue-detail-1280-light`, Portal `a16-issue-discussion-1280-light`.

**Cosmetic.**

- **N2.** The schedule dialog's label reads "Working directory (optional —
  defaults to your home)" while the field is already filled with the open
  project.
- **N3.** The New Project dialog cuts the folder path at its end, which hides
  the folder name. The name field shows it, and the schedule card already
  truncates from the start.

### Chinese Interface

- **Layout:** every captured view rendered without overflow at 1280 px.
- **Untranslated text:** model names, cron expressions, zone names, fixture and
  server-originated text, and the raw worker error in N1.
- The sign-in page switched to Chinese in place, which the baseline could not
  capture.

## Not Exercised Or Not Observable

- **Native window behavior:** native focus, the folder chooser (stubbed),
  packaged layout and fonts, menus, and notifications. The 390 px captures are
  below the native minimum width and are only a layout stress check.
- **A second approval in one turn** (D5 is checked in code only).
- **First launch without models:** the home was seeded with models.
- **Writes from the Issues view** (**Move to**, posting a comment), cancelling
  a turn, forking, rewinding, Launchpad, and memory.
- **Browser sign-in:** the Okta and Portal-approval flows open the system
  browser.
- Keyboard-only operation, screen readers, and zoom.

## Cleanup

- The local schedule was deleted through its confirmation.
- `wails dev` and the driver browser are stopped after this report. The audit
  home and `greeter` stay under the gitignored `.artifacts/ui-reaudit-20261203/`.
- The cluster used for sign-in is removed with the Portal half's cleanup.

## Follow-Up

- **D3** needs a fix task: reproduce it in a test through the asynchronous
  layout restore, then keep the pending start across it.
- **D7, N1, N2, and N3** are small and separable. N1 can reuse Portal's
  failure-explanation renderer for the comment's failure body.
