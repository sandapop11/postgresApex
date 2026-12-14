import { useState } from 'react'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { ModalsProvider } from '@mantine/modals'
import { BrowserRouter, Link, MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, expect, it, vi } from 'vitest'
import type { NavEntry } from '../api/types'
import { LEAVE_MESSAGE, LeaveGuardTracker, installLeaveGuard, useUnsavedGuard } from './leaveGuard'
import { Nav } from './Nav'
import { AppShell } from './AppShell'

const future = { v7_startTransition: true, v7_relativeSplatPath: true }
const Where = () => { const l = useLocation(); return <div data-testid="loc">{l.pathname}</div> }
const loc = () => screen.getByTestId('loc').textContent

/** An editor with unsaved changes until "Make dirty" / "Make clean". */
function Editor() {
  const [dirty, setDirty] = useState(false)
  useUnsavedGuard(dirty)
  return (
    <>
      <button onClick={() => setDirty(true)}>Make dirty</button>
      <button onClick={() => setDirty(false)}>Make clean</button>
    </>
  )
}
const wrap = (el: React.ReactNode) => render(<MantineProvider><ModalsProvider>{el}</ModalsProvider></MantineProvider>)

it('a nav link asks before leaving unsaved changes, and goes only on OK', async () => {
  const entries: NavEntry[] = [{ static_id: 'two', label: 'Two', target: { page: 2 } }]
  wrap(
    <MemoryRouter future={future} initialEntries={['/w/b/app/9/page/1']}>
      <Where />
      <Nav ws="b" app="9" entries={entries} activePath="" />
      <Editor />
    </MemoryRouter>,
  )
  fireEvent.click(screen.getByText('Make dirty'))
  fireEvent.click(screen.getByText('Two'))
  expect(await screen.findByText(LEAVE_MESSAGE)).toBeTruthy()
  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  await waitFor(() => expect(screen.queryByText(LEAVE_MESSAGE)).toBeNull())
  expect(loc()).toBe('/w/b/app/9/page/1')

  fireEvent.click(screen.getByText('Two'))
  fireEvent.click(await screen.findByRole('button', { name: 'OK' }))
  await waitFor(() => expect(loc()).toBe('/w/b/app/9/page/2'))
  await waitFor(() => expect(screen.queryByText(LEAVE_MESSAGE)).toBeNull())

  // Clean: no question.
  fireEvent.click(screen.getByText('Make clean'))
  fireEvent.click(screen.getByText('Two'))
  expect(screen.queryByText(LEAVE_MESSAGE)).toBeNull()
})

it('browser Back to another route is undone until the user confirms', async () => {
  installLeaveGuard()
  window.history.replaceState(null, '', '/a')
  wrap(
    <BrowserRouter future={future}>
      <LeaveGuardTracker />
      <Where />
      <Link to="/b">to b</Link>
      <Routes>
        <Route path="/a" element={<p>page a</p>} />
        <Route path="/b" element={<Editor />} />
      </Routes>
    </BrowserRouter>,
  )
  fireEvent.click(screen.getByText('to b'))
  await waitFor(() => expect(loc()).toBe('/b'))
  fireEvent.click(screen.getByText('Make dirty'))

  window.history.back()
  expect(await screen.findByText(LEAVE_MESSAGE)).toBeTruthy()
  expect(loc()).toBe('/b')
  await waitFor(() => expect(window.location.pathname).toBe('/b')) // address bar put back
  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  await waitFor(() => expect(screen.queryByText(LEAVE_MESSAGE)).toBeNull())
  expect(loc()).toBe('/b')

  window.history.back()
  fireEvent.click(await screen.findByRole('button', { name: 'OK' }))
  await waitFor(() => expect(loc()).toBe('/a'))
  expect(window.location.pathname).toBe('/a')
  expect(screen.getByText('page a')).toBeTruthy()
})

afterEach(() => { vi.unstubAllGlobals() })

it('logout asks before discarding unsaved changes', async () => {
  const fetchMock = vi.fn(async (url: string) => new Response(JSON.stringify(url.endsWith('/nav') ? [] : url.endsWith('/assets') ? { css_files: [], js_files: [], css: '', js: '', files: { app: '', workspace: '' } } : { username: 'sam' }),
    { status: 200, headers: { 'Content-Type': 'application/json' } }))
  vi.stubGlobal('fetch', fetchMock)
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  wrap(
    <QueryClientProvider client={qc}>
      <MemoryRouter future={future} initialEntries={['/w/b/app/9/page/1']}>
        <Where />
        <Routes>
          <Route path="/w/:ws/app/:app" element={<AppShell />}>
            <Route path="page/:page" element={<Editor />} />
          </Route>
          <Route path="/w/:ws/login" element={<p>login</p>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
  fireEvent.click(await screen.findByText('Make dirty'))
  fireEvent.click(screen.getByRole('button', { name: 'Log out' }))
  fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }))
  await waitFor(() => expect(screen.queryByText(LEAVE_MESSAGE)).toBeNull())
  expect(fetchMock.mock.calls.some(([u]) => u.endsWith('/logout'))).toBe(false)
  expect(loc()).toBe('/w/b/app/9/page/1')

  fireEvent.click(screen.getByRole('button', { name: 'Log out' }))
  fireEvent.click(await screen.findByRole('button', { name: 'OK' }))
  await waitFor(() => expect(loc()).toBe('/w/b/login'))
  expect(fetchMock.mock.calls.some(([u]) => u.endsWith('/logout'))).toBe(true)
})
