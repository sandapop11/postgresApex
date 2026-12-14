import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { ModalsProvider } from '@mantine/modals'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ModalHost } from '../render/ModalHost'
import { PageView } from '../render/PageView'
import '../regions'
import type { ClientPage } from '../api/types'
import { builderApi } from './api'
import type { BuilderApp } from './types'

vi.mock('./api', () => ({
  builderApi: { app: vi.fn(), references: vi.fn(), deletePage: vi.fn() },
}))
const api = vi.mocked(builderApi)

const shell: ClientPage = {
  files: { app: '', workspace: '' },
  app_id: 999999, page_no: 1, title: 'Pages', mode: 'normal', breadcrumb: [],
  regions: [{ static_id: 'pages', seq: 1, type: 'builder_page_list', title: 'Pages', col_span: 12, settings: {} }],
  items: [], buttons: [], dynamic_actions: [], values: {},
}
const designer: ClientPage = { ...shell, page_no: 2, regions: [], items: [{ name: 'P2_PAGE', seq: 1, type: 'hidden', label: '' } as never] }
const create: ClientPage = {
  ...shell, page_no: 5, mode: 'modal', title: 'Create wizard', regions: [],
  buttons: [{ static_id: 'GO', seq: 1, label: 'Go', action: 'submit', hot: true } as never],
}
const yaml: ClientPage = { ...shell, page_no: 6, mode: 'modal', regions: [] }
const appInfo = (): BuilderApp => ({
  app_id: 999999, alias: 'builder', name: 'Builder', workspace: 'demo', schema: 'ws_demo', home_page: 1, app_hash: 'a',
  pages: [
    { no: 1, alias: 'home', title: 'Home', mode: '', file: 'pages/p1.yaml', hash: 'h1' },
    { no: 2, alias: 'detail', title: 'Detail', mode: '', file: 'pages/p2.yaml', hash: 'h2' },
  ],
  lovs: null, nav: [], auth_keys: [],
})

const json = (b: unknown) => new Response(JSON.stringify(b), { status: 200, headers: { 'Content-Type': 'application/json' } })
beforeEach(() => {
  api.app.mockResolvedValue(appInfo())
  api.deletePage.mockResolvedValue({ ok: true })
  vi.stubGlobal('fetch', vi.fn(async (url: string) => json(url.includes('/page/6') ? yaml : url.includes('/page/2') ? designer : shell)))
})
afterEach(() => { vi.resetAllMocks(); vi.unstubAllGlobals() })

function show() {
  return render(
    <MantineProvider>
      <ModalsProvider>
        <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
          <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={['/w/builder/app/999999/page/1']}>
            <ModalHost>
              <Routes><Route path="/w/:ws/app/:app/page/:page" element={<PageView />} /></Routes>
            </ModalHost>
          </MemoryRouter>
        </QueryClientProvider>
      </ModalsProvider>
    </MantineProvider>,
  )
}

it('PageListRegion lists pages and asks before deleting a referenced page', async () => {
  api.references.mockResolvedValue([{ file: 'pages/p1.yaml', where: 'button go', detail: 'target page 2' }])
  show()
  expect(await screen.findByText('Detail')).toBeTruthy()
  expect(screen.getByText('pages/p2.yaml', { exact: false })).toBeTruthy()

  fireEvent.click(screen.getAllByText('Delete')[1])
  expect(await screen.findByText(/still referenced/)).toBeTruthy()
  expect(screen.getByText(/target page 2/)).toBeTruthy()
  expect(api.deletePage).not.toHaveBeenCalled()

  fireEvent.click(screen.getByText('OK'))
  await waitFor(() => expect(api.deletePage).toHaveBeenCalledWith(2, 'h2', true))
  await waitFor(() => expect(api.app).toHaveBeenCalledTimes(2)) // list reloaded
})

it('PageListRegion still confirms an unreferenced delete and cancel keeps the page', async () => {
  api.references.mockResolvedValue([])
  show()
  await screen.findByText('Detail')
  fireEvent.click(screen.getAllByText('Delete')[1])
  expect(await screen.findByText(/Delete page 2/)).toBeTruthy()
  fireEvent.click(screen.getByText('Cancel'))
  await waitFor(() => expect(screen.queryByText(/Delete page 2/)).toBeNull())
  expect(api.deletePage).not.toHaveBeenCalled()
})

const fetched = (...parts: string[]) =>
  (fetch as unknown as ReturnType<typeof vi.fn>).mock.calls.some(([u]) => parts.every((x) => String(u).includes(x)))

it('Open navigates to the designer with P2_PAGE', async () => {
  show()
  await screen.findByText('Detail')
  fireEvent.click(screen.getAllByText('Open')[1])
  await waitFor(() => expect(fetched('/page/2', 'P2_PAGE=2')).toBe(true))
})

it('Edit YAML targets page 6 with P6_PATH', async () => {
  show()
  await screen.findByText('Detail')
  fireEvent.click(screen.getAllByText('Edit YAML')[0])
  await waitFor(() => expect(fetched('/page/6', 'P6_PATH=pages%2Fp1.yaml')).toBe(true))
})

it('Create page targets page 5', async () => {
  show()
  await screen.findByText('Detail')
  fireEvent.click(screen.getByText('Create page'))
  await waitFor(() => expect(fetched('/page/5')).toBe(true))
})

function closeCreateWith(items: Record<string, string>) {
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    if (url.endsWith('/page/5/submit')) return json({ ok: true, items, close_dialog: true })
    if (url.includes('/page/5')) return json(create)
    if (url.includes('/page/2')) return json(designer)
    return json(shell)
  }))
}

it('closing the create modal with P2_PAGE refreshes the list and opens the designer for it', async () => {
  closeCreateWith({ P2_PAGE: '7' })
  show()
  await screen.findByText('Detail')
  fireEvent.click(screen.getByText('Create page'))
  fireEvent.click(await screen.findByRole('button', { name: 'Go' }))
  await waitFor(() => expect(fetched('/page/2', 'P2_PAGE=7')).toBe(true))
  await waitFor(() => expect(api.app).toHaveBeenCalledTimes(2))
})

it('closing a modal with no items only refreshes the list', async () => {
  closeCreateWith({})
  show()
  await screen.findByText('Detail')
  fireEvent.click(screen.getByText('Create page'))
  fireEvent.click(await screen.findByRole('button', { name: 'Go' }))
  await waitFor(() => expect(api.app).toHaveBeenCalledTimes(2))
  expect(fetched('/page/2')).toBe(false)
})
