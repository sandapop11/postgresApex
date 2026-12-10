import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PageView } from '../render/PageView'
import '.'
import type { ClientPage, RegionData } from '../api/types'

const page: ClientPage = {
  app_id: 100, page_no: 2, title: 'Things', mode: 'normal', breadcrumb: [],
  regions: [{
    static_id: 'g', seq: 1, type: 'grid', title: 'Grid', col_span: 12, settings: { page_size: 10 },
  }],
  items: [], buttons: [], dynamic_actions: [], values: {},
}
const data: RegionData = {
  columns: [
    { name: 'id', heading: 'Id', format: 'number', escape: true },
    { name: 'name', heading: 'Name', escape: true },
    { name: 'tag', heading: 'Tag', html_expr: '<b>#NAME#</b>', escape: true },
    { name: 'open', heading: 'Open', link: { page: 3, items: { P3_ID: '#ID#' } }, escape: true },
  ],
  rows: [{ id: 7, name: 'Bob', tag: 'x', open: 'go' }],
  total: 1,
}

const json = (b: unknown) => new Response(JSON.stringify(b), { status: 200, headers: { 'Content-Type': 'application/json' } })
const fetchMock = vi.fn()
beforeEach(() => {
  fetchMock.mockImplementation(async (url: string) => {
    if (url.includes('/views')) return json([])
    if (url.includes('/data')) return json(data)
    return json(page)
  })
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => { fetchMock.mockReset(); vi.unstubAllGlobals() })

const Where = () => <div data-testid="loc">{useLocation().pathname + useLocation().search}</div>

function renderPage() {
  return render(
    <MantineProvider>
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={['/w/demo/app/100/page/2']}>
          <Where />
          <Routes>
            <Route path="/w/:ws/app/:app/page/:page" element={<PageView />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </MantineProvider>,
  )
}

const dataBodies = () => fetchMock.mock.calls
  .filter(([u]) => String(u).endsWith('/region/g/data'))
  .map(([, init]) => JSON.parse(init.body as string))

it('sorts by clicking a header', async () => {
  renderPage()
  await screen.findByText('Bob')
  fireEvent.click(screen.getByRole('button', { name: /^Name/ }))
  await waitFor(() => expect(dataBodies().at(-1).sort).toEqual([{ column: 'name', desc: false }]))
  fireEvent.click(screen.getByRole('button', { name: /^Name/ }))
  await waitFor(() => expect(dataBodies().at(-1).sort).toEqual([{ column: 'name', desc: true }]))
})

it('filters with contains from the filter row', async () => {
  renderPage()
  await screen.findByText('Bob')
  fireEvent.change(screen.getByLabelText('Filter Name'), { target: { value: 'bo' } })
  await waitFor(() => expect(dataBodies().at(-1).filters).toEqual([{ column: 'name', op: 'contains', value: 'bo' }]))
  fireEvent.change(screen.getByLabelText('Filter Id from'), { target: { value: '5' } })
  await waitFor(() => expect(dataBodies().at(-1).filters).toContainEqual({ column: 'id', op: 'gte', value: '5' }))
})

it('shows html_expr literally when escape is true', async () => {
  renderPage()
  expect(await screen.findByText('<b>Bob</b>')).toBeTruthy()
})

it('renders raw html only when escape is false', async () => {
  data.columns[2].escape = false
  try {
    renderPage()
    await screen.findByText('Bob', { selector: 'b' })
  } finally { data.columns[2].escape = true }
})

it('link column navigates with substituted items', async () => {
  renderPage()
  const a = await screen.findByRole('link', { name: 'go' })
  expect(a.getAttribute('href')).toBe('/w/demo/app/100/page/3?P3_ID=7')
  fireEvent.click(a)
  await waitFor(() => expect(screen.getByTestId('loc').textContent).toBe('/w/demo/app/100/page/3?P3_ID=7'))
})
