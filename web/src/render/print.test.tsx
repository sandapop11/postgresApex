import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { Notifications } from '@mantine/notifications'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PageView } from './PageView'
import { printUrl } from './print'
import '../regions'
import type { ClientPage } from '../api/types'

const page: ClientPage = {
  files: { app: '', workspace: '' },
  app_id: 1, page_no: 5, title: 'P', mode: 'normal', breadcrumb: [], regions: [],
  items: [], buttons: [
    { static_id: 'OK', seq: 1, label: 'Print', action: 'redirect', target: { url: 'print:slip?P5_ID=&P5_ID.&n=&P5_N.' } },
    { static_id: 'BAD', seq: 2, label: 'Bad', action: 'redirect', target: { url: 'print:../x?a=1' } },
  ],
  dynamic_actions: [], values: { P5_ID: '7', P5_N: 'a b&c=1#' },
}
const fetchMock = vi.fn()
const open = vi.fn()
beforeEach(() => {
  fetchMock.mockImplementation(async () => new Response(JSON.stringify(page), { status: 200, headers: { 'Content-Type': 'application/json' } }))
  vi.stubGlobal('fetch', fetchMock)
  vi.stubGlobal('open', open)
})
afterEach(() => { fetchMock.mockReset(); open.mockReset(); vi.unstubAllGlobals() })

function show() {
  render(
    <MantineProvider>
      <Notifications />
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={['/w/demo/app/1/page/5']}>
          <Routes><Route path="/w/:ws/app/:app/page/:page" element={<PageView />} /></Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </MantineProvider>,
  )
}

it('print: button opens the print URL in a new tab with URL-encoded item values', async () => {
  show()
  fireEvent.click(await screen.findByRole('button', { name: 'Print' }))
  await waitFor(() => expect(open).toHaveBeenCalled())
  expect(open).toHaveBeenCalledWith('/api/w/demo/app/1/print/slip?P5_ID=7&n=a%20b%26c%3D1%23', '_blank', 'noopener')
})

it('an invalid template name opens nothing and shows an error', async () => {
  show()
  fireEvent.click(await screen.findByRole('button', { name: 'Bad' }))
  expect(await screen.findByText(/Invalid print template name/)).toBeTruthy()
  expect(open).not.toHaveBeenCalled()
})

it('printUrl encodes row columns too', () => {
  expect(printUrl('w', '1', 'print:t?id=#ID#&x=#NOPE#', {}, { id: 'a/b' }).href).toBe('/api/w/w/app/1/print/t?id=a%2Fb&x=#NOPE#')
})
