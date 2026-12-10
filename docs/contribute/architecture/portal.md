# Portal

> **简体中文：** [阅读中文镜像](../../zh-CN/contribute/architecture/portal.md)
> **Audience:** contributors · **Status:** current

## Purpose

The Portal is the space collaboration surface under `portal/`. It is a React 19,
Vite, and TypeScript app that talks to the Go server over HTTP and WebSocket.

Portal owns the cloud/space lane:

- login/signup
- confirming or denying a CLI or Desktop sign-in
- space/space switching and settings
- conversations
- issues
- workflows and workflow runs
- run diagnostics: what a task run used, touched, spent, why it ended, and what
  confined it
- stopping a run in flight: Issue Detail offers Stop Run for a task that is still
  pending or running, and the button stays until the server's answer, because a
  started run only reaches `canceled` when its worker confirms
- repeating a finished run: the same rows offer Retry Run once the run is over,
  whatever it ended as, and show the server's own reason when it refuses
- the space audit trail, for owners
- agents
- Space-level Agent instructions, inherited by every background Agent run and
  revisioned at worker claim time; they do not alter the Tier 1 coordinator
- artifacts: the space's durable files, listed and opened at their own opaque
  address rather than through the run that produced them
- space files
- usage and webhook keys

## Current Shape

- Routes are in `portal/src/router.ts`. A few standalone pages that need no
  sign-in or Space are matched on the real path in `portal/src/main.tsx` and
  render inside only `ThemeProvider` and the root `LocaleProvider` and `ToastProvider`: the public share link
  `/shared/artifacts/<token>` and the component specimen at `/specimen`.
- `portal/src/App.tsx` gates in order: session restore, sign-in (any route
  renders the sign-in page while signed out, keeping the address), the
  `#/sign-in[/<code>]` native sign-in confirmation page, then the Space gate and
  the Space shell. The confirmation page sits before the Space gate so an
  account with no usable Space can still confirm; its states are pure functions
  in `portal/src/features/nativeSignIn/model.ts`. The SSO button passes the
  current hash route as `return_to` so the OIDC callback lands back on it.
  Session restore is `POST /api/auth/portal/session`; with no refresh cookie it
  answers 204, so a signed-out page load logs no 401.
- Pages live under `portal/src/pages/*`.
- The shell in `portal/src/layout/` states scope once. Sidebar destinations are
  links to their hash routes, so they open in a new tab and can be copied, and
  the current one carries `aria-current="page"`. Administration appears when
  the session's `system_roles` include `system_admin`: the session routes
  return them at sign-in, on load, and on every refresh, so Portal never asks
  `GET /api/admin/me`, which refuses almost everyone, to decide. The breadcrumb
  is the way back to a page's parents and leaves the page itself out, because
  the page names itself once in its H1 through gui's `PageHeader` or
  `DetailHeader`; Account, Space settings, and Administration keep their open
  section as the last crumb. Detail headers carry no "Back to" link beside it,
  and the narrow compact header shows only the Space and the menu control.
- The bare `#/` and the first page after sign-in resolve to the global
  `needsMe` route, **Waiting on you** (`features/needsMe/`), which the sidebar
  lists above the Space switcher. It renders `GET /api/needs-me` as four groups
  merged across the caller's Spaces; each item names its Space and links to
  where it is resolved in that Space: the Issue, the Task page, or the Workflow
  run that holds the request. `internal/service/needsme` owns what counts and
  the merge; Portal only presents it, and loading never reads as nothing
  waiting. Issues is the default Space destination: a Space switch from the
  landing page, the not-found page's way back, and Administration's return to
  a Space resolve to it.
- A Task is named from the `origin` every Task read carries, which the store
  reads with the Task (`internal/infra/db/task.go`, precedence in
  `internal/core/task/origin.go`): a Workflow step, else the Issue, the
  Conversation, or the Schedule. `features/tasks/label.ts` is the one place
  that turns it into a label: an Issue, a Workflow step ("QA review · Step 2"),
  or a Schedule names the Task, and the generated title is secondary; a
  Conversation's Task and a direct Agent run keep their own title. The Task
  page heading and breadcrumb, Agent run lists, and **Waiting on you** use it,
  so a reload reads the same as arriving from the origin. Opaque IDs in work
  views go through `components/CopyableId`: muted, monospace, and copyable.
- `/specimen` is a design and review artifact, not a product page: it renders the
  shared action grammar, semantic tokens, status vocabulary, and every resource
  state once, reusing the real components so a reviewer can confirm each role and
  state across themes and widths before trusting the migrated pages. The
  screenshot suite in `portal/visual/` holds it, and one page per template, to
  committed baselines and runs axe with contrast on them (see
  [testing](../testing.md#screenshot-baselines)).
- API calls live under `portal/src/features/*/api.ts` and `portal/src/lib/api`.
- Shared presentation components come from `@buildmax/gui`. Pages compose the
  page anatomy from it — `PageHeader` on collections, settings, and
  Administration, `DetailHeader` on one object's page, `CollectionFrame` around a
  collection's rows, and `EditorActions` for an editor's Save and Cancel, which
  stays at the bottom of a narrow screen. Every form control is gui's `Input`,
  `Select`, or `Textarea`, labelled by a `Field` that also carries its hint and
  error; page CSS places a field but never restyles one. Menus (the user menu and
  the breadcrumb overflow) are gui's `Menu`. Loading is a `Spinner` for a section
  and a `Skeleton` for a whole detail; a collection's loading goes through
  `CollectionFrame`, which shows no count or pagination before the answer.
  Transient success confirmations whose effect is already on the page (a model
  added, a Space's owner or tier changed, an administrator granted or revoked, a
  password changed) are toasts from `useToast()`; failures and anything to act
  on stay inline, on their object. Icons come from gui's icon set, the same one
  Desktop draws; Portal keeps no SVG files of its own.
- Colors, shadows, the overlay, and the monospace stack come from the semantic
  tokens in `gui/src/theme.css`, which defines each one for the light and the
  dark theme. gui's `ThemeProvider` follows the operating system's
  `prefers-color-scheme` until the person picks a theme with the toggle; only
  that pick is stored, under `buildmax_theme`, and `index.html` applies the
  same rule before the bundle loads. Portal CSS holds no color literal and references no custom
  property that no stylesheet defines; Stylelint enforces both (see
  [conventions](../conventions.md#colors-come-from-theme-tokens)).
- The shared `Button` and `IconButton` own action appearance, target size, focus,
  and busy state. Portal owns placement and permission decisions. Collection
  creation stays in the header, while an empty state explains what is missing.
  Issue Detail opens in read mode with its result and next action before editing.
  Its Run action stays on the Issue: the started line links to the new Task or
  workflow run, and the page refreshes while that run is in flight. With no
  executor, Run is disabled with the reason and the next step, and
  `features/issues/execution.ts` decides both that and the Executor field's
  hint. The Issue flow response lists Agent runs and Workflow runs as one
  newest-first list, so the Overview's **Latest run** is its first entry, and
  `features/issues/result.ts` decides what any run produced — its files and its
  text — for both **Latest run** and the Results tab, so they cannot disagree.
  `CreateAgentModal` loads its own options and creates the Agent, so the
  Agents page, the New Issue dialog, and Issue Detail open the same dialog.
  Task Detail and conversation task cards use the same action roles; the Chat
  start page owns its heading and keyboard-operated tabs.
  Workflow Detail drives lifecycle through explicit actions rather than a status
  control: authoring offers Save as draft and Publish, a published read view
  offers Run, and Archive is a separate action. Version history opens from a
  header button and the opaque workflow id is not shown. Its definition editor
  is flow-first: the React Flow canvas fills the page while name and description
  collapse into a Settings drawer, and it has two modes over one draft state
  (`useWorkflowSteps`) — the visual canvas (nodes are steps, edges are `needs`, a
  node inspector edits the rest, including an editable node id whose rename
  rewrites every reference) and a raw JSON view. `steps.ts` stays the one
  serialize/parse/validate authority and preserves `input_schema`, `result`, and
  `output_schema` verbatim.
  The read-only run and plan graphs keep using `WorkflowGraph`; only the editor
  depends on `@xyflow/react`. See
  [workflow visual editor](../../design/portal-workflow-visual-editor.md).
  Agent Detail does the same for Run, configuration Save, and schedule creation;
  its tabs are keyboard operated and schedule cards own their retry state.
  Artifacts own upload as the collection action; detail and sharing controls
  use the shared action roles, and preview retry stays inside the preview.
  Administration, Space settings, Files, Marketplace, and sign-in use the same
  roles. Portal CSS defines no button geometry, color, or focus rule of its own:
  a page passes a class to `Button` only for placement. An in-flight action sets
  `busy` rather than swapping its label.
- Interface text comes from `portal/src/i18n/`: one file per area, each holding
  the English and Simplified Chinese messages together, merged in `index.ts`.
  Components call `useT()`; `MessageKey` types every key, and
  `catalog.test.ts` fails when a key lacks Chinese or its placeholders differ.
  `LocaleProvider` from `@buildmax/gui` wraps every root in `main.tsx`; the
  language is chosen in the user menu, stored per browser, and defaults from
  the browser language. Help follows it, so the manual and the interface never
  disagree. Every status label comes from gui's one status vocabulary —
  `StatusLabel`, or `useStatusLabel()` where only text fits — whichever case the
  server stored the value in; `taskStatus()` in `features/conversations/thread.ts`
  presents a Task awaiting an answer as `needs_answer`. Text the server
  returns is shown as received. Dates render in the interface language through
  `lib/dateFormat.ts` (`useRelativeTime`, `useTimestamp`) at render time, never
  in a mapped field. Each area has a `portal/e2e/locale-*.spec.ts` browser check
  that renders it in Chinese. The glossary is in the
  [UI experience program](../../design/ui-experience-program.md).
- Cross-cutting state lives in `portal/src/contexts/` — `AppContext`,
  `AuthContext`, `SpaceContext`, and `WebSocketContext`, which carries
  conversation streaming. `SpaceContext` reads the current role only from the
  roster fetched for the current Space, and adopts a Space a route names that
  its list lacks — one joined or created since the list loaded — by listing
  again once. Both rules are pure functions in `state/spaceSelection.ts`.
- The HTTP layer is `portal/src/lib/api/` (`client`, `mappers`, `types`, plus
  `sse` and `ws` for streaming transports). `ApiRequestError` carries the
  status and, on the few refusals that have one, the server's stable `code`,
  which a page keys its own wording on instead of showing the server's sentence.
- `portal/src/features/conversations/` draws the transcript and, in the same
  thread, one card per background task the conversation started. The cards are
  read from the tasks route and reloaded on every invalidation the socket
  reports, so what a run produced does not depend on the summary Tier 1 writes
  about it. `thread.ts` decides the order.
- `portal/src/features/runs/` reads a task run's trace summary, where the run
  came from, and the managed
  model calls the deployment served for it, and `portal/src/features/audit/`
  reads the space audit trail. Both keep their
  display decisions in a pure module — `summary.ts`, `spend.ts`, and
  `describe.ts` — rather
  than inside the component, because Portal has no DOM test environment and the
  judgements worth pinning are exactly the ones that would otherwise go
  untested: an unsandboxed run must say so, an unrecorded boundary is not the
  same as an unconfined one, an empty model-call ledger is not the same as a
  run that spent nothing, and an audit action this Portal does not recognise is
  shown verbatim rather than hidden.

## Testing

Unit tests are Vitest over pure modules; `vite.config.ts` excludes `e2e/` from
them. Portal has no DOM test environment, so display decisions live in pure
modules — `features/runs/summary.ts`, `features/runs/spend.ts`,
`features/audit/describe.ts`, `features/usage/pressure.ts`,
`features/conversations/thread.ts`, `features/runs/origin.ts`,
`features/artifacts/display.ts`, `features/issues/execution.ts`,
`features/issues/result.ts` — where they
can be asserted without one. The
artifact one mirrors a server authorization rule to decide whether to offer a
delete button, so it is pinned in both directions: a mirror that drifts either
shows a button that is refused or hides one that would have worked.

`portal/e2e/` holds Playwright specs, run by `./make e2e` against a deployment.
They cover only what a browser can show: that the published bundle works
against a real server. The API-level flow belongs to `./make kind smoke`, and
repeating it here would be slower and no more informative.

`./make e2e` issues the login codes, because a code arrives out of band by
design and the browser cannot fetch one. Playwright's global setup signs in and
saves a session per role — the deployment administrator and an account holding
no grant — which is also why signing in is not a separate spec: a break in it
fails the whole suite before the first test. Two accounts exist because a
role-specific view can only be proved by someone who does not have the role.

`./make e2e` defaults to the kind deployment; `./make e2e compose` runs the same
specs against the quickstart stack; `./make e2e local` starts a Compose stack,
runs them, and takes it down again, which is the shape to use when nothing is
running yet. Both attached targets are in `deployment-smoke.yml`, because the
two differ in ways a browser can see. kind serves Portal and server from one
ingress, so the bundle's API base is same-origin; Compose publishes them on
separate ports, so it is absolute. A spec that needs to know is told through
`BUILDMAX_E2E_API_BASE` rather than assuming either shape — the task runner
passes whichever it just pointed the browser at. Every run writes its evidence
to `.artifacts/e2e/portal/`, cleared beforehand so a failure's traces are never
mixed with an older run's, alongside a note naming the deployment and the
command that reproduces it.

`run-trace.spec.ts` is the exception to "seed nothing". The run trace view
opens only from an issue's outputs, and the API-level smoke creates a
conversation task, which has none — so the spec creates the issue and agent run
through the API before reading the result through the UI. That keeps the pure
module's claim about boundaries honest in the one place it is actually shown:
`summary.ts` proves the wording, this proves a real run reaches it.

## Product Boundary

Portal is the cloud space workspace. CLI and Desktop are the local execution
lane. Desktop may bridge to Portal later, but Portal remains the place for
space administration, issue/workflow management, space files, governance, and
cloud results.
