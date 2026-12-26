import { expect, test, type Page } from '@playwright/test'

test.beforeEach(({ page }) => {
  page.on('pageerror', (error) => expect(error).toBeUndefined())
  page.on('console', (message) => expect(message.type(), message.text()).not.toBe('error'))
})

async function open(page: Page, name: string) {
  await page.goto('/')
  await page.getByRole('navigation').getByRole('link', { name }).click()
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible()
}

test('live page shows the present state', async ({ page }) => {
  await page.goto('/')

  await expect(page.getByText('3.24 kW')).toBeVisible()
  await expect(page.getByText('Producing')).toBeVisible()
  await expect(page.getByText('82.4 MWh')).toBeVisible()
})

test('history shows a day, a month and a year', async ({ page }) => {
  await open(page, 'History')
  await page.getByRole('button', { name: 'Previous day' }).click()
  const chart = page.getByRole('img', { name: /^Power\./ })
  await chart.focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByRole('status')).toContainText('W')

  await page.getByText('Month', { exact: true }).click()
  await page.getByRole('button', { name: 'Previous month' }).click()
  const bars = page.getByRole('group', { name: 'Energy per day' }).getByRole('img')
  await expect(bars.nth(27)).toBeAttached()
  await bars.first().focus()
  await expect(page.getByRole('status')).toContainText('kWh')

  await page.getByText('Year', { exact: true }).click()
  await expect(page.getByRole('group', { name: 'Energy per month' })).toBeVisible()
})

test('technical page shows both DC inputs', async ({ page }) => {
  await open(page, 'Technical')
  await page.getByLabel('Day', { exact: true }).fill(await yesterday(page))

  await expect(page.getByText('Input 2').first()).toBeVisible()
  await expect(page.getByRole('img', { name: /^DC current/ })).toBeVisible()
  await page.getByText('Show as table').first().click()
  await expect(page.getByRole('region', { name: 'DC voltage' }).getByRole('columnheader', { name: 'Input 1' })).toBeVisible()
})

test('events are listed', async ({ page }) => {
  await open(page, 'Events')

  await expect(page.getByText('Power limitation 20%').first()).toBeVisible()
  await expect(page.getByText('⚠ Still open')).toBeVisible()
})

test('a report can be downloaded and follows price changes', async ({ page, isMobile }) => {
  test.skip(isMobile, 'changes shared data, so it runs once')
  await open(page, 'Reports')
  await page.getByLabel('Period').selectOption('Last year')
  const download = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Download PDF' }).click()
  expect((await download).suggestedFilename()).toMatch(/^solar-report-.*\.pdf$/)

  await open(page, 'Settings')
  await page.getByLabel('From', { exact: true }).fill('2030-01-01')
  await page.getByLabel('Euros per kWh').fill('0.387')
  await page.getByRole('button', { name: 'Save price' }).click()
  await expect(page.getByText('€0.387')).toBeVisible()
  page.on('dialog', (dialog) => void dialog.accept())
  await page.getByRole('button', { name: 'Delete price from 01/01/2030' }).click()
  await expect(page.getByText('€0.387')).toBeHidden()
})

test('no page scrolls sideways', async ({ page }) => {
  await page.goto('/')
  for (const link of await page.getByRole('navigation').getByRole('link').all()) {
    await link.click()
    await page.waitForLoadState('networkidle')
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
    expect(overflow, page.url()).toBeLessThanOrEqual(0)
  }
})

const yesterday = (page: Page) =>
  page.evaluate(() => new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Rome' }).format(Date.now() - 86_400_000))
