import { expect, test } from "@playwright/test"

import { RUN_ID, reportLeftovers, session, uploadFile } from "./fixtures"

/**
 * Space storage has a browser half that nothing below the UI exercises.
 *
 * The API smoke uploads a file and reads it back through the API, which proves
 * storage works and says nothing about whether a person can find the file. The
 * tree, the folder selection, and the viewer are only assembled in the browser,
 * and they are the only way a file reaches a reader.
 */

const CONTENT = "explorer probe content\n"

test("an uploaded file is listed and readable in Files", async ({ page }) => {
  const current = await session(page)
  const name = `explorer-probe-${RUN_ID}.txt`
  await uploadFile(page, current, name, CONTENT)
  reportLeftovers(current.spaceId, [`file ${name}`])

  // Straight to the URL: a view reachable only by clicking cannot be linked,
  // and the specs beside this one hold routing to the same rule.
  await page.goto(`/#/spaces/${current.spaceId}/files`)
  await expect(page.getByRole("heading", { name: "Files", level: 1 })).toBeVisible()

  // The root folder is selected on load, which is where an upload lands.
  const entry = page.getByRole("button", { name })
  await expect(entry).toBeVisible()
  // Line icons from the shared set, not emoji that render per platform font.
  await expect(entry.locator("svg")).toHaveCount(1)
  await expect(entry).not.toContainText("📄")

  await entry.click()
  const viewer = page.getByLabel("File content")
  await expect(viewer.getByRole("heading", { name })).toBeVisible()
  await expect(viewer.locator("pre")).toHaveText(CONTENT.trim())
  await expect(viewer.locator("[role=alert]")).toHaveCount(0)
})

test("an open folder survives a reload, and Back returns to its parent", async ({ page }) => {
  const current = await session(page)
  const top = `folder-probe-${RUN_ID}`
  const name = "nested-probe.txt"
  const res = await page.request.post(`${current.apiBase}/api/spaces/${encodeURIComponent(current.spaceId)}/upload`, {
    headers: { Authorization: `Bearer ${current.token}` },
    multipart: {
      files: { name, mimeType: "text/plain", buffer: Buffer.from(CONTENT) },
      paths: `${top}/inner/${name}`,
    },
  })
  expect(res.ok(), `upload ${top}/inner/${name} → ${res.status()} ${await res.text()}`).toBeTruthy()
  reportLeftovers(current.spaceId, [`folder ${top}`])

  await page.goto(`/#/spaces/${current.spaceId}/files`)
  // The tree root and the panel title name the root the same way.
  const tree = page.getByRole("list", { name: "Folder tree" })
  await expect(tree.getByRole("button", { name: "All files", exact: true })).toBeVisible()
  await expect(page.getByRole("heading", { name: "All files", level: 2 })).toBeVisible()

  const content = page.locator(".page-explore__content-panel")
  await content.getByRole("button", { name: top }).click()
  await content.getByRole("button", { name: "inner" }).click()
  await expect(page).toHaveURL(new RegExp(`\\?folder=${encodeURIComponent(`${top}/inner`)}$`))
  await expect(content.getByRole("button", { name })).toBeVisible()

  await page.reload()
  await expect(page.getByRole("heading", { name: "inner", level: 2 })).toBeVisible()
  await expect(content.getByRole("button", { name })).toBeVisible()
  // A folder opened from a link shows where it sits in the tree.
  await expect(tree.getByRole("button", { name: "inner" })).toHaveAttribute("aria-current", "true")

  await page.goBack()
  await expect(page.getByRole("heading", { name: top, level: 2 })).toBeVisible()
  await expect(content.getByRole("button", { name: "inner" })).toBeVisible()
})
