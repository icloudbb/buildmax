# UI Experience Program

> **简体中文：** [阅读中文镜像](../zh-CN/design/UI体验专项.md)
>
> **Audience:** Portal, Desktop, and `@buildmax/gui` contributors · **Status:** implemented — closed 2026-12-12
>
> **Opened:** 2026-10-05

Related: [roadmap](../ROADMAP.md) R6,
[Beta readiness record](../deploy/beta-readiness.md),
[surface positioning](surface-positioning.md),
[Portal frontend page system](portal-frontend-page-system.md),
[Portal state and permission feedback](portal-state-and-permission-feedback.md),
[Portal responsive and accessible interaction](portal-responsive-and-accessible-interaction.md),
[client surface convergence](../proposals/client-surface-convergence.md),
[exploratory testing](../contribute/exploratory-testing.md), and
[Portal architecture](../contribute/architecture/portal.md).

## Contents

- [Decision](#decision)
- [User Outcome](#user-outcome)
- [Evidence](#evidence)
- [Decisions](#decisions)
- [Phases](#phases)
- [Relationship To Existing Records](#relationship-to-existing-records)
- [Non-Goals](#non-goals)
- [Done When](#done-when)
- [Open Questions](#open-questions)

## Decision

BuildMax runs a dedicated program to validate and rebuild the Portal and
Desktop user interfaces. v0.2.0-alpha.22 passed the functional Beta
qualification, but nobody other than the people who built a journey has checked
whether it is usable. The program:

1. **Audits before redesigning.** Agent-driven walkthroughs of the core journeys
   produce graded findings. Those findings decide which screens get reworked and
   whether the visual language needs to change.
2. **Builds the guardrails first.** Token integrity, lint rules, visual
   regression, and contrast checks land before any page rework, so the rework
   cannot quietly regress.
3. **Converges Portal and Desktop on one presentation layer.** Both surfaces
   share `@buildmax/gui` tokens and primitives. Desktop stops hand-rolling
   overlays, buttons, and icons.
4. **Ships English and Simplified Chinese user interfaces** for both surfaces.

The scope is Portal and Desktop. The CLI/TUI is excluded.

## User Outcome

A person who has not seen BuildMax before can complete the core Portal and
Desktop journeys without help. At every step they can tell what state their
work is in and what went wrong. The interface is in their language, English or
Simplified Chinese. The two surfaces look and behave like one product.

## Evidence

The facts below were taken from `main` at `d56f0cdc` on 2026-10-05.

**Validation gap.** Every Beta qualification journey was driven by the
implementing Agent with probe scripts. The non-author operator journey (Q7) was
waived. The packaged Desktop launch and the Desktop UI suite were accepted as
partial limits because they need a native window. The page-system record's
own acceptance item, a non-author review of Issue-to-result and
failure-to-diagnosis, has not been produced. Committed exploratory runs cover
one cross-surface pass on 2026-09-13. Most UI defects were found by browser
smoke tests and Agent drills, not by watching someone use the product.

**Design records are mostly shipped.** Five of the seven Portal design records
are complete. What remains:

- Page-system components: `PageHeader`, `CollectionFrame`, `DetailHeader`,
  `StatusLabel`, and a sticky Save/Cancel on narrow editors.
- One status vocabulary. Labels still come from both `lib/statusLabels.ts` and
  `features/conversations/thread.ts`.
- Per-task mutation errors on Issue Detail.
- Contrast checking. The axe suite disables `color-contrast`.
- An automated 200% zoom check.

The interaction model does not need to be invented again. What is missing is
proof that it works for a new person, plus the shared foundation underneath it.

**Token system.**

- `gui/src/theme.css` defines color, spacing, type, and radius tokens. Adoption
  is mostly limited to color: CSS contains about 515 literal `font-size` values
  and 217 literal `border-radius` values, against 20 and 13 token uses.
- Nine custom properties are referenced about 60 times but defined nowhere and
  given no fallback, so those declarations silently do nothing. The affected
  properties are `--border-color`, `--color-warning`, `--panel-bg`,
  `--color-error`, `--color-focus`, `--color-status-success`,
  `--color-bg-subtle`, `--color-surface`, and `--muted-text`. They appear in
  Portal page CSS and in Desktop's `schedules.css`.
- At least five different danger reds are hard-coded. About 165 hex literals in
  the two apps' CSS do not follow the dark theme.

**Desktop is a separate presentation island.**

- Desktop is untyped JSX.
- It imports only `ThemeProvider`, `useTheme`, `Avatar`, `ChatThread`,
  `ChatComposer`, and `QuestionForm` from `@buildmax/gui`. It renders about 100
  raw `<button>` elements and never uses the shared `Button`.
- Its modals in `components/Modals.jsx` handle Escape but have no focus trap,
  which duplicates `BaseModal` and `useOverlayA11y` without their guarantees.
  Its drawers reuse a diff class instead of `Drawer`.
- Portal, Desktop, and gui each have their own icon set.
- `App.jsx` holds 1,415 lines of state and tab orchestration.

**Missing shared primitives.** Neither app has a shared form field, select,
menu or popover, toast, spinner or skeleton, or table. Portal pages style
inputs with modal classes. Menus are rebuilt per site: there are seven
`role="menu"` implementations. Both apps contain 58 hand-written "Loading…"
strings.

**No guardrails against visual regression.** There is no screenshot
comparison, no `eslint-plugin-jsx-a11y`, and no lint rule against raw colors or
undefined custom properties. Each earlier migration wave was followed by a
cluster of e2e selector fixes.

**No localization.** Both apps hard-code English and set `lang="en"`. Only the
Help page carries an inline English/Chinese table. The user manual already
ships a complete `manual/zh/` translation.

## Decisions

### D1. Audit before redesign

Whether to keep and refine the current neutral visual language or adopt a new
one is decided from audit evidence, not taste. The audit report ends with a
recommendation and the findings behind it. The maintainer makes the call in
phase 2. Until then, foundation work stays neutral to that choice: tokens and
primitives make either outcome cheaper.

*Decided 2026-10-07: refine the current neutral style.* Both phase 0 reports
recommended it, and none of their eight Major findings comes from color, type,
or layout style. They come from where a result lives, how a failure explains
itself, how a person reaches an executor or an Issue's chat, how a record is
named, and what an approval or a schedule tells the person. A new visual
language would leave every one of them in place. The visual gaps that remain
are consistency gaps: raw status words beside styled labels, default-blue
links, an emoji icon among line icons, a dialog footer below the fold, and
color-only diff marks. The shared primitives (shipped: fields, menus,
toasts, loading, one status vocabulary, and the page anatomy), Desktop convergence
(shipped: gui's dialogs, drawer, buttons, and one icon set), and the screenshot,
contrast, and jsx-a11y guardrails from phase 1 address them. Phases 3 and 4
therefore change information, copy, and behavior inside the existing style.

### D2. Agent-driven validation, recorded as such

The maintainer chose Agent-executed validation over recruited human testers.
The audit and the re-audit follow the
[exploratory testing guide](../contribute/exploratory-testing.md):

- **Portal** runs on an ephemeral kind cluster with the mock model for
  deterministic journeys. A configured real model is used where generation
  shapes the experience.
- **Desktop** runs through `wails dev`'s browser bridge, the same path as
  `./make e2e desktop-ui`.
- Each journey is captured at 390, 768, and 1280 px, in light and dark themes,
  and in both locales once phase 1 provides them.

Findings are graded by severity:

- **Blocker:** the journey cannot be completed.
- **Major:** the person is misled, or recovers only with knowledge they would
  not have.
- **Minor:** friction or inconsistency.
- **Cosmetic.**

Each finding cites the screen, the step, and a reproduction. The rubric covers
discoverability, state legibility, error recovery, consistency, density and
hierarchy, accessibility, and copy.

The audit is evidence about the product, not a substitute for Q7. The report
states that the operator was an Agent with repository knowledge. It also lists
what the browser bridge cannot see: native window focus, the file chooser, and
packaged layout.

### D3. Guardrails before rework

Phase 1 adds the checks that keep later phases honest:

- **Stylelint** rejects raw color literals outside `gui/src/theme.css` (the
  xterm theme is a named exception) and rejects custom properties that no
  stylesheet defines.
- **Visual regression** uses Playwright screenshots of the `/specimen` page and
  one representative page per Portal template, compared in CI. Desktop gets the
  same for its golden-path views.
- **Accessibility checks:** axe `color-contrast` is enabled, and every violation
  it finds is fixed, not suppressed. `eslint-plugin-jsx-a11y` runs on all three
  packages.

These guardrails do not change Portal's testing split. Browser-level
assertions stay in Playwright, and `gui` proves shared component behavior once
under vitest.

### D4. One presentation layer for both surfaces

`@buildmax/gui` owns the tokens, the icon set, and the primitives both surfaces
need:

- form field, input, select, and textarea
- menu and popover
- toast
- spinner and skeleton
- `StatusLabel` over one status vocabulary
- the page-anatomy components named in the page-system record

A primitive moves into gui only when both surfaces use it, or when Portal uses
it on more than one template. Otherwise it stays local.

Desktop adopts gui's `Button`, `BaseModal`, `Drawer`, and icons, and deletes its
own overlay CSS. This is presentation only. *Shipped:* every Desktop dialog and
drawer is gui's, so each traps focus and returns it to its trigger; page,
dialog, and banner actions are gui's `Button`; and Portal, Desktop, and gui draw
one icon set from gui. Raw buttons remain only in specialized controls such as
tab strips, tree rows, and the status bar. Desktop's menus moved to gui's
`Menu` and a new `ContextMenu` on 2026-12-12, and the composer's model picker to
`Menu` and its context gauge to a new non-modal `Popover` the same day: a menu
is for a choice, a popover for details to read. The composer's slash-command
list stays the composer's own: it is a combobox's options, with focus kept in
the text box that filters it, as `ChatComposer`'s ghost suggestion is, not an
overlay that takes focus. Desktop's data layer stays on Wails
bindings; the shared data interface remains the open question of the
[client surface convergence proposal](../proposals/client-surface-convergence.md).

### D5. Localization through a shared typed catalog

Both surfaces ship English and Simplified Chinese.

- **Ownership.** `@buildmax/gui` provides a small locale provider and a
  `useT()` lookup over typed message catalogs. Each app owns its own catalog
  files. gui's own strings (for example `QuestionForm` and `ChatComposer`) live
  in gui's catalog.
- **No library.** The only needs are interpolation and an English plural rule.
  A dependency would add more concepts than it removes.
- **Locale choice.** The locale is a per-device preference, stored in
  `localStorage` beside the theme in both Portal and Desktop's webview. It
  defaults from `navigator.language`. An account-level preference is left out
  until a person needs the same locale across devices.
- **Help page.** Its inline table moves into the catalog, and it follows the
  interface locale.
- **Server-originated messages.** API error text stays English. The UI
  translates the conditions it recognizes and shows the server text otherwise.
- **Terminology.** The interface uses the same convention as the Chinese
  manual. BuildMax entity names stay in English: Agent, Space, Issue, Task,
  TaskRun, Workflow, Artifact, Portal, Desktop, MCP, and Webhook. A person
  meets them in the manual, the CLI, and API errors, so one name works
  everywhere. General terms are translated: Conversation and Chat as 对话,
  Session as 会话, Run as 运行, Schedule as 定时任务, Plugin as 插件,
  Marketplace as 插件市场, Secret as 密钥, Files as 文件, Assistant as 助手,
  Remote Control as 远程控制, Skill as 技能, Audit as 审计, Service account as
  服务账号, and Administration as 系统管理. The AI speaker in a chat transcript
  is labelled Agent in both languages, because 助手 names only the Space
  Assistant feature.
- **Dates and times.** Dates and times follow the interface language. English
  keeps the system's regional format; Chinese uses the Chinese format, so the
  words and numbers agree.

English stays authoritative. A missing Chinese key falls back to English, and a
check reports missing keys. Text composed inside an effect or an async callback,
such as a load's fallback error, uses `useStableT`, whose identity survives a
language switch, so switching language never reloads data or resubscribes
events.

Every Portal and Desktop page ships in both languages; only the `/specimen`
design page stays English. Pages were extracted without waiting for phase 2:
a string moves with its component during rework, so extracting first costs
nothing twice. Dates are formatted at render time, never stored as mapped
English labels.

### D6. The landing page shows the work that needs the person

*Decided 2026-10-07 from the phase 0 audit.* Whatever page a signed-in person
lands on shows the work waiting on them:

- Issues they own that need attention;
- failed runs;
- runs waiting on their answer;
- pending Workflow input requests.

The audit found that neither Chat nor Issues shows any of these. A team member
with a failed run, two runs at "Needs your answer", and a pending Workflow
input request saw none of them on Chat or Issues. They were reachable only
through one Agent's run list or through Administration's counts. Desktop's
signed-in Home has the same gap: owned Issues sit in a separate view, and
nothing on Home says one is waiting.

The decision fixes the outcome, not the host page. Today's API cannot answer
the question in one request:

- The Issue list filters by owner (`owner=me`) but carries no run state.
- Tasks carry their creator, origin Issue, status, and `awaiting_answer`, but
  they are listed only per Agent, Conversation, or Schedule.
- Pending Workflow requests are listed for the whole Space, and any member
  who may run Workflows may answer one.

The [navigation record](portal-navigation-and-space-context.md#alternatives-rejected)
rejected a dashboard built without an authoritative aggregate query, and that
reason still holds. The audit supplied the operator questions, so the query,
what makes a run "mine", and the host page were designed before they were
built. *Approved 2026-10-12 and shipped:* the navigation record's
[needs-me section](portal-navigation-and-space-context.md#landing-on-the-work-that-needs-you)
defines the read. *Revised 2026-12-10* after the phase 5 re-audit's Portal
finding N1, where a member landed in a Space with nothing waiting while their
work waited in another: the read is one account-scoped
`GET /api/needs-me` across every Space the person belongs to, Portal lands on
it as a global page, and Desktop's Home shows the same answer.

## Phases

| Phase | Outcome | Ready work |
|---|---|---|
| 0. Audit | A graded findings report for the Portal and Desktop core journeys, with a visual-language recommendation (done 2026-10-06) | [Portal](https://github.com/icloudbb/buildmax/blob/718a6ab3969d35bdba7f66013d8ccfefe7549af8/docs/contribute/exploratory-runs/2026-10-06-portal-ui-journey-audit.md) and [Desktop](https://github.com/icloudbb/buildmax/blob/718a6ab3969d35bdba7f66013d8ccfefe7549af8/docs/contribute/exploratory-runs/2026-10-06-desktop-ui-journey-audit.md) reports, kept in history at commit `718a6ab3`; every finding is carried by a phase 3–4 task |
| 1. Foundation | Defined tokens with lint enforcement; visual-regression and contrast guardrails (shipped); shared primitives, used by every Portal page (shipped; no Portal surface needed a popover, so none was added); i18n infrastructure; Desktop on gui's dialogs, drawer, buttons, and icons, with one icon set for Portal, Desktop, and gui (shipped) | All shipped |
| 2. Visual-language decision | Decided 2026-10-07: refine the current neutral style ([D1](#d1-audit-before-redesign)), and the landing page shows the work that needs the person ([D6](#d6-the-landing-page-shows-the-work-that-needs-the-person)). This record and the page-system record are updated | Decision, not a task |
| 3. Portal rework | Blocker and Major findings resolved first, alternating with Desktop (tasks 22–36), then the rest | the needs-me landing, shell navigation, work naming, Administration labels, Workflow authoring, Files and Artifacts findability, and the schedule form (shipped) |
| 4. Desktop rework | Same for Desktop; `App.jsx` decomposed where the findings touch it | narrow windows, first launch, the schedule form, the diff and terminal tabs, and the needs-me Home (shipped) |
| 5. Chinese and re-audit | Complete `zh-CN` catalogs (shipped); the phase 0 journeys re-run in both locales and compared with the baseline: the [Portal](https://github.com/icloudbb/buildmax/blob/718a6ab3969d35bdba7f66013d8ccfefe7549af8/docs/contribute/exploratory-runs/2026-10-06-portal-ui-journey-audit.md) and [Desktop](https://github.com/icloudbb/buildmax/blob/718a6ab3969d35bdba7f66013d8ccfefe7549af8/docs/contribute/exploratory-runs/2026-10-06-desktop-ui-journey-audit.md) reports at commit `718a6ab3` | Ran 2026-12-03 ([Portal](https://github.com/icloudbb/buildmax/blob/f801f7344e246a098999427623f4a124b20165e5/docs/contribute/exploratory-runs/2026-12-03-portal-ui-reaudit.md), [Desktop](https://github.com/icloudbb/buildmax/blob/afa16c0a1f0e7a3ffbfa8d0109fcb4f2ab7069e6/docs/contribute/exploratory-runs/2026-12-03-desktop-ui-reaudit.md)): seven of eight baseline Majors resolved, and the eighth, Desktop D3, fixed on 2026-12-05; Portal N1, new, decided on 2026-12-10 and fixed by the cross-Space landing page; the Portal report's Minor and Cosmetic findings (N2–N9) fixed on 2026-12-11, and the Desktop report's (D7, N1–N3) on 2026-12-12; a confirmation re-audit of v0.2.0-alpha.27 on 2026-12-12 found no Blocker and one new Major, Desktop's chat Delete removing a transcript without asking, fixed with Desktop's menus moving to gui ([#976](https://github.com/icloudbb/buildmax/pull/976)), and its Minor and Cosmetic findings were fixed in [#977](https://github.com/icloudbb/buildmax/pull/977); checking the Done-when conditions afterwards found the composer's model picker and context gauge still hand-rolled, moved to gui the same day |

Phase 0 and the token, guardrail, and i18n tasks are independent and can run in
parallel. Primitive and Desktop convergence work depends on token integrity.
Rework tasks were drafted only after the audit existed, because their content
is the audit's output. Each task copies in the findings it carries, with their
screen, step, reproduction, and grade, so the reports could leave the tree.
A finding that task 16 or 20 already fixes is recorded in that task's notes
rather than drafted twice. Portal finding P22, one 1.3 MB script served
uncompressed, did not block a journey. It stays with Portal performance in R5,
as the [non-goals](#non-goals) require.

## Relationship To Existing Records

The Portal records remain the specifications for their concerns: page anatomy
and action grammar, state feedback, responsive and accessible interaction,
navigation, and work experience. This record owns the program around them: its
sequence, validation, the cross-surface presentation layer, and localization.
The page-system record's remaining items (anatomy components, sticky actions,
one status vocabulary, the operator review) are executed here. They are marked
shipped in that record as they land.

## Non-Goals

- The CLI/TUI interface.
- Desktop's data layer, a PWA, or a mobile client. These belong to the
  [client surface convergence proposal](../proposals/client-surface-convergence.md).
- New product capability. Rework changes how existing capability is presented
  and reached.
- Translating server-generated text, Agent output, or documentation beyond what
  already exists.
- Portal performance work. It stays an R5 candidate unless the audit finds
  performance blocking a journey.
- Replacing the non-author operator journey (Q7) in the Beta readiness record.

## Done When

- Every Blocker and Major finding from the phase 0 audit is resolved, or
  accepted by the maintainer with a recorded reason. The re-audit finds no new
  Blocker or Major.
- Lint enforces that no undefined custom property is referenced and no raw
  color appears outside the token file.
- Visual regression, axe including `color-contrast`, and jsx-a11y run in CI for
  Portal, Desktop, and gui.
- Desktop renders no hand-rolled overlay, button family, or icon set.
- Every user-visible string in Portal, Desktop, and gui comes from a catalog.
  `zh-CN` has no missing keys. The golden-path e2e journeys pass in both
  locales.
- The user manual, the Portal and Desktop architecture documents, and the
  current-state document describe the shipped result.

*Met 2026-12-12.* The confirmation re-audit found one new Major (Desktop's chat
Delete), so the re-audit condition did not hold as written. The maintainer
accepted closing the program once it and every other finding of that re-audit
were fixed, without a third full re-audit: the fix is a confirmation like its
neighbours', and the regression and visual suites cover it.

## Open Questions

- **Visual language.** *Resolved in phase 2:* refine the current neutral
  style. See [D1](#d1-audit-before-redesign).
- **Desktop TypeScript.** Should Desktop migrate to TypeScript? The default is
  to convert only the files the convergence touches. A full migration is taken
  only if the audit or convergence work shows untyped props causing defects.
- **Screenshot baselines.** *Resolved in phase 1:* Linux is the only
  baseline platform. Every baseline is rendered in the official Playwright
  image at the `@playwright/test` version the lockfiles pin, both by
  `./make e2e visual` locally and by the pull-request job, so a local pass and
  a CI pass are the same claim. Baselines are committed next to their specs
  under each package's `visual/__screenshots__/`, and
  `./make e2e visual --update` refreshes them. The suites render the
  production builds from fixtures rather than a deployment, which is what lets
  them gate pull requests; for the same reason Desktop's views use a fixture
  bridge instead of `wails dev`, which runs only on the macOS job and would
  have made macOS a second baseline platform. The
  [testing guide](../contribute/testing.md#screenshot-baselines) explains how to
  run, update, and review them.
- **Default Space landing page.** *Resolved in phase 2:* the question is not
  Chat or Issues but what the landing shows. Whatever page a signed-in person
  lands on shows the work that needs them; see
  [D6](#d6-the-landing-page-shows-the-work-that-needs-the-person). Since
  2026-12-10 that is a global page across the person's Spaces, and Issues is
  the default destination within a Space, as the
  [navigation record](portal-navigation-and-space-context.md#landing-on-the-work-that-needs-you)
  decides.
