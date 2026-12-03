import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'

import { test, expect } from '@playwright/test'

// A terminal's earlier output is still there after the person visits another
// view and comes back. Driven through the real bridge: a real PTY, a real
// shell. The project it needs is opened through the binding, since the native
// folder picker cannot be driven, and removed afterwards so the other specs
// still see a fresh sandbox.
test('a terminal keeps its output across other views and the sign-in page', async ({ page }) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'buildmax-terminal-probe-'))
  await page.goto('/')
  await expect(page.getByText('Loading…')).toHaveCount(0, { timeout: 15_000 })
  const project = await page.evaluate((folder) => window.go.desktop.App.OpenProject(folder, 'terminal-probe'), dir)
  try {
    await page.reload()
    await expect(page.getByText('Loading…')).toHaveCount(0, { timeout: 15_000 })
    const openProject = () => page.locator('.page-home__item', { hasText: 'terminal-probe' }).click()
    await openProject()
    await page.getByRole('button', { name: 'New terminal' }).click()

    const rows = page.locator('.terminal-pane:not(.terminal-pane--hidden) .xterm-rows')
    await expect(rows).toBeVisible()
    // Typed once the shell has drawn its prompt, so the line is not eaten by
    // shell startup.
    await expect.poll(async () => (await rows.textContent()).trim().length, { timeout: 15_000 }).toBeGreaterThan(0)
    await page.keyboard.type('echo scrollback-$((40+2))-probe\n')
    await expect(rows).toContainText('scrollback-42-probe', { timeout: 15_000 })

    await page.locator('.sidebar').getByRole('button', { name: 'Schedules' }).click()
    await expect(page.getByRole('heading', { name: 'Schedules', level: 1 })).toBeVisible()
    // The sign-in page replaces the whole shell; opening and leaving it must
    // not dispose the terminal's emulator, which held the only copy of its
    // output (the shell itself survives either way).
    await page.locator('.sidebar__user-trigger').click()
    await page.getByText('Sign in to a server', { exact: true }).click()
    await expect(page.locator('.login-page')).toBeVisible()
    await page.locator('.login-page__local').click()
    await page.locator('.sidebar').getByRole('button', { name: 'Home' }).click()
    if (await page.locator('.page-home').isVisible()) await openProject()

    await expect(rows).toContainText('scrollback-42-probe')
  } finally {
    if (!page.isClosed()) await page.evaluate((id) => window.go.desktop.App.DeleteProject(id, true), project.id)
    fs.rmSync(dir, { recursive: true, force: true })
  }
})
