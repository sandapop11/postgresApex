import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PageView } from './PageView'
import '../regions'
import '../items'
import type { ClientPage } from '../api/types'

const page: ClientPage = {
  files: { app: '', workspace: '' },
  app_id: 1, page_no: 2, title: 'Orders', mode: 'normal', breadcrumb: [], regions: [], items: [],
  buttons: [
    { static_id: 'CALC', seq: 1, label: 'Calculate', action: 'da' },
    { static_id: 'GO', seq: 2, label: 'Go', action: 'redirect', target: { page: 3 } },
  ],
  dynamic_actions: [{
    static_id: 'calc', seq: 1, event: 'click', selector: { type: 'button', name: 'CALC' },
    actions: [{ seq: 1, branch: 'true', action: 'server_process', settings: { process: 'calc' } }],
  }],
  values: {},
}
const target: ClientPage = { ...page, page_no: 3, title: 'Target', buttons: [], dynamic_actions: [] }

const json = (b: unknown) => new Response(JSON.stringify(b), { status: 200, headers: { 'Content-Type': 'application/json' } })
const fetchMock = vi.fn()
let release: () => void
let gate: Promise<void>
beforeEach(() => {
  gate = new Promise<void>((r) => { release = r })
  fetchMock.mockImplementation(async (url: string) => {
    if (url.endsWith('/process/calc')) { await gate; return json({ ok: true, items: {} }) }
    if (url.includes('/page/3')) { await gate; return json(target) }
    return json(page)
  })
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => { fetchMock.mockReset(); vi.unstubAllGlobals() })

function renderPage() {
  render(
    <MantineProvider>
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={['/w/demo/app/1/page/2']}>
          <Routes><Route path="/w/:ws/app/:app/page/:page" element={<PageView />} /></Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </MantineProvider>,
  )
}
const calls = (suffix: string) => fetchMock.mock.calls.filter(([u]) => String(u).includes(suffix)).length

it('a da button is disabled while its dynamic actions run; a double click runs them once', async () => {
  renderPage()
  const b = await screen.findByRole('button', { name: 'Calculate' })
  fireEvent.click(b)
  fireEvent.click(b)
  await waitFor(() => expect((b as HTMLButtonElement).disabled).toBe(true))
  fireEvent.click(b)
  expect(calls('/process/calc')).toBe(1)
  release()
  await waitFor(() => expect((b as HTMLButtonElement).disabled).toBe(false))
  expect(calls('/process/calc')).toBe(1)
})

it('a redirect button is disabled while it navigates; a double click fetches the target once', async () => {
  renderPage()
  const b = await screen.findByRole('button', { name: 'Go' })
  fireEvent.click(b)
  fireEvent.click(b)
  await waitFor(() => expect((b as HTMLButtonElement).disabled).toBe(true))
  expect(calls('/page/3')).toBe(1)
  release()
  expect((await screen.findAllByText('Target')).length).toBeGreaterThan(0)
})
