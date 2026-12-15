import { render, screen } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PageView } from './PageView'
import { fileBases, setFileBases } from './assets'
import { registerRegion } from './registry'
import '../regions'
import '../items'
import type { ClientPage } from '../api/types'

const page: ClientPage = {
  files: { app: '', workspace: '' },
  app_id: 1, page_no: 2, title: 'Orders', mode: 'normal', user: 'ram',
  breadcrumb: [{ page_no: 1, title: 'Home' }, { page_no: 2, title: 'Orders' }],
  regions: [
    { static_id: 'r1', seq: 1, type: 'static', title: 'Welcome', col_span: 12, settings: { template: 'Hello &P2_WHO. from &APP_USER.' } },
    { static_id: 'r2', seq: 2, type: 'breadcrumb', title: '', col_span: 12, settings: {} },
    { static_id: 'r3', seq: 3, type: 'hologram', title: 'Odd', col_span: 6, settings: {} },
  ],
  items: [], buttons: [], dynamic_actions: [], values: { P2_WHO: '<i>you</i>' },
}

const fetchMock = vi.fn()
beforeEach(() => {
  fetchMock.mockResolvedValue(new Response(JSON.stringify(page), { status: 200, headers: { 'Content-Type': 'application/json' } }))
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => { fetchMock.mockReset(); vi.unstubAllGlobals() })

function renderPage() {
  return render(
    <MantineProvider>
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={['/w/demo/app/1/page/2?P2_ID=5']}>
          <Routes><Route path="/w/:ws/app/:app/page/:page" element={<PageView />} /></Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </MantineProvider>,
  )
}

it('renders title, static region, breadcrumb and unsupported types', async () => {
  renderPage()
  expect((await screen.findAllByText('Orders')).length).toBeGreaterThan(0)
  expect(await screen.findByText('Hello <i>you</i> from ram')).toBeTruthy() // escaped, so shown as text; APP_USER built-in
  const home = screen.getByRole('link', { name: 'Home' })
  expect(home.getAttribute('href')).toBe('/w/demo/app/1/page/1')
  expect(screen.getByText(/Unsupported region type: hologram/)).toBeTruthy()

  const [url, init] = fetchMock.mock.calls[0]
  expect(url).toBe('/api/w/demo/app/1/page/2?P2_ID=5')
  expect(init.credentials).toBe('include')
  expect(new Headers(init.headers).get('X-APX-Request')).toBe('1')
})

it('renders the items of any region type, form items once', async () => {
  const withItems: ClientPage = {
    ...page,
    regions: [
      { static_id: 'filters', seq: 1, type: 'static', title: 'Filter', col_span: 12, settings: {} },
      { static_id: 'f', seq: 2, type: 'form', title: 'Form', col_span: 12, settings: {} },
      { static_id: 'odd', seq: 3, type: 'hologram', title: 'Odd', col_span: 12, settings: {} },
    ],
    items: [
      { name: 'P2_STATUS', seq: 1, region_static_id: 'filters', type: 'text', label: 'Status', settings: {} },
      { name: 'P2_NAME', seq: 2, region_static_id: 'f', type: 'text', label: 'Name', settings: {} },
      { name: 'P2_ODD', seq: 3, region_static_id: 'odd', type: 'text', label: 'Odd item', settings: {} },
      { name: 'P2_ID', seq: 4, region_static_id: 'filters', type: 'hidden', label: '', settings: {} },
    ],
    values: { P2_STATUS: 'Ready', P2_NAME: 'Ram', P2_ODD: 'x' },
  }
  fetchMock.mockResolvedValue(new Response(JSON.stringify(withItems), { status: 200, headers: { 'Content-Type': 'application/json' } }))
  renderPage()
  expect(((await screen.findByLabelText('Status')) as HTMLInputElement).value).toBe('Ready')
  expect(screen.getAllByLabelText('Name')).toHaveLength(1)
  expect((screen.getByLabelText('Odd item') as HTMLInputElement).value).toBe('x')
})

it('a region that throws shows an error box; the rest of the page still renders', async () => {
  registerRegion('test_boom', () => { throw new Error('schema is null') })
  const spy = vi.spyOn(console, 'error').mockImplementation(() => {})
  try {
    const broken: ClientPage = {
      ...page,
      regions: [
        { static_id: 'bad', seq: 1, type: 'test_boom', title: 'Bad', col_span: 12, settings: {} },
        { static_id: 'ok', seq: 2, type: 'static', title: 'Fine', col_span: 12, settings: { template: 'still here' } },
      ],
    }
    fetchMock.mockResolvedValue(new Response(JSON.stringify(broken), { status: 200, headers: { 'Content-Type': 'application/json' } }))
    renderPage()
    expect(await screen.findByText('still here')).toBeTruthy()
    expect(screen.getByText(/Region bad could not be displayed/)).toBeTruthy()
    expect(screen.getByText(/schema is null/)).toBeTruthy()
  } finally { spy.mockRestore() }
})

it('a raw_html static region renders its template as HTML with substituted values escaped', async () => {
  const raw: ClientPage = {
    ...page,
    regions: [{ static_id: 'r', seq: 1, type: 'static', title: '', col_span: 12, settings: { raw_html: true, template: '<b>&P2_WHO.</b>' } }],
    values: { P2_WHO: '<img src=x onerror=alert(1)><script>alert(2)</script>' },
  }
  fetchMock.mockResolvedValue(new Response(JSON.stringify(raw), { status: 200, headers: { 'Content-Type': 'application/json' } }))
  const { container } = renderPage()
  const b = await screen.findByText('<img src=x onerror=alert(1)><script>alert(2)</script>', { selector: 'b' })
  expect(b.children).toHaveLength(0)
  expect(container.querySelector('img, script')).toBeNull()
})

it('page css adds a style while mounted and removes it on unmount', async () => {
  fetchMock.mockResolvedValue(new Response(JSON.stringify({ ...page, css: '.pv-x{color:red}' }), { status: 200, headers: { 'Content-Type': 'application/json' } }))
  const { unmount } = renderPage()
  await screen.findByText('Hello <i>you</i> from ram')
  expect(Array.from(document.head.querySelectorAll('style')).some((s) => s.textContent === '.pv-x{color:red}')).toBe(true)
  unmount()
  expect(Array.from(document.head.querySelectorAll('style')).some((s) => s.textContent === '.pv-x{color:red}')).toBe(false)
})

it("uses the page payload's file bases for #APP_FILES# / #WORKSPACE_FILES#", async () => {
  setFileBases({ app: '/static/w/demo/app/1/vOLD/', workspace: '/static/w/demo/files/vOLD/' }) // from an earlier assets load
  const files = { app: '/static/w/demo/app/1/vNEW/', workspace: '/static/w/demo/files/vNEW/' }
  const withFiles: ClientPage = {
    ...page,
    files,
    regions: [{ static_id: 'r', seq: 1, type: 'static', title: '', col_span: 12, settings: { template: 'logo #APP_FILES#x.png brand #WORKSPACE_FILES#b.svg' } }],
  }
  fetchMock.mockResolvedValue(new Response(JSON.stringify(withFiles), { status: 200, headers: { 'Content-Type': 'application/json' } }))
  renderPage()
  expect(await screen.findByText('logo /static/w/demo/app/1/vNEW/x.png brand /static/w/demo/files/vNEW/b.svg')).toBeTruthy()
  expect(fileBases()).toEqual(files)
})

it('places positioned items and buttons in the slot bars above and below the region content', async () => {
  const slotted: ClientPage = {
    ...page,
    regions: [
      { static_id: 'rep', seq: 1, type: 'static', title: 'Orders', col_span: 12, settings: { template: 'BODY' } },
      { static_id: 'odd', seq: 2, type: 'hologram', title: 'Odd', col_span: 12, settings: {} },
    ],
    items: [
      { name: 'P2_SEARCH', seq: 1, region_static_id: 'rep', type: 'text', label: 'Search', settings: {}, position: 'top_left' },
      { name: 'P2_BODY', seq: 2, region_static_id: 'rep', type: 'text', label: 'Body item', settings: {} },
      { name: 'P2_GONE', seq: 3, region_static_id: 'rep', type: 'hidden', label: '', settings: {}, position: 'top_center' },
    ],
    buttons: [
      { static_id: 'ADD', seq: 1, region_static_id: 'rep', label: 'Add', action: 'da', position: 'top_right' },
      { static_id: 'PREV', seq: 2, region_static_id: 'rep', label: 'Prev', action: 'da', position: 'bottom_left' },
      { static_id: 'MID', seq: 3, region_static_id: 'rep', label: 'Mid', action: 'da', position: 'bottom_center' },
      { static_id: 'NEXT', seq: 4, region_static_id: 'rep', label: 'Next', action: 'da', position: 'bottom_right' },
      { static_id: 'PLAIN', seq: 5, region_static_id: 'rep', label: 'Plain', action: 'da' },
      { static_id: 'ODDB', seq: 1, region_static_id: 'odd', label: 'Odd top', action: 'da', position: 'top_center' },
    ],
  }
  fetchMock.mockResolvedValue(new Response(JSON.stringify(slotted), { status: 200, headers: { 'Content-Type': 'application/json' } }))
  renderPage()
  const top = await screen.findByTestId('slots-top-rep')
  const bottom = screen.getByTestId('slots-bottom-rep')
  const cell = (id: string) => screen.getByTestId(id)
  expect(cell('slot-top_left-rep').contains(screen.getByLabelText('Search'))).toBe(true)
  expect(cell('slot-top_center-rep').children).toHaveLength(0) // hidden items never show
  expect(cell('slot-top_right-rep').textContent).toBe('Add')
  expect(cell('slot-bottom_left-rep').textContent).toBe('Prev')
  expect(cell('slot-bottom_center-rep').textContent).toBe('Mid')
  expect(cell('slot-bottom_right-rep').textContent).toBe('Next')
  // The body keeps unpositioned items and buttons, each shown once; the top bar sits above the content.
  expect(screen.getAllByLabelText('Body item')).toHaveLength(1)
  expect(screen.getAllByLabelText('Search')).toHaveLength(1)
  expect(screen.getAllByRole('button', { name: 'Add' })).toHaveLength(1)
  expect(top.contains(screen.getByRole('button', { name: 'Plain' }))).toBe(false)
  expect(bottom.contains(screen.getByRole('button', { name: 'Plain' }))).toBe(false)
  const body = screen.getByText('BODY')
  expect(top.compareDocumentPosition(body) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(body.compareDocumentPosition(bottom) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  // An unsupported region still shows its slots.
  expect(cell('slot-top_center-odd').textContent).toBe('Odd top')
})
