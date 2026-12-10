import { render, screen } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PageView } from './PageView'
import '../regions'
import type { ClientPage } from '../api/types'

const page: ClientPage = {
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
