import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AppRoutes } from '../AppRoutes'
import '../regions'
import '../items'
import type { ClientPage, Me } from '../api/types'
import { safeNext } from './Login'

const home: ClientPage = {
  files: { app: '', workspace: '' },
  app_id: 100, page_no: 3, title: 'Dashboard', mode: 'normal', breadcrumb: [], regions: [], items: [],
  buttons: [], dynamic_actions: [], values: {},
}
let me: Me
const json = (b: unknown, status = 200) => new Response(JSON.stringify(b), { status, headers: { 'Content-Type': 'application/json' } })
const fetchMock = vi.fn()
beforeEach(() => {
  me = { username: 'sam', workspace: 'demo', permissions: [], apps: [{ id: 100, name: 'Demo', home_page: 3 }] }
  fetchMock.mockImplementation(async (url: string) => {
    if (url.endsWith('/me') || url.endsWith('/login')) return json(me)
    if (url.endsWith('/logout')) return json({ ok: true })
    if (url.endsWith('/nav')) return json([])
    if (url.endsWith('/assets')) return json({ css_files: [], js_files: [], css: '', js: '', files: { app: '', workspace: '' } })
    return json(home)
  })
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => { fetchMock.mockReset(); vi.unstubAllGlobals() })

const Where = () => { const l = useLocation(); return <div data-testid="loc">{l.pathname + l.search}</div> }
const loc = () => screen.getByTestId('loc').textContent

function renderAt(path: string, qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })) {
  render(
    <MantineProvider>
      <QueryClientProvider client={qc}>
        <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={[path]}>
          <Where />
          <AppRoutes />
        </MemoryRouter>
      </QueryClientProvider>
    </MantineProvider>,
  )
  return qc
}

async function signIn() {
  fireEvent.change(await screen.findByLabelText(/Username/), { target: { value: 'sam' } })
  fireEvent.change(screen.getByLabelText(/Password/), { target: { value: 'pw' } })
  fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
}

it('the app root opens the app home page', async () => {
  renderAt('/w/demo/app/100')
  await waitFor(() => expect(loc()).toBe('/w/demo/app/100/page/3'))
  expect((await screen.findAllByText('Dashboard')).length).toBeGreaterThan(0)
})

it('login without next lands on the home page of the only app', async () => {
  renderAt('/w/demo/login')
  await signIn()
  await waitFor(() => expect(loc()).toBe('/w/demo/app/100/page/3'))
})

it('login with several apps lands on the workspace app list', async () => {
  me.apps = [{ id: 100, name: 'Demo', home_page: 3 }, { id: 200, name: 'Stock', home_page: 1 }]
  renderAt('/w/demo/login')
  await signIn()
  await waitFor(() => expect(loc()).toBe('/w/demo'))
  expect((await screen.findByRole('link', { name: 'Stock' })).getAttribute('href')).toBe('/w/demo/app/200/page/1')
})

it('login follows a safe next', async () => {
  renderAt('/w/demo/login?next=%2Fw%2Fdemo%2Fapp%2F100%2Fpage%2F2')
  await signIn()
  await waitFor(() => expect(loc()).toBe('/w/demo/app/100/page/2'))
})

it('login clears the query cache of the previous user', async () => {
  const qc = new QueryClient()
  qc.setQueryData(['region', 'demo', '100', '2', 'orders', {}], { rows: ['old user'] })
  renderAt('/w/demo/login', qc)
  await signIn()
  await waitFor(() => expect(loc()).toBe('/w/demo/app/100/page/3'))
  expect(qc.getQueryData(['region', 'demo', '100', '2', 'orders', {}])).toBeUndefined()
})

it('logout clears the query cache', async () => {
  const qc = renderAt('/w/demo/app/100/page/3')
  await screen.findAllByText('Dashboard')
  await waitFor(() => expect(qc.getQueryData(['me', 'demo'])).toBeTruthy())
  fireEvent.click(screen.getByRole('button', { name: 'Log out' }))
  await waitFor(() => expect(loc()).toBe('/w/demo/login'))
  expect(qc.getQueryData(['me', 'demo'])).toBeUndefined()
  expect(qc.getQueryCache().findAll({ queryKey: ['page'] })).toEqual([])
})

describe('safeNext', () => {
  it('follows same-origin absolute paths only', () => {
    expect(safeNext('/w/demo/app/1/page/2?x=1', '/f')).toBe('/w/demo/app/1/page/2?x=1')
    for (const bad of [null, '', 'https://evil.example', '//evil.example', '/\\evil.example', 'javascript:alert(1)', 'w/demo']) {
      expect(safeNext(bad, '/f')).toBe('/f')
    }
  })
})

it('the menu toggle hides and shows the navigation, and remembers it', async () => {
  localStorage.removeItem('apx.nav.open')
  renderAt('/w/demo/app/100/page/3')
  const toggle = await screen.findByTestId('nav-toggle')
  expect(toggle.getAttribute('aria-label')).toBe('Hide menu')
  fireEvent.click(toggle)
  await waitFor(() => expect(screen.getByTestId('nav-toggle').getAttribute('aria-label')).toBe('Show menu'))
  expect(localStorage.getItem('apx.nav.open')).toBe('false')
  fireEvent.click(screen.getByTestId('nav-toggle'))
  await waitFor(() => expect(localStorage.getItem('apx.nav.open')).toBe('true'))
})
