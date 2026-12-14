import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PageView } from '../render/PageView'
import '.'
import '../items'
import type { ClientPage, RegionData } from '../api/types'

const page: ClientPage = {
  files: { app: '', workspace: '' },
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

it('escape false renders the template as HTML but still escapes substituted values', async () => {
  data.columns[2].escape = false
  data.columns[2].html_expr = '<b>#NAME#</b><i>&P2_X.</i>'
  page.values = { P2_X: '<script>alert(1)</script>' }
  data.rows[0].name = '<img src=x onerror=alert(1)>'
  try {
    const { container } = renderPage()
    const b = await screen.findByText('<img src=x onerror=alert(1)>', { selector: 'b' })
    expect(b.querySelector('img')).toBeNull()
    expect(screen.getByText('<script>alert(1)</script>', { selector: 'i' })).toBeTruthy()
    expect(container.querySelector('script, img')).toBeNull()
  } finally {
    data.columns[2].escape = true
    data.columns[2].html_expr = '<b>#NAME#</b>'
    page.values = {}
    data.rows[0].name = 'Bob'
  }
})

it('link column navigates with substituted items', async () => {
  renderPage()
  const a = await screen.findByRole('link', { name: 'go' })
  expect(a.getAttribute('href')).toBe('/w/demo/app/100/page/3?P3_ID=7')
  fireEvent.click(a)
  await waitFor(() => expect(screen.getByTestId('loc').textContent).toBe('/w/demo/app/100/page/3?P3_ID=7'))
})

// Region data follows the APEX model: item values are read at fetch time; the region reloads on page load,
// refreshRegion (here a change DA) and its own paging/sort/filter, never on a keystroke in an item.
const filtered: ClientPage = {
  ...page,
  regions: [
    { static_id: 'filters', seq: 1, type: 'static', title: 'Filter', col_span: 12, settings: {} },
    { static_id: 'g', seq: 2, type: 'grid', title: 'Grid', col_span: 12, settings: { page_size: 10 } },
  ],
  items: [
    { name: 'P2_STATUS', seq: 1, region_static_id: 'filters', type: 'text', label: 'Status', settings: {} },
    { name: 'P2_NOTE', seq: 2, region_static_id: 'filters', type: 'text', label: 'Note', settings: {} },
  ],
  dynamic_actions: [{
    static_id: 'status', seq: 1, event: 'change', selector: { type: 'item', name: 'P2_STATUS' },
    actions: [{ seq: 1, branch: 'true', action: 'refresh', settings: { regions: ['g'] } }],
  }],
  values: { P2_STATUS: '', P2_NOTE: '' },
}
const many = (total: number, offset: number): RegionData => ({
  columns: data.columns,
  rows: offset < total ? [{ id: offset + 1, name: `Row ${offset + 1}`, tag: 'x', open: 'go' }] : [],
  total,
})

function renderFiltered(total: () => number) {
  fetchMock.mockImplementation(async (url: string, init?: RequestInit) => {
    if (url.includes('/views')) return json([])
    if (url.includes('/data')) return json(many(total(), JSON.parse(init!.body as string).offset))
    return json(filtered)
  })
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <MantineProvider>
      <QueryClientProvider client={qc}>
        <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={['/w/demo/app/100/page/2']}>
          <Routes><Route path="/w/:ws/app/:app/page/:page" element={<PageView />} /></Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </MantineProvider>,
  )
  return qc
}
const settle = () => new Promise((r) => setTimeout(r, 50))

it('typing in an item does not refetch region data', async () => {
  renderFiltered(() => 1)
  await screen.findByText('Row 1')
  await settle()
  const before = dataBodies().length
  fireEvent.change(screen.getByLabelText('Note'), { target: { value: 'abc' } })
  fireEvent.change(screen.getByLabelText('Note'), { target: { value: 'abcd' } })
  await settle()
  expect(dataBodies().length).toBe(before)
})

it('a refresh DA refetches with the current item values', async () => {
  renderFiltered(() => 1)
  await screen.findByText('Row 1')
  fireEvent.change(screen.getByLabelText('Note'), { target: { value: 'n' } })
  fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'Ready' } })
  await waitFor(() => expect(dataBodies().at(-1).items).toMatchObject({ P2_STATUS: 'Ready', P2_NOTE: 'n' }))
})

it('a refresh goes back to page 1', async () => {
  renderFiltered(() => 60)
  await screen.findByText('Row 1')
  fireEvent.click(screen.getByRole('button', { name: '3' }))
  await screen.findByText('Row 21')
  fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'Ready' } })
  await waitFor(() => expect(dataBodies().at(-1)).toMatchObject({ offset: 0, items: { P2_STATUS: 'Ready' } }))
  expect(dataBodies().filter((b) => b.items.P2_STATUS === 'Ready' && b.offset !== 0)).toEqual([])
  expect(await screen.findByText('Row 1')).toBeTruthy()
})

it('clamps to the last page when the total shrinks', async () => {
  let total = 60
  const qc = renderFiltered(() => total)
  await screen.findByText('Row 1')
  fireEvent.click(screen.getByRole('button', { name: '6' }))
  await screen.findByText('Row 51')
  total = 15
  await qc.invalidateQueries({ queryKey: ['region'] })
  await waitFor(() => expect(dataBodies().at(-1).offset).toBe(10))
  expect(await screen.findByText('Row 11')).toBeTruthy()
  expect(screen.queryByText('No data found')).toBeNull()
})
