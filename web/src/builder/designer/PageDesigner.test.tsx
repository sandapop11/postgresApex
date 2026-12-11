import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { ModalsProvider } from '@mantine/modals'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PageView } from '../../render/PageView'
import '../../regions'
import type { ClientPage } from '../../api/types'
import { ApiError } from '../../api/client'
import { builderApi } from '../api'
import type { BuilderApp, Page } from '../types'

vi.mock('../api', () => ({
  builderApi: { app: vi.fn(), page: vi.fn(), savePage: vi.fn(), tables: vi.fn(async () => []), columns: vi.fn(async () => []), validateSql: vi.fn() },
}))
const api = vi.mocked(builderApi)

const shell: ClientPage = {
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

const json = (b: unknown) => new Response(JSON.stringify(b), { status: 200, headers: { 'Content-Type': 'application/json' } })
let qc: QueryClient
beforeEach(() => {
  api.app.mockResolvedValue(appInfo())
  api.page.mockResolvedValue({ page: target(), file: 'pages/p7.yaml', hash: 'h0' })
  vi.stubGlobal('fetch', vi.fn(async () => json(shell)))
})
afterEach(() => { vi.resetAllMocks(); vi.unstubAllGlobals() })

function show() {
  qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <MantineProvider>
      <ModalsProvider>
        <QueryClientProvider client={qc}>
          <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={['/w/builder/app/999999/page/2']}>
            <Routes><Route path="/w/:ws/app/:app/page/:page" element={<PageView />} /></Routes>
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
