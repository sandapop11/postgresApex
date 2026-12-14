import fs from 'node:fs'
import path from 'node:path'
import { expect, test, type FrameLocator, type Locator, type Page } from '@playwright/test'
import { APP_DIR, BUILDER_USER, DEMO_USERS, DEMO_WS } from './builder-env'

/**
 * The visual builder in a real browser (phase-2 spec §6.10), against `apx dev demo <copy of demo/app>` on the
 * test database (playwright.builder.config.ts). The builder writes the copy in APP_DIR.
 */

const BUILDER_APP = 999999
const DEMO_APP = 100

const builderPage = (no: number, items: Record<string, string> = {}) => {
  const qs = new URLSearchParams(items).toString()
  return `/w/builder/app/${BUILDER_APP}/page/${no}${qs ? `?${qs}` : ''}`
}
const designerUrl = (no: number) => builderPage(2, { P2_PAGE: String(no) })
const pageFile = (name: string) => path.join(APP_DIR, 'pages', name)

/** Exact label text; a required item's label also shows ' *'. */
const label = (text: string) => new RegExp(`^${text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}( \\*)?$`)

async function signIn(scope: Page | FrameLocator, user: string, password: string) {
  await scope.getByLabel('Username').fill(user)
  await scope.getByLabel(label('Password')).fill(password)
  await scope.getByRole('button', { name: 'Sign in' }).click()
}

async function builderLogin(page: Page) {
  await page.goto('/w/builder/login')
  await signIn(page, BUILDER_USER.name, BUILDER_USER.password)
  await expect(page).toHaveURL(new RegExp(`/w/builder/app/${BUILDER_APP}/page/1$`))
  await expect(page.getByRole('heading', { name: 'Pages', level: 1 })).toBeVisible()
}

const designerHeading = (page: Page) => page.getByRole('heading', { name: 'Page Designer', level: 1 })

async function openDesigner(page: Page, no: number) {
  await page.goto(designerUrl(no))
  await expect(designerHeading(page)).toBeVisible()
  await expect(page.getByTestId('canvas')).toBeVisible()
}

const preview = (page: Page) => page.frameLocator('iframe[title="Preview"]')

/** Shows the preview pane and signs into the demo app inside it (a fresh browser context has no demo session). */
async function openPreview(page: Page): Promise<FrameLocator> {
  await page.getByRole('button', { name: 'Preview', exact: true }).click()
  const frame = preview(page)
  await expect(frame.getByRole('heading', { name: `Sign in to ${DEMO_WS}` })).toBeVisible()
  await signIn(frame, 'admin', DEMO_USERS.admin.password)
  return frame
}

const saveButton = (page: Page) => page.getByRole('button', { name: /^Save( \*)?$/ })

/** A real pointer drag (dnd-kit's PointerSensor starts only after the pointer has moved a few pixels). */
async function drag(page: Page, from: Locator, to: Locator) {
  await to.scrollIntoViewIfNeeded()
  await from.scrollIntoViewIfNeeded()
  const a = (await from.boundingBox())!
  const b = (await to.boundingBox())!
  await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2)
  await page.mouse.down()
  await page.mouse.move(a.x + a.width / 2 + 12, a.y + a.height / 2 + 12, { steps: 4 })
  // Aim at the target's top edge (a region's header), not at a component inside it.
  await page.mouse.move(b.x + 40, b.y + 10, { steps: 15 })
  await page.mouse.up()
}

/** Counts `apx dev` reload events for an app from now on, on a second SSE connection of the page. */
async function countReloads(page: Page, app: number) {
  await page.evaluate((id) => {
    const w = window as unknown as { __reloads: number }
    w.__reloads = 0
    const es = new EventSource('/api/dev/events')
    es.addEventListener('reload', (e) => { if ((e as MessageEvent).data === String(id)) w.__reloads++ })
    return new Promise<void>((resolve) => es.addEventListener('open', () => resolve()))
  }, app)
  return () => page.evaluate(() => (window as unknown as { __reloads: number }).__reloads)
}

test.describe.configure({ mode: 'serial' })

test('builder login is separate from the app login', async ({ page }) => {
  await builderLogin(page)
  await openDesigner(page, 1)
  const frame = await openPreview(page)
  await expect(frame.getByRole('heading', { name: 'Home', level: 1 })).toBeVisible()

  // Both sessions survive a reload: the builder page and the preview open without a login.
  await page.reload()
  await expect(designerHeading(page)).toBeVisible()
  await page.getByRole('button', { name: 'Preview', exact: true }).click()
  await expect(frame.getByRole('heading', { name: 'Home', level: 1 })).toBeVisible()
  await expect(frame.getByLabel('Username')).toHaveCount(0)

  // Reloading the preview alone keeps the demo session too.
  await frame.locator('body').evaluate(() => window.location.reload())
  await expect(frame.getByRole('heading', { name: 'Home', level: 1 })).toBeVisible()
  await expect(page).toHaveURL(new RegExp(`/w/builder/app/${BUILDER_APP}/page/2`))
})

test('drag an item into a region, save, see it in the preview', async ({ page }) => {
  await builderLogin(page)
  await openDesigner(page, 4)
  const frame = await openPreview(page)
  await expect(frame.getByRole('heading', { name: 'Order', level: 1 })).toBeVisible()
  await expect(frame.getByLabel('Note')).toHaveCount(0)

  await page.getByTestId('palette-tab-item').click()
  await drag(page, page.getByTestId('palette-item-text'), page.getByTestId('region-order'))
  const item = page.getByTestId('item-P4_ITEM1')
  await expect(item).toBeVisible()
  await expect(page.getByText(/^item: P4_ITEM1$/i)).toBeVisible()

  await page.getByRole('textbox', { name: 'Label', exact: true }).fill('Note')
  await page.getByRole('textbox', { name: 'Label', exact: true }).press('Enter')
  await page.getByRole('combobox', { name: 'Column span' }).selectOption('12')
  await page.getByRole('checkbox', { name: 'New row' }).check()
  await expect(item).toHaveAttribute('data-span', '12')
  await expect(item).toContainText('Note')

  // Reload events for app 100, counted from before the save.
  const reloads = await countReloads(page, DEMO_APP)
  await saveButton(page).click()
  await expect(saveButton(page)).toHaveText('Save')
  await expect(frame.getByLabel('Note')).toBeVisible()
  // A save sends exactly one reload (apx dev does not re-import the files the builder just wrote).
  await expect.poll(reloads).toBe(1)

  const yaml = fs.readFileSync(pageFile('p00004-order-form.yaml'), 'utf8')
  expect(yaml).toContain('col_span: 12')
  expect(yaml).toContain('new_row: true')

  // An unsaved edit survives a dev reload of the target app that comes strictly after it: the designer never
  // refetches the page it is editing, and the builder page around it is not reloaded either.
  await page.getByRole('textbox', { name: 'Label', exact: true }).fill('Note (unsaved)')
  await page.getByRole('textbox', { name: 'Label', exact: true }).press('Enter')
  await expect(saveButton(page)).toHaveText('Save *')
  const refetches: string[] = []
  page.on('request', (r) => {
    const p = new URL(r.url()).pathname
    if (p.startsWith(`/api/w/builder/app/${BUILDER_APP}/page/`) || p.startsWith('/api/w/builder/builder/page/')) refetches.push(p)
  })
  // A hand edit of app.yaml: apx dev re-imports and sends the second reload, which the preview shows as a renamed
  // nav entry once the target app has refetched.
  const appYaml = path.join(APP_DIR, 'app.yaml')
  fs.writeFileSync(appYaml, fs.readFileSync(appYaml, 'utf8').replace(/label: Orders(?=,|\r?\n)/, 'label: Orders (hand edit)'))
  await expect.poll(reloads).toBe(2)
  await expect(frame.getByRole('link', { name: 'Orders (hand edit)' })).toBeVisible()
  expect(refetches).toEqual([])
  await expect(page.getByRole('textbox', { name: 'Label', exact: true })).toHaveValue('Note (unsaved)')
  await expect(item).toContainText('Note (unsaved)')
  await expect(saveButton(page)).toHaveText('Save *')
})

test('exit criterion: CRUD module in the builder', async ({ page }) => {
  await builderLogin(page)

  // Wizard: list + modal form on e2e_supplier, with an LOV for the country foreign key.
  await page.getByRole('button', { name: 'Create page' }).click()
  const wizard = page.getByRole('dialog', { name: 'Create page' })
  await expect(wizard).toBeVisible()
  await wizard.getByRole('radio', { name: 'List with modal form' }).check()
  await wizard.getByRole('button', { name: 'Next' }).click()
  await wizard.getByRole('radio', { name: 'e2e_supplier' }).check()
  await wizard.getByRole('button', { name: 'Next' }).click()
  await expect(wizard.getByLabel('Page number', { exact: true })).toHaveValue('8')
  await expect(wizard.getByLabel('Form page number')).toHaveValue('9')
  await expect(wizard.getByLabel('Alias', { exact: true })).toHaveValue('e2e-supplier')
  await wizard.getByLabel('Title', { exact: true }).fill('Suppliers')
  await wizard.getByRole('checkbox', { name: 'Create LOVs for foreign keys' }).check()
  await wizard.getByRole('button', { name: 'Create' }).click()

  // The modal closes and the new list page opens in the designer; Back returns to the page list.
  await expect(wizard).toBeHidden()
  await expect(page).toHaveURL(new RegExp(`/w/builder/app/${BUILDER_APP}/page/2\\?P2_PAGE=8$`))
  await expect(designerHeading(page)).toBeVisible()
  await expect(page.getByTestId('region-main')).toBeVisible()
  await expect(page.getByTestId('tree-button-CREATE')).toBeVisible()
  expect(fs.existsSync(pageFile('p00008-e2e-supplier.yaml'))).toBe(true)
  expect(fs.existsSync(pageFile('p00009-e2e-supplier-form.yaml'))).toBe(true)
  await page.goBack()
  await expect(page).toHaveURL(new RegExp(`/w/builder/app/${BUILDER_APP}/page/1$`))
  await expect(page.getByRole('heading', { name: 'Pages', level: 1 })).toBeVisible()
  await expect(page.getByRole('cell', { name: 'Suppliers', exact: true })).toBeVisible()
  await expect(page.getByRole('dialog')).toHaveCount(0)

  // Navigation entry to the list page.
  await page.getByRole('link', { name: 'Navigation' }).click()
  await expect(page.getByRole('heading', { name: 'Navigation', level: 1 })).toBeVisible()
  await page.getByRole('button', { name: 'Add entry' }).click()
  await page.getByLabel('Label nav2').fill('Suppliers')
  await page.getByLabel('Target nav2').selectOption('page')
  await page.getByLabel('Page nav2').selectOption('8')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect.poll(() => fs.readFileSync(path.join(APP_DIR, 'app.yaml'), 'utf8')).toMatch(/label: Suppliers/)
  await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled()

  // In the preview: the nav entry leads to the list; create a supplier in the modal, then edit it.
  await page.goto(designerUrl(8))
  await expect(designerHeading(page)).toBeVisible()
  const frame = await openPreview(page)
  await expect(frame.getByRole('heading', { name: 'Suppliers', level: 1 })).toBeVisible()
  // (Home has a child entry in the demo, so its link only folds the entry; Craftsmen leads to another page.)
  await frame.getByRole('link', { name: 'Craftsmen' }).click()
  await expect(frame.getByRole('heading', { name: 'Craftsmen', level: 1 })).toBeVisible()
  await frame.getByRole('link', { name: 'Suppliers' }).click()
  await expect(frame.getByRole('heading', { name: 'Suppliers', level: 1 })).toBeVisible()

  const name = `E2E supplier ${Date.now()}`
  await frame.getByRole('button', { name: 'Create' }).click()
  const form = frame.getByRole('dialog', { name: 'Suppliers form' })
  await expect(form).toBeVisible()
  await form.getByLabel(label('Name')).fill(name)
  await form.getByLabel(label('Country id')).click()
  const lov = frame.getByRole('dialog', { name: 'Country id' })
  await expect(lov).toBeVisible()
  await lov.getByLabel('Search').fill('Nep')
  await lov.getByRole('button', { name: 'Nepal', exact: true }).click()
  await expect(lov).toBeHidden()
  await expect(form.getByLabel(label('Country id'))).toHaveValue('Nepal')
  await form.getByRole('button', { name: 'Create' }).click()
  await expect(form).toBeHidden()

  const table = frame.getByRole('table')
  const row = table.locator('tbody tr').filter({ hasText: name })
  await expect(row).toHaveCount(1)

  await row.getByRole('link').first().click()
  await expect(form).toBeVisible()
  await expect(form.getByLabel(label('Name'))).toHaveValue(name)
  await expect(form.getByLabel(label('Country id'))).toHaveValue('Nepal')
  await form.getByLabel(label('Name')).fill(`${name} (edited)`)
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toBeHidden()
  await expect(table.locator('tbody tr').filter({ hasText: `${name} (edited)` })).toHaveCount(1)
})

test('hand edit while designer is open gives a conflict', async ({ page }) => {
  await builderLogin(page)
  await openDesigner(page, 3)
  await page.getByTestId('region-summary').click({ position: { x: 8, y: 8 } })
  await expect(page.getByText(/^region: summary$/i)).toBeVisible()

  // Someone edits the page file by hand; the watcher imports it, the designer keeps its copy.
  const file = pageFile('p00003-order-detail.yaml')
  fs.writeFileSync(file, fs.readFileSync(file, 'utf8').replace(/^title: .*$/m, 'title: Order detail (hand edit)'))

  await page.getByRole('textbox', { name: 'Title', exact: true }).fill('Summary (designer)')
  await page.getByRole('textbox', { name: 'Title', exact: true }).press('Enter')
  await saveButton(page).click()
  const dlg = page.getByRole('dialog', { name: 'This page changed on disk' })
  await expect(dlg).toBeVisible()
  expect(fs.readFileSync(file, 'utf8')).toContain('title: Order detail (hand edit)')
  expect(fs.readFileSync(file, 'utf8')).not.toContain('Summary (designer)')

  await dlg.getByRole('button', { name: 'Reload' }).click()
  await expect(dlg).toBeHidden()
  await expect(saveButton(page)).toBeDisabled()
  await expect(page.getByTestId('region-summary')).not.toContainText('Summary (designer)')
})

test('unsaved designer edits: Back, nav links and logout ask first', async ({ page }) => {
  await builderLogin(page)
  // Open the designer inside the app (an in-app navigation), so Back stays in the single-page app.
  await page.getByRole('row', { name: /order-detail/ }).getByRole('button', { name: 'Open' }).click()
  await expect(designerHeading(page)).toBeVisible()
  await page.getByTestId('region-summary').click({ position: { x: 8, y: 8 } })
  await page.getByRole('textbox', { name: 'Title', exact: true }).fill('Unsaved title')
  await page.getByRole('textbox', { name: 'Title', exact: true }).press('Enter')
  await expect(saveButton(page)).toHaveText('Save *')
  const designer = page.url()
  const ask = page.getByRole('dialog', { name: 'Please confirm' })

  await page.evaluate(() => window.history.back())
  await expect(ask).toContainText('unsaved changes')
  await expect(page).toHaveURL(designer) // the address bar is put back while the user decides
  await ask.getByRole('button', { name: 'Cancel' }).click()
  await expect(ask).toBeHidden()
  await expect(saveButton(page)).toHaveText('Save *')

  await page.getByRole('link', { name: 'LOVs' }).click()
  await ask.getByRole('button', { name: 'Cancel' }).click()
  await page.getByRole('button', { name: 'Log out' }).click()
  await ask.getByRole('button', { name: 'Cancel' }).click()
  await expect(page).toHaveURL(designer)
  await expect(page.getByTestId('region-summary')).toContainText('Unsaved title')

  await page.evaluate(() => window.history.back())
  await ask.getByRole('button', { name: 'OK' }).click()
  await expect(page).toHaveURL(new RegExp(`/w/builder/app/${BUILDER_APP}/page/1$`))
  await expect(page.getByRole('heading', { name: 'Pages', level: 1 })).toBeVisible()
  expect(fs.readFileSync(pageFile('p00003-order-detail.yaml'), 'utf8')).not.toContain('Unsaved title')
})

// A 1x1 PNG.
const PNG_1X1 = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64')

test('static files and app css', async ({ page }) => {
  await builderLogin(page)

  // Upload a stylesheet and an image on the Static files page.
  await page.goto(builderPage(7))
  await expect(page.getByRole('heading', { name: 'Static files', level: 1 })).toBeVisible()
  await expect(page.getByText('Static files are public.')).toBeVisible()
  await page.locator('input[type=file][aria-label="Upload files"]').setInputFiles([
    { name: 'brand.css', mimeType: 'text/css', buffer: Buffer.from('.apx-brand-test{color: rgb(1, 2, 3)}') },
    { name: 'e2e-logo.png', mimeType: 'image/png', buffer: PNG_1X1 },
  ])
  await expect(page.getByText('brand.css', { exact: true })).toBeVisible()
  await expect(page.getByText('e2e-logo.png', { exact: true })).toBeVisible()
  expect(fs.existsSync(path.join(APP_DIR, 'static', 'brand.css'))).toBe(true)
  expect(fs.existsSync(path.join(APP_DIR, 'static', 'e2e-logo.png'))).toBe(true)

  // Load brand.css on every page (Application attributes).
  await page.goto(builderPage(8))
  await expect(page.getByRole('heading', { name: 'Application', level: 1 })).toBeVisible()
  const cssFiles = page.getByRole('group', { name: 'CSS files' })
  await expect(cssFiles).toContainText('#APP_FILES#app.css') // the demo's own stylesheet
  await cssFiles.getByRole('button', { name: 'Add file' }).click()
  await cssFiles.getByRole('combobox', { name: 'Pick a file' }).selectOption('#APP_FILES#brand.css')
  await cssFiles.getByRole('button', { name: 'Add selected' }).click()
  await expect(cssFiles).toContainText('#APP_FILES#brand.css')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect.poll(() => fs.readFileSync(path.join(APP_DIR, 'app.yaml'), 'utf8')).toContain('#APP_FILES#brand.css')

  // A static region on the home page that uses both files. The designer has no editor for a static
  // region's template yet, so it is added to the page file by hand; apx dev imports it.
  const home = pageFile('p00001-home.yaml')
  const region = [
    '  - static_id: e2e_brand', '    seq: 5', '    type: static', '    col_span: 12', '    source_type: none',
    '    settings:', '      raw_html: true',
    `      template: '<img class="e2e-brand-img" src="#APP_FILES#e2e-logo.png"><span class="apx-brand-test">x</span>'`,
    '',
  ].join('\n')
  fs.writeFileSync(home, fs.readFileSync(home, 'utf8').replace(/\r?\nitems:/, `\n${region}items:`))
  expect(fs.readFileSync(home, 'utf8')).toContain('e2e_brand')

  await openDesigner(page, 1)
  const frame = await openPreview(page)
  const img = frame.locator('img.e2e-brand-img')
  await expect(img).toBeVisible()
  await expect.poll(() => img.evaluate((e: HTMLImageElement) => e.naturalWidth)).toBeGreaterThan(0)
  expect(await img.getAttribute('src')).toMatch(/^\/static\/w\/demo\/app\/100\/v[0-9a-f]{10}\/e2e-logo\.png$/)
  await expect(frame.locator('span.apx-brand-test')).toHaveCSS('color', 'rgb(1, 2, 3)')
})

test('page css leaves with the page', async ({ page }) => {
  await builderLogin(page)
  await openDesigner(page, 1)
  await page.getByTestId('tree-page-').click()
  const css = page.locator('.mantine-InputWrapper-root').filter({ hasText: 'Inline CSS' }).locator('.cm-content')
  await css.click()
  await page.keyboard.type('body{outline: 3px solid rgb(9, 9, 9)')
  // The property panel commits a code field on blur.
  await page.getByRole('heading', { name: 'Page Designer', level: 1 }).click()
  await expect(saveButton(page)).toHaveText('Save *')
  await saveButton(page).click()
  await expect(saveButton(page)).toHaveText('Save')
  expect(fs.readFileSync(pageFile('p00001-home.yaml'), 'utf8')).toContain('rgb(9, 9, 9)')

  const frame = await openPreview(page)
  await expect(frame.getByRole('heading', { name: 'Home', level: 1 })).toBeVisible()
  await expect(frame.locator('body')).toHaveCSS('outline-width', '3px')
  await expect(frame.locator('body')).toHaveCSS('outline-color', 'rgb(9, 9, 9)')

  // Another page of the same app: the page's stylesheet has been removed.
  await frame.getByRole('link', { name: 'Craftsmen' }).click()
  await expect(frame.getByRole('heading', { name: 'Craftsmen', level: 1 })).toBeVisible()
  await expect(frame.locator('body')).toHaveCSS('outline-style', 'none')
  // And it is back when the page is shown again.
  await frame.getByRole('link', { name: 'Home' }).click()
  await expect(frame.locator('body')).toHaveCSS('outline-width', '3px')
})

test('theme: name, header color, top menu and footer reach the app', async ({ page }) => {
  await builderLogin(page)
  await page.goto(builderPage(9))
  await expect(page.getByRole('heading', { name: 'Theme', level: 1 })).toBeVisible()
  const name = page.getByLabel(/^Application name/)
  await name.fill('Craft orders')
  await page.getByLabel('Header background').fill('#0b7285')
  await page.getByLabel('Header text', { exact: true }).fill('#ffffff')
  await page.getByText('Top', { exact: true }).click()
  await page.getByLabel('Footer text', { exact: true }).fill('© {year} Craft Ltd')
  const year = String(new Date().getFullYear())
  await expect(page.getByTestId('preview-footer')).toHaveText(`© ${year} Craft Ltd`)
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect.poll(() => fs.readFileSync(path.join(APP_DIR, 'app.yaml'), 'utf8')).toContain('layout: top')
  const yml = fs.readFileSync(path.join(APP_DIR, 'app.yaml'), 'utf8')
  expect(yml).toContain('name: Craft orders')
  expect(yml).toContain('background: \'#0b7285\'')

  // The app itself at full width (the narrow preview pane would show the mobile menu instead).
  await page.goto(`/w/${DEMO_WS}/login`)
  await signIn(page, 'admin', DEMO_USERS.admin.password)
  await expect(page.getByTestId('app-name')).toHaveText('Craft orders')
  await expect(page).toHaveTitle('Craft orders')
  await expect(page.getByTestId('app-header')).toHaveCSS('background-color', 'rgb(11, 114, 133)')
  const top = page.getByTestId('top-nav')
  await top.getByRole('link', { name: 'Craftsmen' }).click()
  await expect(page.getByRole('heading', { name: 'Craftsmen', level: 1 })).toBeVisible()
  await expect(page.getByTestId('app-navbar')).not.toBeInViewport() // collapsed off-screen on desktop
  await expect(page.getByTestId('app-footer')).toHaveText(`© ${year} Craft Ltd`)

  // Back to the side menu (demo.spec.ts runs on this app next).
  await page.goto(builderPage(9))
  await page.getByText('Side', { exact: true }).click()
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect.poll(() => fs.readFileSync(path.join(APP_DIR, 'app.yaml'), 'utf8')).not.toContain('layout: top')
})
