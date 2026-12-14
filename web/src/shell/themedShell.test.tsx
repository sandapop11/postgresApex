import { render, screen, waitFor, within } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { AppRoutes } from '../AppRoutes'
import '../regions'
import '../items'
import type { AppTheme, ClientPage, NavEntry } from '../api/types'
import { ThemeHost } from '../theme/ThemeHost'

const home: ClientPage = {
  files: { app: '', workspace: '' },
  app_id: 100, page_no: 3, title: 'Dashboard', mode: 'normal', breadcrumb: [], regions: [], items: [],
  buttons: [], dynamic_actions: [], values: {},
}
const nav: NavEntry[] = [
  { static_id: 'home', label: 'Home', icon: 'fa fa-home', target: { page: 3 } },
  { static_id: 'admin', label: 'Admin', children: [{ static_id: 'users', label: 'Users', target: { page: 5 } }] },
]
let look: AppTheme
const json = (b: unknown) => new Response(JSON.stringify(b), { status: 200, headers: { 'Content-Type': 'application/json' } })
const fetchMock = vi.fn()
beforeEach(() => {
  fetchMock.mockImplementation(async (url: string) => {
    if (url.endsWith('/me')) return json({ username: 'sam', workspace: 'demo', permissions: [], apps: [] })
    if (url.endsWith('/nav')) return json(nav)
    if (url.endsWith('/theme')) return json(look)
    if (url.endsWith('/assets')) return json({ css_files: [], js_files: [], css: '', js: '', files: { app: '', workspace: '' } })
    return json(home)
  })
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => { fetchMock.mockReset(); vi.unstubAllGlobals() })

function renderApp() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <ThemeHost>
      <QueryClientProvider client={qc}>
        <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={['/w/demo/app/100/page/3']}>
          <AppRoutes />
        </MemoryRouter>
      </QueryClientProvider>
    </ThemeHost>,
  )
}

it('shows the app name, a footer and side menu icons; the default look otherwise', async () => {
  look = { name: 'Acme orders', theme: { nav: { show_icons: true }, footer: { text: '(c) {year} Acme' } } }
  renderApp()
  await waitFor(() => expect(screen.getByTestId('app-name').textContent).toBe('Acme orders'))
  await waitFor(() => expect(document.title).toBe('Acme orders'))
  expect(screen.getByTestId('app-footer').textContent).toBe(`(c) ${new Date().getFullYear()} Acme`)
  const navbar = screen.getByTestId('app-navbar')
  await within(navbar).findByText('Home')
  expect(within(navbar).getByTestId('nav-icon').className).toBe('fa fa-home')
  expect(document.documentElement.getAttribute('data-mantine-color-scheme')).toBe('light')
})

it('top layout puts the menu in the header with dropdowns; logo, hidden name, header colors, dark scheme', async () => {
  look = {
    name: 'Acme', theme: {
      color_scheme: 'dark',
      header: { logo: '/static/w/demo/app/100/v1/logo.png', hide_name: true, background: '#0b7285', color: '#ffffff' },
      nav: { layout: 'top' },
    },
  }
  renderApp()
  const top = await screen.findByTestId('top-nav')
  expect((await within(top).findByRole('link', { name: 'Home' })).getAttribute('href')).toBe('/w/demo/app/100/page/3')
  within(top).getByRole('button', { name: /Admin/ })
  expect(screen.getByTestId('app-logo').getAttribute('src')).toBe('/static/w/demo/app/100/v1/logo.png')
  expect(screen.queryByTestId('app-name')).toBeNull()
  expect(screen.getByTestId('app-header').style.background).toBe('rgb(11, 114, 133)')
  expect(screen.queryByTestId('nav-toggle')).toBeNull()
  await waitFor(() => expect(document.documentElement.getAttribute('data-mantine-color-scheme')).toBe('dark'))
})

it('layout none has no menu at all', async () => {
  look = { name: 'Kiosk', theme: { nav: { layout: 'none' } } }
  renderApp()
  await screen.findByText('Kiosk')
  expect(screen.queryByTestId('app-navbar')).toBeNull()
  expect(screen.queryByTestId('nav-toggle-mobile')).toBeNull()
})

it('gives the tab title back when the shell goes away', async () => {
  document.title = 'Before'
  look = { name: 'Acme orders', theme: {} }
  const r = renderApp()
  await waitFor(() => expect(document.title).toBe('Acme orders'))
  r.unmount()
  expect(document.title).toBe('Before')
})
