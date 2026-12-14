import { fireEvent, render, screen } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { AppRoutes } from './AppRoutes'
import './regions'
import './items'
import type { ClientPage } from './api/types'

const base: ClientPage = {
  files: { app: '', workspace: '' },
  app_id: 1, page_no: 2, title: 'Orders', mode: 'normal', breadcrumb: [], regions: [], items: [],
  buttons: [{ static_id: 'NEW', seq: 1, label: 'New order', action: 'redirect', target: { page: 4 } }],
  dynamic_actions: [], values: {},
}
const modal: ClientPage = { ...base, page_no: 4, title: 'Edit order', mode: 'modal', buttons: [] }

const json = (b: unknown) => new Response(JSON.stringify(b), { status: 200, headers: { 'Content-Type': 'application/json' } })
const fetchMock = vi.fn()
beforeEach(() => {
  fetchMock.mockImplementation(async (url: string) => {
    if (url.endsWith('/me')) return json({ username: 'sam', workspace: 'demo', permissions: [] })
    if (url.endsWith('/nav')) return json([])
    if (url.endsWith('/assets')) return json({ css_files: [], js_files: [], css: '', js: '', files: { app: '', workspace: '' } })
    if (url.includes('/page/4')) return json(modal)
    return json(base)
  })
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => { fetchMock.mockReset(); vi.unstubAllGlobals() })

const Where = () => <div data-testid="loc">{useLocation().pathname}</div>

it('the real app route tree mounts ModalHost: a modal target opens over the page without navigating', async () => {
  render(
    <MantineProvider>
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={['/w/demo/app/1/page/2']}>
          <Where />
          <AppRoutes />
        </MemoryRouter>
      </QueryClientProvider>
    </MantineProvider>,
  )
  fireEvent.click(await screen.findByRole('button', { name: 'New order' }))
  expect(await screen.findByText('Edit order')).toBeTruthy()
  expect(screen.getByTestId('loc').textContent).toBe('/w/demo/app/1/page/2')
})
