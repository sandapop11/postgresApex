import { expect, test, type Locator, type Page } from '@playwright/test'

/**
 * Phase-1 exit criteria, exercised against the demo ERP (workspace "demo", app 100).
 * Run scripts/demo-setup.ps1 first; it also resets the demo data. The tests create orders,
 * so they assert relative changes (row counts, newest order) rather than seed totals.
 */

const WS = 'demo'
const APP = 100

function password(env: 'APX_DEMO_ADMIN_PASSWORD' | 'APX_DEMO_VIEWER_PASSWORD'): string {
  const v = process.env[env]
  if (!v) throw new Error(`${env} must be set to the demo user's password (see README.md)`)
  return v
}

const pageUrl = (no: number, items: Record<string, string | number> = {}) => {
  const qs = new URLSearchParams(Object.entries(items).map(([k, v]) => [k, String(v)])).toString()
  return `/w/${WS}/app/${APP}/page/${no}${qs ? `?${qs}` : ''}`
}

async function login(page: Page, user: 'admin' | 'viewer') {
  await page.goto(`/w/${WS}/login`)
  await page.getByLabel('Username').fill(user)
  await page.getByLabel(label('Password'))
    .fill(password(user === 'admin' ? 'APX_DEMO_ADMIN_PASSWORD' : 'APX_DEMO_VIEWER_PASSWORD'))
  await page.getByRole('button', { name: 'Sign in' }).click()
  // Without ?next=, login lands on the home page of the workspace's only app.
  await expect(page).toHaveURL(new RegExp(`/w/${WS}/app/${APP}/page/1$`))
}

/** Exact label text; a required item's label also shows ' *'. */
const label = (text: string) => new RegExp(`^${text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}( \\*)?$`)

// 1x1 PNG.
const PNG = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
  'base64',
)

// --- Orders grid (page 2) helpers --------------------------------------------------------------

const ordersGrid = (page: Page) => page.getByRole('table')
const gridRows = (page: Page) => ordersGrid(page).locator('tbody tr')
const headerButton = (page: Page, heading: string) =>
  ordersGrid(page).locator('thead').getByRole('button', { name: new RegExp(`^${heading}( [▲▼])?$`) })

/** Total row count shown under the grid ("N rows"). */
async function gridTotal(page: Page): Promise<number> {
  const t = page.getByText(/^\d+ rows$/)
  await expect(t).toBeVisible()
  return Number((await t.textContent())!.split(' ')[0])
}

async function columnIndex(page: Page, heading: string): Promise<number> {
  const heads = await ordersGrid(page).locator('thead tr').first().locator('th').allTextContents()
  const i = heads.findIndex((h) => h.replace(/ [▲▼]$/, '') === heading)
  if (i < 0) throw new Error(`no grid column "${heading}" in ${JSON.stringify(heads)}`)
  return i
}

async function columnValues(page: Page, heading: string): Promise<string[]> {
  const i = await columnIndex(page, heading)
  return gridRows(page).locator(`td:nth-child(${i + 1})`).allTextContents()
}

async function pickSelect(scope: Page | Locator, page: Page, name: string, option: string) {
  await scope.getByRole('textbox', { name: label(name) }).click()
  await page.getByRole('option', { name: option, exact: true }).click()
}

const isSorted = (v: string[], desc = false) =>
  v.every((x, i) => i === 0 || (desc ? v[i - 1] >= x : v[i - 1] <= x))

// Order created by the "new order" test, used by the "order detail" test.
let newOrderId = ''

test.describe.configure({ mode: 'serial' })

test('admin: orders grid shows 25 rows, filters by status and sorts by customer', async ({ page }) => {
  await login(page, 'admin')
  await page.goto(pageUrl(2))
  await expect(page.getByRole('heading', { name: 'Orders', level: 1 })).toBeVisible()
  await expect(gridRows(page)).toHaveCount(25)
  const total = await gridTotal(page)
  expect(total).toBeGreaterThan(25)

  // Status filter (select item P2_STATUS, refreshes the grid via a dynamic action).
  await pickSelect(page, page, 'Status', 'Ready')
  await expect.poll(() => gridTotal(page)).toBeLessThan(total)
  const filtered = await gridTotal(page)
  expect(filtered).toBeGreaterThan(0)
  await expect(gridRows(page)).toHaveCount(Math.min(filtered, 25))
  expect(new Set(await columnValues(page, 'Status'))).toEqual(new Set(['Ready']))

  // Clear the filter (picking the selected option again deselects it), then sort by customer
  // (server side): ascending, then descending.
  await pickSelect(page, page, 'Status', 'Ready')
  await expect(page.getByLabel(label('Status'))).toHaveValue('')
  await expect.poll(() => gridTotal(page)).toBe(total)

  await headerButton(page, 'Customer').click()
  await expect(headerButton(page, 'Customer')).toHaveText('Customer ▲')
  await expect.poll(async () => (await columnValues(page, 'Customer'))[0]).toMatch(/^Aarati /)
  expect(isSorted(await columnValues(page, 'Customer'))).toBe(true)

  await headerButton(page, 'Customer').click()
  await expect(headerButton(page, 'Customer')).toHaveText('Customer ▼')
  await expect.poll(async () => (await columnValues(page, 'Customer'))[0]).toMatch(/^Laxmi /)
  expect(isSorted(await columnValues(page, 'Customer'), true)).toBe(true)
  await expect(gridRows(page)).toHaveCount(25)
})

test('admin: new order modal validates, then saves with LOV, BS date, lakh price and photo', async ({ page }) => {
  await login(page, 'admin')
  await page.goto(pageUrl(2))
  const before = await gridTotal(page)

  await page.getByRole('button', { name: 'New order' }).click()
  const dlg = page.getByRole('dialog', { name: 'Order' })
  await expect(dlg).toBeVisible()
  await expect(page).toHaveURL(/\/page\/2/) // a modal over the opener, not a navigation

  // Missing customer: a field error, the modal stays open.
  await dlg.getByRole('button', { name: 'Create' }).click()
  await expect(dlg.getByText('Customer is required')).toBeVisible()
  await expect(dlg).toBeVisible()

  // Popup LOV: searchable modal list.
  await dlg.getByLabel(label('Customer')).click()
  const lov = page.getByRole('dialog', { name: 'Customer' })
  await expect(lov).toBeVisible()
  await lov.getByLabel('Search').fill('Deepa Tamang')
  await expect(lov.getByRole('button', { name: /^Deepa / })).toHaveCount(1)
  await lov.getByRole('button', { name: /^Deepa Tamang \(/ }).click()
  await expect(lov).toBeHidden()
  await expect(dlg.getByLabel(label('Customer'))).toHaveValue(/^Deepa Tamang \(/)

  // BS date picker: the 15th of next BS month (after the default order date, today).
  await dlg.getByLabel(label('Delivery date')).click()
  await dlg.getByRole('button', { name: 'Next month' }).click()
  const day = dlg.getByRole('button', { name: /^BS \d{4}-\d{2}-15$/ })
  const bs = (await day.getAttribute('aria-label'))!.slice(3)
  await day.click()
  await expect(dlg.getByLabel(label('Delivery date'))).toHaveValue(bs)
  await expect(dlg.getByLabel('Delivery date (AD)')).toHaveValue(/^\d{4}-\d{2}-\d{2}$/)

  // Number item: lakh grouping on blur.
  const price = dlg.getByLabel('Estimate price')
  await price.fill('150000')
  await price.blur()
  await expect(price).toHaveValue('1,50,000.00')

  // File item: uploads immediately and keeps the file id.
  const chooser = page.waitForEvent('filechooser')
  await dlg.getByLabel('Photo').click()
  await (await chooser).setFiles({ name: 'e2e-photo.png', mimeType: 'image/png', buffer: PNG })
  await expect(dlg.getByText('Uploaded: e2e-photo.png')).toBeVisible()

  await dlg.getByLabel('Remarks').fill(`E2E order ${Date.now()}`)
  await dlg.getByRole('button', { name: 'Create' }).click()
  await expect(dlg).toBeHidden()

  // dialog_closed refreshed the grid: one more row; the newest order is ours.
  await expect.poll(() => gridTotal(page)).toBe(before + 1)
  await headerButton(page, 'Order #').click()
  await headerButton(page, 'Order #').click()
  await expect(headerButton(page, 'Order #')).toHaveText('Order # ▼')
  await expect.poll(async () => (await columnValues(page, 'Customer'))[0]).toBe('Deepa Tamang')
  expect((await columnValues(page, 'Estimate'))[0]).toBe('1,50,000.00')
  expect((await columnValues(page, 'Status'))[0]).toBe('Received')
  newOrderId = (await columnValues(page, 'Order #'))[0]
  expect(newOrderId).toMatch(/^\d+$/)
})

test('admin: order detail shows the photo; update status with JSON stone form adds a log row', async ({ page }) => {
  test.skip(!newOrderId, 'needs the order created by the previous test')
  await login(page, 'admin')
  await page.goto(pageUrl(3, { P3_ID: newOrderId }))
  await expect(page.getByRole('heading', { name: 'Order detail', level: 1 })).toBeVisible()

  const photo = page.getByRole('img', { name: 'Photo' })
  await expect(photo).toBeVisible()
  await expect.poll(() => photo.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth)).toBe(1)

  // A new order has no status history yet (the seed's "Order received" rows are seed-only).
  const history = page.getByRole('table').filter({ has: page.getByRole('columnheader', { name: 'Craftsman' }) })
  await expect(history).toBeVisible()
  const logRows = await history.locator('tbody tr').count()

  await page.getByRole('button', { name: 'Update status' }).click()
  const dlg = page.getByRole('dialog', { name: 'Update status' })
  await expect(dlg).toBeVisible()
  await pickSelect(dlg, page, 'Status', 'Polishing')
  const note = `E2E status ${Date.now()}`
  await pickSelect(dlg, page, 'Craftsman', 'Gita Maharjan')
  await dlg.getByLabel('Gold weight issued (g)').fill('4.25')
  await dlg.getByLabel('Note').fill(note)

  // A stone without carat: the JSON schema requires it, so submit is blocked.
  await dlg.getByRole('button', { name: 'Add Item' }).click()
  await pickSelect(dlg, page, 'Stone', 'Ruby')
  await dlg.getByRole('button', { name: 'Update status', exact: true }).click()
  const carat = dlg.getByRole('textbox', { name: label('Carat') })
  await expect(carat).toHaveAttribute('aria-invalid', 'true')
  await expect(dlg.getByText("must have required property 'Carat'", { exact: true }).first()).toBeVisible()
  await expect(dlg).toBeVisible()
  await expect(history.locator('tbody tr')).toHaveCount(logRows)

  await carat.fill('0.75')
  await dlg.getByRole('button', { name: 'Update status', exact: true }).click()
  await expect(dlg).toBeHidden()

  // dialog_closed refreshed the summary and the status history.
  await expect(history.locator('tbody tr')).toHaveCount(logRows + 1)
  const row = history.locator('tbody tr').filter({ hasText: note })
  await expect(row).toHaveCount(1)
  await expect(row).toContainText('Polishing')
  await expect(row).toContainText('Gita Maharjan')
  await expect(row).toContainText('4.250')
  await expect(page.getByRole('table').first()).toContainText('Polishing')

  // The stone document was saved to orders.stone_data: reopening the modal shows it.
  await page.getByRole('button', { name: 'Update status' }).click()
  await expect(dlg).toBeVisible()
  await expect(dlg.getByRole('textbox', { name: label('Stone') })).toHaveValue('Ruby')
  await expect(dlg.getByRole('textbox', { name: label('Carat') })).toHaveValue('0.75')
  await page.keyboard.press('Escape')
  await expect(dlg).toBeHidden()
})

test('admin: print job card opens a page with the BS date', async ({ page, context }) => {
  await login(page, 'admin')
  // Seed order 1 was ordered on 2025-04-14 AD = 2082-01-01 BS (Nepali new year).
  await page.goto(pageUrl(3, { P3_ID: 1 }))
  await expect(page.getByRole('heading', { name: 'Order detail', level: 1 })).toBeVisible()

  const opened = context.waitForEvent('page')
  await page.getByRole('button', { name: 'Print job card' }).click()
  const job = await opened
  await job.waitForLoadState()
  expect(job.url()).toContain(`/api/w/${WS}/app/${APP}/print/job_card?P3_ID=1`)
  await expect(job.getByRole('heading', { name: 'Job card #1' })).toBeVisible()
  await expect(job.locator('body')).toContainText('2082-01-01 BS (2025-04-14 AD)')
  await job.close()
})

test('viewer: no Update status button and no estimate price column', async ({ page }) => {
  await login(page, 'viewer')
  await page.goto(pageUrl(2))
  await expect(gridRows(page)).toHaveCount(25)
  const heads = (await ordersGrid(page).locator('thead tr').first().locator('th').allTextContents())
    .map((h) => h.replace(/ [▲▼]$/, ''))
  expect(heads).toContain('Customer')
  expect(heads).not.toContain('Estimate')
  await expect(page.getByRole('button', { name: 'New order' })).toHaveCount(0)

  await page.goto(pageUrl(3, { P3_ID: 1 }))
  const summary = page.getByRole('table').first()
  await expect(summary).toContainText('Order #')
  await expect(page.getByRole('table').last()).toContainText('Order received')
  await expect(summary).not.toContainText('Estimate')
  await expect(page.getByRole('button', { name: 'Update status' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Print job card' })).toHaveCount(0)

  // The job card shows the estimate (CostPrice_View): the server refuses it too.
  const res = await page.request.get(`/api/w/${WS}/app/${APP}/print/job_card?P3_ID=1`)
  expect(res.status()).toBe(403)
})

// Items are laid out in rows on a 12-column grid (col_span/new_row). Existing pages must look as before, when
// the items sat in one SimpleGrid: the gap between item rows equals the gap between columns (Mantine spacing md).
test('admin: form item rows keep the same gap as the columns', async ({ page }) => {
  await login(page, 'admin')
  await page.goto(pageUrl(4))
  const box = async (text: string) => {
    const wrapper = page.getByText(label(text), { exact: true }).first()
      .locator('xpath=ancestor::div[contains(@class, "mantine-InputWrapper-root")][1]')
    const b = await wrapper.boundingBox()
    if (!b) throw new Error(`no box for ${text}`)
    return b
  }
  // Two columns (the default): Customer | Type, then Order date | Delivery date.
  const [customer, type, orderDate, deliveryDate] = await Promise.all(
    ['Customer', 'Type', 'Order date', 'Delivery date'].map(box))
  const colGap = type.x - (customer.x + customer.width)
  const rowGap = orderDate.y - Math.max(customer.y + customer.height, type.y + type.height)
  expect(colGap).toBeCloseTo(16, 0)
  expect(rowGap).toBeCloseTo(colGap, 0)
  expect(deliveryDate.x).toBeCloseTo(type.x, 0)
  expect(customer.width).toBeCloseTo(type.width, 0)
})
