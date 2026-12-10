import { expect, test, type Page } from "@playwright/test"

import { createSpace, getJSON, patchJSON, postJSON, reportLeftovers, session, tagged, type Session } from "./fixtures"

/**
 * The page a person lands on is the work waiting on them in every Space they
 * belong to (docs/design/portal-navigation-and-space-context.md, "Landing on
 * the work that needs you"). The case seeds a fresh Space and finds its items
 * by that Space's name, since the page also lists what earlier runs left in
 * the smoke account's other Spaces.
 *
 * Only a real worker failing a run, a real Workflow run opening a request, and
 * the mock model asking a question prove the four groups end to end. The
 * question needs the kind mock's control route; elsewhere that group is
 * skipped and the other three are still checked.
 */

// The workers have to start; this allows for cold ones.
const RUN_TIMEOUT_MS = 150_000

// Every Space this spec creates starts with this, so a run can tell its own
// leftovers from the rest of the account's work.
const SPACE_PREFIX = "Needs me"

interface Seeded {
  space: Session
  spaceName: string
  issueId: string
  issueTitle: string
  failedTaskId: string
  workflowRunId: string
  askingTaskId: string | null
}

function inSpace(current: Session, spaceId: string): Session {
  return { ...current, spaceId, space: `${current.apiBase}/api/spaces/${encodeURIComponent(spaceId)}` }
}

async function pollTask(page: Page, current: Session, taskId: string, done: (task: { status: string; awaiting_answer?: boolean }) => boolean) {
  await expect
    .poll(
      async () => {
        const task = await getJSON<{ status: string; awaiting_answer?: boolean }>(page, `${current.space}/tasks/${encodeURIComponent(taskId)}`, current)
        return done(task) ? "settled" : `${task.status}${task.awaiting_answer ? " (asking)" : ""}`
      },
      { message: `task ${taskId} did not settle`, timeout: RUN_TIMEOUT_MS, intervals: [2_000] },
    )
    .toBe("settled")
}

async function seed(page: Page, current: Session): Promise<Seeded> {
  const spaceName = tagged(SPACE_PREFIX)
  const created = await createSpace(page, current, spaceName)
  const space = inSpace(current, created.id)
  const members = await getJSON<{ user_id: string }[]>(page, `${space.space}/members`, space)
  const me = members[0].user_id

  // A failed run: an Agent whose required Secret grant an owner disabled is
  // refused when its run starts. Run on an Issue the caller owns, it also puts
  // that Issue in attention.
  const secret = await postJSON<{ id: string }>(page, `${space.space}/secrets`, space, {
    name: tagged("needs-me-secret"),
    items: { TOKEN: "not-a-real-token" },
  })
  const blocked = await postJSON<{ id: string }>(page, `${space.space}/agents`, space, {
    name: tagged("Needs me blocked agent"),
    description: "Created by the Portal browser tests.",
    instructions: "Reply with exactly: deployment smoke ok",
    secret_consumption: { env: [{ secret: secret.id, item: "TOKEN", env_name: "BLOCKED_TOKEN" }] },
  })
  const disabled = await page.request.put(`${space.space}/secrets/${encodeURIComponent(secret.id)}/state`, {
    headers: { Authorization: `Bearer ${space.token}` },
    data: { state: "disabled" },
  })
  expect(disabled.ok(), `disable the Secret → ${disabled.status()} ${await disabled.text()}`).toBeTruthy()
  const issueTitle = tagged("Needs me failing issue")
  const issue = await postJSON<{ id: string }>(page, `${space.space}/issues`, space, {
    title: issueTitle,
    owner_id: me,
    executor_kind: "agent",
    executor_id: blocked.id,
  })
  const failed = await postJSON<{ id: string }>(page, `${space.space}/issues/${encodeURIComponent(issue.id)}/agent-runs`, space, {})

  // A pending Workflow request: a published Workflow whose first step waits on a person.
  const workflow = await postJSON<{ id: string }>(page, `${space.space}/workflows`, space, {
    name: tagged("Needs me sign-off"),
    definition: JSON.stringify({
      schema_version: 1,
      nodes: [{ id: "approve", type: "human_input", input: { instruction: "Approve the needs-me release notes?" } }],
    }),
  })
  await patchJSON(page, `${space.space}/workflows/${encodeURIComponent(workflow.id)}`, space, { status: "published" })
  const started = await postJSON<{ run: { id: string } }>(page, `${space.space}/workflows/${encodeURIComponent(workflow.id)}/runs`, space, {})

  // A run waiting for an answer: the mock model asks, reserved for this run's
  // own input so no other caller takes the armed call.
  const asker = await postJSON<{ id: string }>(page, `${space.space}/agents`, space, {
    name: tagged("Needs me asking agent"),
    description: "Created by the Portal browser tests.",
    instructions: "Ask which checklist to use, then summarize.",
  })
  const marker = `needs-me-${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`
  // Armed after the create, whose title is its one synchronous model call; the
  // next call carrying the marker is the worker's first turn. A deployment
  // without the mock's control route refuses the arm, and the case skips the
  // group rather than wait for a question that never comes.
  const asking = await postJSON<{ id: string }>(page, `${space.space}/agents/${encodeURIComponent(asker.id)}/tasks`, space, {
    input: `Ask which checklist to use before summarizing (${marker}).`,
  })
  const arm = await page.request.post("/smoke-llm/control/toolcall", {
    data: { name: "AskUser", args: { questions: [{ question: "Which checklist should the summary follow?" }] }, times: 1, match: marker },
  })
  const askingTaskId = arm.ok() ? asking.id : null

  reportLeftovers(space.spaceId, [
    `space ${space.spaceId}`,
    `secret ${secret.id}`,
    `agent ${blocked.id}`,
    `agent ${asker.id}`,
    `issue ${issue.id}`,
    `workflow ${workflow.id}`,
    `workflow run ${started.run.id}`,
  ])

  await pollTask(page, space, failed.id, (task) => task.status === "FAILED")
  if (askingTaskId) await pollTask(page, space, askingTaskId, (task) => task.status === "SUCCEEDED" && task.awaiting_answer === true)

  return {
    space,
    spaceName,
    issueId: issue.id,
    issueTitle,
    failedTaskId: failed.id,
    workflowRunId: started.run.id,
    askingTaskId,
  }
}

interface NeedsMeRequests {
  workflow_requests: { items: { space_id: string; space_name: string; request: { workflow_run_id: string } }[] }
}

/**
 * Pending requests are listed oldest first, ten at most, so requests earlier
 * runs of this spec left open would in time hide this run's. Cancel theirs,
 * and only theirs: the Spaces this spec created, other than the one in use.
 */
async function cancelEarlierRequests(page: Page, current: Session, keepSpaceId: string): Promise<void> {
  const needs = await getJSON<NeedsMeRequests>(page, `${current.apiBase}/api/needs-me`, current)
  for (const { space_id: spaceId, space_name: name, request } of needs.workflow_requests.items) {
    if (spaceId === keepSpaceId || !name.startsWith(`${SPACE_PREFIX} `)) continue
    await cancelRun(page, inSpace(current, spaceId), request.workflow_run_id)
  }
}

async function cancelRun(page: Page, space: Session, runId: string): Promise<void> {
  const res = await page.request.post(`${space.space}/workflow-runs/${encodeURIComponent(runId)}/cancel`, {
    headers: { Authorization: `Bearer ${space.token}` },
  })
  expect(res.ok(), `cancel workflow run ${runId} → ${res.status()} ${await res.text()}`).toBeTruthy()
}

async function expectNoHorizontalOverflow(page: Page): Promise<void> {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
  expect(overflow).toBeLessThanOrEqual(0)
}

test("the bare address lands on the work waiting across every Space", async ({ page }) => {
  await session(page)
  await expect(page.getByRole("heading", { level: 1, name: "Waiting on you" })).toBeVisible()
  const nav = page.getByLabel("Sidebar", { exact: true }).getByRole("navigation", { name: "Primary" })
  await expect(nav.getByRole("link", { name: "Waiting on you" })).toHaveAttribute("aria-current", "page")
})

test("the work waiting on a person in another Space is listed, and each item opens where it is resolved", async ({ page }) => {
  test.setTimeout(RUN_TIMEOUT_MS * 2 + 60_000)
  const current = await session(page)
  const seeded = await seed(page, current)
  await cancelEarlierRequests(page, current, seeded.space.spaceId)
  // The account's own Space stays current: the seeded work waits elsewhere,
  // which is the case the landing page exists for.
  await page.goto("/")
  await expect(page.getByRole("heading", { level: 1, name: "Waiting on you" })).toBeVisible()

  const attention = page.getByRole("region", { name: /Your Issues that need attention/ })
  const failedRuns = page.getByRole("region", { name: /Failed runs/ })
  const requests = page.getByRole("region", { name: /Workflow requests to answer/ })
  const awaiting = page.getByRole("region", { name: /Runs waiting for your answer/ })
  const inSeeded = { hasText: seeded.spaceName }

  const issueLink = attention.getByRole("link", { name: new RegExp(seeded.issueTitle) })
  await expect(issueLink).toContainText(seeded.spaceName)
  await expect(issueLink).toContainText("Its latest run failed")
  // A run that failed before it started is named by the Issue it serves.
  const failedLink = failedRuns.getByRole("link").filter(inSeeded)
  await expect(failedLink).toContainText(seeded.issueTitle)
  await expect(failedLink).toContainText("This Agent's Secret grant is disabled")
  const requestLink = requests.getByRole("link", { name: /Approve the needs-me release notes\?/ }).filter(inSeeded)
  await expect(requestLink).toBeVisible()
  const awaitingLink = awaiting.getByRole("link").filter(inSeeded)
  if (seeded.askingTaskId) {
    await expect(awaitingLink).toContainText("Needs your answer")
  }

  // Every width and both languages, without page-level horizontal scroll.
  const main = page.getByRole("main")
  for (const locale of ["en", "zh-CN"]) {
    await page.evaluate((value) => localStorage.setItem("buildmax_locale", value), locale)
    for (const width of [390, 768, 1280]) {
      await page.setViewportSize({ width, height: 900 })
      await page.reload()
      await expect(page.getByRole("heading", { level: 1, name: locale === "en" ? "Waiting on you" : "等待你处理" })).toBeVisible()
      // The Issue, and its failed run named after it.
      await expect(main.getByText(seeded.issueTitle)).toHaveCount(2)
      await expect(main.getByText(seeded.issueTitle).first()).toBeVisible()
      await expectNoHorizontalOverflow(page)
    }
  }
  await page.evaluate(() => localStorage.setItem("buildmax_locale", "en"))
  await page.setViewportSize({ width: 1280, height: 900 })
  // The language is read when the app loads; a hash change alone keeps Chinese.
  await page.reload()

  // Each item opens where it is resolved, in the Space it waits in.
  const spacePath = `#/spaces/${seeded.space.spaceId}`
  await issueLink.click()
  await expect(page).toHaveURL(new RegExp(`${spacePath}/issues/${seeded.issueId}$`))
  await page.goto("/")
  await failedLink.click()
  await expect(page).toHaveURL(new RegExp(`${spacePath}/tasks/${seeded.failedTaskId}$`))
  await page.goto("/")
  await requestLink.click()
  await expect(page).toHaveURL(new RegExp(`${spacePath}/workflow-runs/${seeded.workflowRunId}$`))
  await expect(page.getByRole("region", { name: "Request from step approve" })).toBeVisible()
  if (seeded.askingTaskId) {
    await page.goto("/")
    await awaitingLink.click()
    await expect(page).toHaveURL(new RegExp(`${spacePath}/tasks/${seeded.askingTaskId}$`))
  }

  // Leave no request open for the next run to page past.
  await cancelRun(page, seeded.space, seeded.workflowRunId)
})
