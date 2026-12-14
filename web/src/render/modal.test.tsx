import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ModalHost } from './ModalHost'
import { PageView } from './PageView'
import '../regions'
import '../items'
import type { ClientPage, RegionData } from '../api/types'

const opener: ClientPage = {
  files: { app: '', workspace: '' },
  app_id: 1, page_no: 2, title: 'Orders', mode: 'normal', breadcrumb: [],
  regions: [{ static_id: 'orders', seq: 1, type: 'report', title: 'Order list', col_span: 12, settings: {} }],
  items: [],
  buttons: [
    { static_id: 'NEW', seq: 1, label: 'New order', action: 'redirect', target: { page: 4 } },
    { static_id: 'HOME', seq: 2, label: 'Go home', action: 'redirect', target: { page: 5 } },
  ],
  dynamic_actions: [{
    static_id: 'closed', seq: 1, event: 'dialog_closed', selector: { type: 'page' },
    actions: [{ seq: 1, branch: 'true', action: 'refresh', settings: { regions: ['orders'] } }],
  }],
  values: {},
}
const modal: ClientPage = {
  files: { app: '', workspace: '' },
  app_id: 1, page_no: 4, title: 'Edit order', mode: 'modal', breadcrumb: [],
  regions: [{ static_id: 'form', seq: 1, type: 'form', title: 'Form', col_span: 12, settings: {} }],
  items: [{ name: 'P4_NAME', seq: 1, region_static_id: 'form', type: 'text', label: 'Name', settings: {} }],
  buttons: [{ static_id: 'SAVE', seq: 1, region_static_id: 'form', label: 'Save', action: 'submit', hot: true }],
  dynamic_actions: [], values: { P4_NAME: 'Ring' },
}
const normal: ClientPage = { ...opener, page_no: 5, title: 'Home', regions: [], buttons: [], dynamic_actions: [] }
const data: RegionData = { columns: [{ name: 'id', heading: 'Id', escape: true }], rows: [{ id: 1 }], total: 1 }

const json = (b: unknown, status = 200) => new Response(JSON.stringify(b), { status, headers: { 'Content-Type': 'application/json' } })
const fetchMock = vi.fn()
let submitResult: { status: number; body: unknown }
beforeEach(() => {
  submitResult = { status: 200, body: { ok: true, items: {}, close_dialog: true } }
  fetchMock.mockImplementation(async (url: string) => {
    if (url.includes('/views')) return json([])
    if (url.endsWith('/page/4/submit')) return json(submitResult.body, submitResult.status)
    if (url.endsWith('/region/orders/data')) return json(data)
    if (url.includes('/page/4')) return json(modal)
    if (url.includes('/page/5')) return json(normal)
    return json(opener)
  })
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => { fetchMock.mockReset(); vi.unstubAllGlobals() })

const Where = () => <div data-testid="loc">{useLocation().pathname}</div>
const ordersFetches = () => fetchMock.mock.calls.filter(([u]) => String(u).endsWith('/region/orders/data')).length
const pageFetches = (n: number) => fetchMock.mock.calls.filter(([u, i]) => String(u).includes(`/page/${n}`) && (!i || !i.method || i.method === 'GET')).length

function renderApp() {
  return render(
    <MantineProvider>
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={['/w/demo/app/1/page/2']}>
          <Where />
          <ModalHost>
            <Routes><Route path="/w/:ws/app/:app/page/:page" element={<PageView />} /></Routes>
          </ModalHost>
        </MemoryRouter>
      </QueryClientProvider>
    </MantineProvider>,
  )
}

it('a button targeting a modal page opens it over the opener', async () => {
  renderApp()
  await screen.findByText('Order list')
  fireEvent.click(screen.getByRole('button', { name: 'New order' }))
  expect(await screen.findByText('Edit order')).toBeTruthy()
  expect((screen.getByLabelText('Name') as HTMLInputElement).value).toBe('Ring')
  expect(screen.getByText('Order list')).toBeTruthy() // opener stays mounted
  expect(screen.getByTestId('loc').textContent).toBe('/w/demo/app/1/page/2')
  expect(pageFetches(4)).toBe(1)
})

it('submit close_dialog closes the modal and the opener dialog_closed DA refreshes the region', async () => {
  renderApp()
  await screen.findByText('Order list')
  await waitFor(() => expect(ordersFetches()).toBe(1))
  fireEvent.click(screen.getByRole('button', { name: 'New order' }))
  await screen.findByText('Edit order')
  fireEvent.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() => expect(screen.queryByText('Edit order')).toBeNull())
  await waitFor(() => expect(ordersFetches()).toBe(2))
  const submit = fetchMock.mock.calls.find(([u]) => String(u).endsWith('/page/4/submit'))!
  expect(JSON.parse(submit[1].body)).toEqual({ items: { P4_NAME: 'Ring' }, button: 'SAVE' })
})

it('page errors stay in the modal and do not close it', async () => {
  submitResult = { status: 200, body: { ok: false, items: {}, page_errors: ['Out of stock'] } }
  renderApp()
  await screen.findByText('Order list')
  fireEvent.click(screen.getByRole('button', { name: 'New order' }))
  await screen.findByText('Edit order')
  fireEvent.click(screen.getByRole('button', { name: 'Save' }))
  expect(await screen.findByText('Out of stock')).toBeTruthy()
  expect(screen.getByText('Edit order')).toBeTruthy()
  expect(ordersFetches()).toBe(1)
})

it('a button targeting a normal page navigates', async () => {
  renderApp()
  await screen.findByText('Order list')
  fireEvent.click(screen.getByRole('button', { name: 'Go home' }))
  await waitFor(() => expect(screen.getByTestId('loc').textContent).toBe('/w/demo/app/1/page/5'))
  await screen.findByRole('heading', { name: 'Home' })
  expect(pageFetches(5)).toBe(1) // the mode check seeds the page cache
})

it('closing a modal with the X does not fire dialog_closed on the opener', async () => {
  renderApp()
  await screen.findByText('Order list')
  await waitFor(() => expect(ordersFetches()).toBe(1))
  fireEvent.click(screen.getByRole('button', { name: 'New order' }))
  await screen.findByText('Edit order')
  fireEvent.click(document.querySelector('.mantine-Modal-close') as Element)
  await waitFor(() => expect(screen.queryByText('Edit order')).toBeNull())
  await new Promise((r) => setTimeout(r, 50))
  expect(ordersFetches()).toBe(1)
})

it('a grid link column to a modal page fires dialog_closed for the grid region', async () => {
  const saved = { regions: opener.regions, dynamic_actions: opener.dynamic_actions, buttons: opener.buttons }
  opener.regions = [{ static_id: 'orders', seq: 1, type: 'grid', title: 'Order grid', col_span: 12, settings: {} }]
  opener.buttons = []
  opener.dynamic_actions = [{
    static_id: 'closed', seq: 1, event: 'dialog_closed', selector: { type: 'region', name: 'orders' },
    actions: [{ seq: 1, branch: 'true', action: 'refresh', settings: { regions: ['orders'] } }],
  }]
  const savedData = data.columns
  data.columns = [{ name: 'id', heading: 'Id', escape: true, link: { page: 4, items: { P4_ID: '#ID#' } } }]
  try {
    renderApp()
    fireEvent.click(await screen.findByRole('link', { name: '1' }))
    await screen.findByText('Edit order')
    await waitFor(() => expect(ordersFetches()).toBe(1))
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(screen.queryByText('Edit order')).toBeNull())
    await waitFor(() => expect(ordersFetches()).toBe(2))
  } finally {
    Object.assign(opener, saved)
    data.columns = savedData
  }
})
