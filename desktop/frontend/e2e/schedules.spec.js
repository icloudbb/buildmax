import { test, expect } from '@playwright/test'

// The New Schedule dialog against the real Go check, at the native window's
// default height. The dialog is cancelled rather than saved: a saved schedule
// would fire a model run in this sandbox.
test.use({ viewport: { width: 1280, height: 800 } })

test.beforeEach(async ({ page }) => {
  await page.goto('/')
  await expect(page.getByText('Loading…')).toHaveCount(0, { timeout: 15_000 })
  await page.locator('.sidebar__row-label', { hasText: 'Schedules' }).click()
  await page.locator('.page-schedules').getByRole('button', { name: 'New Schedule' }).click()
})

test('the schedule dialog words its errors, keeps its footer in view, and clears each fixed field', async ({ page }) => {
  const form = page.getByRole('dialog', { name: 'New schedule' })
  const zone = await page.evaluate(() => Intl.DateTimeFormat().resolvedOptions().timeZone)

  await expect(form.getByLabel('Timezone')).toHaveValue(zone)
  await expect(form.getByText(`Next runs (${zone})`)).toBeVisible()

  await form.getByLabel('Cron').fill('every 5 minutes')
  await form.getByRole('button', { name: 'Create schedule' }).click()

  const promptError = form.getByText('Enter a prompt: what the agent should do each time.')
  const cronError = form.getByText(/^This is not a cron expression/)
  await expect(promptError).toBeVisible()
  await expect(cronError).toBeVisible()
  await expect(form.getByLabel('Prompt')).toBeFocused()
  await expect(form.getByRole('button', { name: 'Create schedule' })).toBeInViewport({ ratio: 1 })
  await expect(cronError).toBeInViewport()

  await form.getByLabel('Prompt').fill('Summarize what changed overnight.')
  await expect(promptError).toBeHidden()
  await expect(cronError).toBeVisible()

  await form.getByLabel('Cron').fill('*/5 * * * *')
  await expect(cronError).toBeHidden()
  await expect(form.getByText(`Next runs (${zone})`)).toBeVisible()

  await form.getByLabel('Timezone').fill('Mars/Olympus')
  await expect(form.getByText('This is not a known timezone. Use an IANA name, such as Asia/Shanghai.')).toBeVisible()
  await form.getByLabel('Timezone').fill('Asia/Shanghai')
  await expect(form.getByText('Next runs (Asia/Shanghai)')).toBeVisible()

  await form.getByRole('button', { name: 'Cancel' }).click()
  await expect(form).toBeHidden()
})

test('dismissing the schedule dialog returns focus to New Schedule', async ({ page }) => {
  const form = page.getByRole('dialog', { name: 'New schedule' })
  await expect(form).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(form).toBeHidden()
  await expect(page.locator('.page-schedules').getByRole('button', { name: 'New Schedule' })).toBeFocused()
})
