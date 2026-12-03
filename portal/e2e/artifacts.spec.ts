import { expect, test } from "@playwright/test"

import { reportLeftovers, session, tagged } from "./fixtures"

test("an uploaded artifact has a navigable row, action roles, and a recoverable preview", async ({ page }) => {
  const current = await session(page)
  const filename = `${tagged("artifact-preview")}.txt`
  await page.goto(`/#/spaces/${current.spaceId}/artifacts`)

  await expect(page.getByRole("heading", { name: "Artifacts", exact: true })).toBeVisible()
  await expect(page.getByRole("button", { name: "Upload a file" })).toHaveClass(/bm-button--primary/)
  await expect(page.getByRole("heading", { name: "All Artifacts" })).toHaveCount(0)

  const uploaded = page.waitForResponse((response) =>
    response.request().method() === "POST" && /\/api\/spaces\/[^/]+\/artifacts$/.test(response.url()))
  await page.locator(".artifact-list__file-input").setInputFiles({
    name: filename,
    mimeType: "text/plain",
    buffer: Buffer.from("artifact preview probe\n"),
  })
  const uploadResponse = await uploaded
  expect(uploadResponse.ok()).toBeTruthy()
  const artifact = (await uploadResponse.json()) as { id: string }
  reportLeftovers(current.spaceId, [`artifact ${artifact.id}`])

  const row = page.locator(".artifact-row").filter({ has: page.getByRole("link", { name: filename }) })
  await expect(row.getByRole("button", { name: "Download" })).toHaveClass(/bm-button--secondary/)
  await expect(row.getByRole("button", { name: "Delete" })).toHaveClass(/bm-button--danger/)

  let failPreview = true
  await page.route(new RegExp(`/api/artifacts/${artifact.id}/content$`), async (route) => {
    if (!failPreview) return route.continue()
    failPreview = false
    await route.fulfill({ status: 500, contentType: "application/json", body: JSON.stringify({ error: "injected preview failure" }) })
  })
  await row.getByRole("link", { name: filename }).click()
  await expect(page.getByRole("heading", { name: filename, level: 1 })).toBeVisible()
  await expect(page.getByRole("button", { name: "Download" })).toHaveClass(/bm-button--secondary/)
  await expect(page.getByRole("button", { name: "Share" })).toHaveClass(/bm-button--secondary/)
  await expect(page.getByRole("button", { name: "Delete" })).toHaveClass(/bm-button--danger/)

  const preview = page.locator(".artifact-preview")
  await expect(preview.getByRole("alert")).toContainText("injected preview failure")
  await preview.getByRole("button", { name: "Retry preview" }).click()
  await expect(preview.getByText("artifact preview probe")).toBeVisible()
  await expect(preview.getByRole("alert")).toHaveCount(0)

  await page.getByRole("button", { name: "Share" }).click()
  const share = page.getByRole("dialog", { name: "Share this artifact" })
  await expect(share.getByRole("button", { name: "Create public link" })).toHaveClass(/bm-button--primary/)
})

test("shared artifacts are marked, filterable, and found by name", async ({ page }) => {
  const current = await session(page)
  const tag = tagged("artifact-filter").replace(/\s+/g, "-")
  const upload = async (filename: string) => {
    const res = await page.request.post(`${current.apiBase}/api/spaces/${encodeURIComponent(current.spaceId)}/artifacts`, {
      headers: { Authorization: `Bearer ${current.token}` },
      multipart: { file: { name: filename, mimeType: "text/plain", buffer: Buffer.from("artifact filter probe\n") } },
    })
    expect(res.ok(), `upload ${filename} → ${res.status()} ${await res.text()}`).toBeTruthy()
    return ((await res.json()) as { id: string }).id
  }
  const sharedName = `${tag}-shared.txt`
  const plainName = `${tag}-plain.txt`
  const sharedId = await upload(sharedName)
  const plainId = await upload(plainName)
  reportLeftovers(current.spaceId, [`artifact ${sharedId}`, `artifact ${plainId}`])

  const shareRes = await page.request.post(`${current.apiBase}/api/artifacts/${encodeURIComponent(sharedId)}/shares`, {
    headers: { Authorization: `Bearer ${current.token}` },
  })
  test.skip(shareRes.status() === 503, "public sharing is not enabled on this deployment")
  expect(shareRes.ok(), `share → ${shareRes.status()} ${await shareRes.text()}`).toBeTruthy()
  const share = (await shareRes.json()) as { token: string }

  await page.goto(`/#/spaces/${current.spaceId}/artifacts`)
  const rowFor = (filename: string) =>
    page.locator(".artifact-row").filter({ has: page.getByRole("link", { name: filename }) })

  // Searching narrows the list on the server, so both rows appear even when
  // the space holds more than one page of artifacts.
  const searched = page.waitForResponse((r) => r.url().includes(`q=${encodeURIComponent(tag)}`))
  await page.getByRole("searchbox", { name: "Search artifacts by name" }).fill(tag)
  const listed = await searched
  expect(await listed.text(), "a listing never carries a share token").not.toContain(share.token)
  await expect(rowFor(sharedName).getByText(/^Public link · expires /)).toBeVisible()
  await expect(rowFor(plainName)).toBeVisible()
  await expect(rowFor(plainName).getByText(/Public link/)).toHaveCount(0)

  await page.getByRole("checkbox", { name: "Shared only" }).check()
  await expect(rowFor(sharedName)).toBeVisible()
  await expect(rowFor(plainName)).toHaveCount(0)
})
