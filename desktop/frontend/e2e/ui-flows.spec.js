import { test, expect } from '@playwright/test'

// Two more deterministic, credential-free checks alongside golden-path.spec.js.
// Both stay inside the React app's own state — no bound Go method that could
// hang on a native dialog (OpenFolderDialog opens a real OS picker Playwright
// cannot drive), no login.
test.beforeEach(async ({ page }) => {
  await page.goto('/')
  await expect(page.getByText('Loading…')).toHaveCount(0, { timeout: 15_000 })
})

test('opens and closes the New Project modal', async ({ page }) => {
  // Scoped to the page header: the sidebar has its own "New Project" entry
  // point (icon-only when the list is non-empty, a labeled button in the empty
  // state this fresh sandbox always shows), so that name is not unique.
  await page.locator('.page-home__header').getByRole('button', { name: 'New Project' }).click()
  const modal = page.getByRole('dialog', { name: 'New Project' })
  await expect(modal).toBeVisible()
  await expect(modal.getByRole('heading', { name: 'New Project' })).toBeVisible()

  await page.keyboard.press('Escape')
  await expect(modal).toBeHidden()
})

test('toggles the theme from the status bar', async ({ page }) => {
  const initial = await page.evaluate(() => document.documentElement.getAttribute('data-theme'))

  // The theme toggle is a global status-bar control — present even on Home and
  // pinned at the far right — not a user-menu entry. On Home it is the only
  // status-bar button, so its "…mode" aria-label pins it unambiguously.
  const themeBtn = page.locator('.workspace-statusbar__btn[aria-label$="mode"]')
  await expect(themeBtn).toBeVisible()
  await themeBtn.click()

  await expect
    .poll(() => page.evaluate(() => document.documentElement.getAttribute('data-theme')))
    .not.toBe(initial)
})

test('the New Project form keeps Create disabled until a folder is chosen', async ({ page }) => {
  await page.locator('.page-home__header').getByRole('button', { name: 'New Project' }).click()
  const modal = page.getByRole('dialog', { name: 'New Project' })
  await expect(modal).toBeVisible()

  // A name alone is not enough: the folder comes only from the native picker
  // (OpenFolderDialog), which this suite never opens, so Create stays disabled.
  // fill, not a keypress: pressing Enter with an empty name opens that picker.
  const create = modal.getByRole('button', { name: 'Create Project' })
  await expect(create).toBeDisabled()
  await modal.locator('#proj-name').fill('probe project')
  await expect(create).toBeDisabled()

  // The × closes it, a mouse path the Escape test does not cover.
  await modal.getByRole('button', { name: 'Close' }).click()
  await expect(modal).toBeHidden()
})

test('the home page shows its empty-state guidance in a fresh sandbox', async ({ page }) => {
  // Nothing to continue yet, so the heading invites a start.
  await expect(page.locator('.page-home__title')).toHaveText('Open a project to start')
  await expect(page.getByRole('heading', { name: 'Recent chats' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Recent projects' })).toBeVisible()
  // No account, no history: both collections render their empty copy, not rows.
  await expect(page.getByText('No recent chats yet.')).toBeVisible()
})

test('collapses and re-expands the sidebar', async ({ page }) => {
  const shell = page.locator('.shell')
  await expect(shell).not.toHaveClass(/shell--left-collapsed/)

  // One status-bar control both hides and shows the sidebar, so it stays
  // reachable while the sidebar is gone.
  await page.getByRole('button', { name: 'Hide sidebar' }).click()
  await expect(shell).toHaveClass(/shell--left-collapsed/)

  await page.getByRole('button', { name: 'Show sidebar' }).click()
  await expect(shell).not.toHaveClass(/shell--left-collapsed/)
})

test('a narrow window hides the sidebar and opens it over the content', async ({ page }) => {
  const shell = page.locator('.shell')
  const title = page.locator('.page-home__title')
  const lines = async () => {
    const box = await title.boundingBox()
    const lineHeight = await title.evaluate((el) => parseFloat(getComputedStyle(el).lineHeight))
    return box.height / lineHeight
  }
  for (const width of [390, 768]) {
    await page.setViewportSize({ width, height: 800 })
    // The heading keeps whole words on a line: its line count is what a
    // letter-by-letter break would inflate. Polled, because the sidebar
    // collapses a render after the resize, widening the column.
    await expect.poll(lines, { message: `${width}px heading lines` }).toBeLessThan(2.5)
  }

  await page.setViewportSize({ width: 390, height: 800 })
  await expect(shell).toHaveClass(/shell--left-collapsed/)
  await page.getByRole('button', { name: 'Show sidebar' }).click()
  await expect(shell).toHaveClass(/shell--sidebar-overlay/)
  await expect(page.locator('.sidebar')).toBeVisible()
  // Over the content, not beside it: the content column keeps the window's width.
  expect((await page.locator('.shell__main').boundingBox()).width).toBeGreaterThan(380)

  // A click outside closes it, and so does going somewhere.
  await page.locator('.sidebar-backdrop').click({ position: { x: 380, y: 400 } })
  await expect(shell).toHaveClass(/shell--left-collapsed/)
  await page.getByRole('button', { name: 'Show sidebar' }).click()
  await page.locator('.sidebar').getByRole('button', { name: 'Schedules' }).click()
  await expect(shell).toHaveClass(/shell--left-collapsed/)

  // Back at full width the remembered, shown sidebar returns beside the content.
  await page.setViewportSize({ width: 1280, height: 800 })
  await expect(shell).not.toHaveClass(/shell--left-collapsed|shell--sidebar-overlay/)
})

test('opening the server sign-in and cancelling returns to local mode', async ({ page }) => {
  await page.locator('.sidebar__user-trigger').click()
  await page.getByText('Sign in to a server', { exact: true }).click()

  const login = page.locator('.login-page')
  await expect(login).toBeVisible()
  // Sign in stays disabled with no credentials, and the submit is never clicked
  // here: it calls the Go Login binding. Cancel is pure in-app state.
  await expect(login.locator('.bm-button--primary')).toBeDisabled()

  await login.locator('.login-page__local').click()
  await expect(login).toBeHidden()
  await expect(page.locator('.page-home__title')).toHaveText('Open a project to start')
})

test('the sign-in page asks for the server before offering a way in, and switches language in place', async ({ page }) => {
  await page.locator('.sidebar__user-trigger').click()
  await page.getByText('Sign in to a server', { exact: true }).click()

  // No server is configured in this sandbox, so no methods are known yet and
  // neither the password form nor the browser button is offered.
  const login = page.locator('.login-page')
  await expect(login.getByLabel('Server address')).toHaveValue('')
  await expect(login.getByRole('button', { name: 'Continue', exact: true })).toBeDisabled()
  await expect(login.getByLabel('Password')).toHaveCount(0)
  await expect(login).not.toContainText('settings.yaml')

  await login.getByRole('button', { name: '简体中文' }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN')
  await expect(login.getByLabel('服务器地址')).toBeVisible()
  await expect(login.getByRole('button', { name: '继续', exact: true })).toBeDisabled()

  await login.getByRole('button', { name: 'English' }).click()
  await expect(login.getByLabel('Server address')).toBeVisible()
  await login.locator('.login-page__local').click()
  await expect(login).toBeHidden()
})

test('local mode offers no Issues destination', async ({ page }) => {
  // Space Issues live on a server; with no login the sidebar must not promise them.
  const primary = page.getByRole('navigation', { name: 'Primary' })
  await expect(primary.getByRole('button', { name: 'Schedules' })).toBeVisible()
  await expect(primary.getByRole('button', { name: 'Issues' })).toHaveCount(0)
})

test('switching to Chinese from the user menu translates the shell in place', async ({ page }) => {
  await page.locator('.sidebar__user-trigger').click()
  await page.getByRole('menuitemradio', { name: '简体中文' }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN')
  await expect(page.locator('.sidebar__row-label', { hasText: '定时任务' })).toBeVisible()

  await page.locator('.sidebar__user-trigger').click()
  await page.getByRole('menuitemradio', { name: 'English' }).click()
  await expect(page.locator('.sidebar__row-label', { hasText: 'Schedules' })).toBeVisible()
})
