import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { ModalsProvider } from '@mantine/modals'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PageView, usePage } from '../../render/PageView'
import { ModalHost } from '../../render/ModalHost'
import { registerRegion } from '../../render/registry'
import '../../regions'
import type { ClientPage } from '../../api/types'
import { ApiError } from '../../api/client'
import { builderApi } from '../api'
import type { BuilderApp, Page } from '../types'

vi.mock('../api', () => ({
  builderApi: {
    app: vi.fn(), page: vi.fn(), savePage: vi.fn(), references: vi.fn(), tables: vi.fn(async () => []), columns: vi.fn(async () => []),
    validateSql: vi.fn(),
  },
}))
const api = vi.mocked(builderApi)

const shell: ClientPage = {
  files: { app: '', workspace: '' },
  app_id: 999999, page_no: 2, title: 'Designer', mode: 'normal', breadcrumb: [],
  regions: [{ static_id: 'designer', seq: 1, type: 'builder_page_designer', title: '', col_span: 12, settings: {} }],
  items: [{ name: 'P2_PAGE', seq: 1, type: 'hidden', label: '' } as never],
  buttons: [], dynamic_actions: [], values: { P2_PAGE: '7' },
}
const appInfo = (): BuilderApp => ({
  app_id: 999999, alias: 'builder', name: 'Builder', workspace: 'demo', schema: 'ws_demo', home_page: 1, app_hash: 'a',
  pages: [{ no: 7, alias: 'p', title: 'P', mode: '', file: 'pages/p7.yaml', hash: 'h0' }],
  lovs: null, nav: [], auth_keys: [],
})
const target = (): Page => ({
  no: 7,
  regions: [{ static_id: 'form', seq: 10, type: 'form', title: 'Form', settings: { columns: 2 } }],
  items: [{ name: 'P7_NAME', seq: 10, type: 'text', label: 'Name', region_static_id: 'form' }],
})

// Stands in for the YAML editor page (builder page 6, a modal): its button closes the dialog as the editor does.
registerRegion('test_yaml_close', function YamlStandIn() {
  const { closeDialog } = usePage()
  return <button onClick={() => closeDialog({})}>Close YAML</button>
})
const yamlPage: ClientPage = {
  files: { app: '', workspace: '' },
  app_id: 999999, page_no: 6, title: 'YAML', mode: 'modal', breadcrumb: [],
  regions: [{ static_id: 'yaml', seq: 1, type: 'test_yaml_close', title: '', col_span: 12, settings: {} }],
  items: [], buttons: [], dynamic_actions: [], values: {},
}

const json = (b: unknown) => new Response(JSON.stringify(b), { status: 200, headers: { 'Content-Type': 'application/json' } })
let qc: QueryClient
let fetchMock: ReturnType<typeof vi.fn>
beforeEach(() => {
  api.app.mockResolvedValue(appInfo())
  api.page.mockResolvedValue({ page: target(), file: 'pages/p7.yaml', hash: 'h0' })
  api.references.mockResolvedValue([])
  fetchMock = vi.fn(async (url: string) => json(url.includes('/page/6') ? yamlPage : shell))
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => { vi.resetAllMocks(); vi.unstubAllGlobals() })

function show() {
  qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <MantineProvider>
      <ModalsProvider>
        <QueryClientProvider client={qc}>
          <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={['/w/builder/app/999999/page/2']}>
            <ModalHost><Routes><Route path="/w/:ws/app/:app/page/:page" element={<PageView />} /></Routes></ModalHost>
          </MemoryRouter>
        </QueryClientProvider>
      </ModalsProvider>
    </MantineProvider>,
  )
}

async function editLabel(value: string) {
  fireEvent.click(await screen.findByTestId('item-P7_NAME'))
  const input = await screen.findByLabelText('Label')
  fireEvent.change(input, { target: { value } })
  fireEvent.blur(input)
}
const saveBtn = () => screen.getByRole('button', { name: /^Save/ }) as HTMLButtonElement

it('PageDesigner loads, edits a label, saves with base hash, and clears dirty', async () => {
  api.savePage.mockResolvedValue({ file: 'pages/p7.yaml', hash: 'h1' })
  show()
  await editLabel('Full name')
  await waitFor(() => expect(saveBtn().disabled).toBe(false))
  fireEvent.click(saveBtn())
  await waitFor(() => expect(api.savePage).toHaveBeenCalled())
  const [no, page, hash] = api.savePage.mock.calls[0]
  expect(no).toBe(7)
  expect(hash).toBe('h0')
  expect(page.items?.[0].label).toBe('Full name')
  await waitFor(() => expect(saveBtn().disabled).toBe(true))
})

it('PageDesigner shows reload dialog on 409', async () => {
  api.savePage.mockRejectedValue(new ApiError(409, 'stale'))
  show()
  await editLabel('X')
  await waitFor(() => expect(saveBtn().disabled).toBe(false))
  fireEvent.click(saveBtn())
  expect(await screen.findByText('This page changed on disk')).toBeTruthy()
  api.page.mockResolvedValue({ page: { ...target(), title: 'disk' }, file: 'pages/p7.yaml', hash: 'h9' })
  fireEvent.click(screen.getByRole('button', { name: 'Reload' }))
  await waitFor(() => expect(saveBtn().disabled).toBe(true))
  expect(api.page).toHaveBeenCalledTimes(2)
})

it('PageDesigner shows import error on 422 and selects the named component', async () => {
  api.savePage.mockRejectedValue(new ApiError(422, 'item P7_NAME: unknown type'))
  show()
  await editLabel('X')
  await waitFor(() => expect(saveBtn().disabled).toBe(false))
  fireEvent.click(saveBtn())
  expect(await screen.findByText('item P7_NAME: unknown type')).toBeTruthy()
  expect(screen.getByTestId('item-P7_NAME').getAttribute('data-selected')).toBe('true')
})

it('PageDesigner keeps unsaved edits when queries are invalidated and the page rerenders', async () => {
  show()
  await editLabel('Edited')
  await waitFor(() => expect(saveBtn().disabled).toBe(false))
  await qc.invalidateQueries({ predicate: (q) => q.queryKey[0] === 'builder' || q.queryKey[2] === '7' })
  await new Promise((r) => setTimeout(r, 50))
  expect(saveBtn().disabled).toBe(false)
  expect(screen.getByTestId('item-P7_NAME').textContent).toContain('Edited')
  expect(api.page).toHaveBeenCalledTimes(1)
})

it('PageDesigner Ctrl+S commits a property field that has not been blurred yet', async () => {
  api.savePage.mockResolvedValue({ file: 'pages/p7.yaml', hash: 'h1' })
  show()
  fireEvent.click(await screen.findByTestId('item-P7_NAME'))
  const input = await screen.findByLabelText('Label')
  input.focus()
  fireEvent.change(input, { target: { value: 'Typed' } })
  fireEvent.keyDown(window, { key: 's', ctrlKey: true })
  await waitFor(() => expect(api.savePage).toHaveBeenCalled())
  expect(api.savePage.mock.calls[0][1].items?.[0].label).toBe('Typed')
})

it('PageDesigner stays dirty when edited while a save is in flight', async () => {
  let done: (v: { file: string; hash: string }) => void = () => {}
  api.savePage.mockReturnValue(new Promise((r) => { done = r }))
  show()
  await editLabel('First')
  await waitFor(() => expect(saveBtn().disabled).toBe(false))
  fireEvent.click(saveBtn())
  await waitFor(() => expect(api.savePage).toHaveBeenCalled())
  await editLabel('Second')
  done({ file: 'pages/p7.yaml', hash: 'h1' })
  await waitFor(() => expect(saveBtn().disabled).toBe(false))
  expect(saveBtn().textContent).toContain('*')
})

const pageNumber = async (value: string) => {
  fireEvent.click(await screen.findByTestId('tree-page-'))
  const input = await screen.findByLabelText('Page number')
  fireEvent.change(input, { target: { value } })
  fireEvent.blur(input)
}

it('PageDesigner renumbers a page after confirming its references, then follows it', async () => {
  api.references.mockResolvedValue([{ file: 'app.yaml', where: 'nav seven', detail: 'Seven' }])
  api.savePage.mockResolvedValue({ file: 'pages/p00009-p.yaml', hash: 'h1' })
  show()
  await pageNumber('9')
  await waitFor(() => expect(saveBtn().disabled).toBe(false))

  fireEvent.click(saveBtn())
  expect(await screen.findByText(/not rewritten/)).toBeTruthy()
  expect(screen.getByText('nav seven: Seven')).toBeTruthy()
  expect(api.references).toHaveBeenCalledWith(7)
  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  await waitFor(() => expect(screen.queryByText(/not rewritten/)).toBeNull())
  expect(api.savePage).not.toHaveBeenCalled()

  fireEvent.click(saveBtn())
  fireEvent.click(await screen.findByRole('button', { name: 'OK' }))
  await waitFor(() => expect(api.savePage).toHaveBeenCalled())
  const [no, page, hash] = api.savePage.mock.calls[0]
  expect([no, page.no, hash]).toEqual([7, 9, 'h0'])
  // The designer opens the new number (its URL carries P2_PAGE=9).
  await waitFor(() => expect(fetchMock.mock.calls.some(([u]) => /\/page\/2\?P2_PAGE=9$/.test(u))).toBe(true))
})

it('PageDesigner renumbers an unreferenced page without asking', async () => {
  api.savePage.mockResolvedValue({ file: 'pages/p00009-p.yaml', hash: 'h1' })
  show()
  await pageNumber('9')
  await waitFor(() => expect(saveBtn().disabled).toBe(false))
  fireEvent.click(saveBtn())
  await waitFor(() => expect(api.savePage).toHaveBeenCalled())
  expect(screen.queryByText(/not rewritten/)).toBeNull()
})

it('PageDesigner ignores a blank page number', async () => {
  show()
  await pageNumber('')
  expect(saveBtn().disabled).toBe(true)
})

it('PageDesigner reloads the page after the YAML editor saved it, when nothing is unsaved', async () => {
  show()
  fireEvent.click(await screen.findByRole('button', { name: 'YAML' }))
  api.page.mockResolvedValue({
    page: { ...target(), items: [{ ...target().items![0], label: 'From YAML' }] }, file: 'pages/p7.yaml', hash: 'h2',
  })
  fireEvent.click(await screen.findByRole('button', { name: 'Close YAML' }))
  await waitFor(() => expect(screen.getByTestId('item-P7_NAME').textContent).toContain('From YAML'))
  expect(saveBtn().disabled).toBe(true)
})

it('PageDesigner asks before opening YAML with unsaved edits, and offers reload when the file changed', async () => {
  show()
  await editLabel('Mine')
  await waitFor(() => expect(saveBtn().disabled).toBe(false))
  fireEvent.click(screen.getByRole('button', { name: 'YAML' }))
  expect(await screen.findByText(/without your unsaved changes/)).toBeTruthy()
  fireEvent.click(screen.getByRole('button', { name: 'OK' }))
  api.page.mockResolvedValue({ page: target(), file: 'pages/p7.yaml', hash: 'h2' })
  fireEvent.click(await screen.findByRole('button', { name: 'Close YAML' }))
  expect(await screen.findByText('This page changed on disk')).toBeTruthy()
  expect(screen.getByTestId('item-P7_NAME').textContent).toContain('Mine') // kept until the user chooses Reload
})

it('PageDesigner keeps its edits when the YAML editor closes without changing the file', async () => {
  show()
  await editLabel('Mine')
  await waitFor(() => expect(saveBtn().disabled).toBe(false))
  fireEvent.click(screen.getByRole('button', { name: 'YAML' }))
  fireEvent.click(await screen.findByRole('button', { name: 'OK' }))
  fireEvent.click(await screen.findByRole('button', { name: 'Close YAML' }))
  await waitFor(() => expect(api.page).toHaveBeenCalledTimes(2))
  expect(screen.queryByText('This page changed on disk')).toBeNull()
  expect(saveBtn().disabled).toBe(false)
})

it('PageDesigner panels resize from their dividers, within limits, and remember the sizes', async () => {
  localStorage.removeItem('apx.designer.layout')
  show()
  const left = await screen.findByTestId('split-left')
  const grid = () => (left.parentElement as HTMLElement).style.gridTemplateColumns
  expect(grid()).toBe('240px 4px minmax(0px, 1fr) 4px 320px')
  fireEvent.keyDown(left, { key: 'ArrowRight', shiftKey: true })
  fireEvent.keyDown(screen.getByTestId('split-right'), { key: 'ArrowLeft' }) // dragging left widens the right panel
  await waitFor(() => expect(grid()).toBe('280px 4px minmax(0px, 1fr) 4px 330px'))
  for (let i = 0; i < 20; i++) fireEvent.keyDown(screen.getByTestId('split-top'), { key: 'ArrowUp', shiftKey: true })
  await waitFor(() => expect(JSON.parse(localStorage.getItem('apx.designer.layout') ?? '{}')).toEqual({ left: 280, right: 330, top: 240 }))
})
