import { render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { AppAssetsGate, resetAppAssetsGate } from './AppAssetsGate'
import { setReload } from '../render/pageScripts'
import { setAssetErrorHandler } from '../render/assets'

const files = { app: '/a/', workspace: '/w/' }
let assets: unknown
const fetchMock = vi.fn()
beforeEach(() => {
  document.head.innerHTML = ''
  resetAppAssetsGate(); setAssetErrorHandler(() => {})
  assets = { css_files: [], js_files: [], css: '', js: '', files }
  fetchMock.mockImplementation(async () => new Response(JSON.stringify(assets), { status: 200, headers: { 'Content-Type': 'application/json' } }))
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => { fetchMock.mockReset(); vi.unstubAllGlobals() })

const ui = (app: string) => (
  <MantineProvider>
    <QueryClientProvider client={qc}>
      <AppAssetsGate ws="demo" app={app}><div>child</div></AppAssetsGate>
    </QueryClientProvider>
  </MantineProvider>
)
let qc: QueryClient
beforeEach(() => { qc = new QueryClient({ defaultOptions: { queries: { retry: false } } }) })

it('children wait for app js', async () => {
  assets = { css_files: [], js_files: ['/app.js'], css: '', js: '', files }
  render(ui('100'))
  await waitFor(() => expect(document.head.querySelector('script')).toBeTruthy())
  expect(screen.queryByText('child')).toBeNull()
  document.head.querySelector('script')!.dispatchEvent(new Event('load'))
  expect(await screen.findByText('child')).toBeTruthy()
})

it('switching app reloads', async () => {
  const reload = vi.fn(); setReload(reload)
  const r = render(ui('100'))
  expect(await screen.findByText('child')).toBeTruthy()
  expect(reload).not.toHaveBeenCalled()
  r.rerender(ui('101'))
  await waitFor(() => expect(reload).toHaveBeenCalled())
})

it('changed assets reload', async () => {
  const reload = vi.fn(); setReload(reload)
  render(ui('100'))
  expect(await screen.findByText('child')).toBeTruthy()
  assets = { css_files: ['/new.css'], js_files: [], css: '', js: '', files }
  await qc.invalidateQueries({ queryKey: ['assets'] })
  await waitFor(() => expect(reload).toHaveBeenCalled())
})

it('assets error still renders children', async () => {
  const handler = vi.fn(); setAssetErrorHandler(handler)
  fetchMock.mockImplementation(async () => new Response('{"error":"no"}', { status: 403, headers: { 'Content-Type': 'application/json' } }))
  render(ui('100'))
  expect(await screen.findByText('child')).toBeTruthy()
  expect(handler).toHaveBeenCalled()
})
