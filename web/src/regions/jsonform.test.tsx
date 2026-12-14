import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PageView } from '../render/PageView'
import '.'
import '../items'
import type { ClientPage } from '../api/types'


const page: ClientPage = {
  files: { app: '', workspace: '' },
  app_id: 1, page_no: 5, title: 'Status', mode: 'normal', breadcrumb: [],
  regions: [
    { static_id: 'jf', seq: 1, type: 'json_form', title: 'Stone', col_span: 12, settings: { item: 'P5_DATA' } },
    { static_id: 'out', seq: 2, type: 'static', title: '', col_span: 12, settings: { template: 'DATA=[&P5_DATA.]' } },
  ],
  items: [],
  buttons: [{ static_id: 'go', seq: 1, label: 'Save', action: 'submit' }], dynamic_actions: [], values: { P5_DATA: '' },
}
const schema = {
  type: 'object', required: ['name'],
  properties: { name: { type: 'string', title: 'Name' }, note: { type: 'string', title: 'Note' } },
}

const json = (b: unknown) => new Response(JSON.stringify(b), { status: 200, headers: { 'Content-Type': 'application/json' } })
const fetchMock = vi.fn()
beforeEach(() => {
  fetchMock.mockImplementation(async (url: string) => {
    if (url.endsWith('/region/jf/schema')) return json({ schema, ui_schema: {} })
    if (url.endsWith('/submit')) return json({ ok: true, items: {} })
    return json(page)
  })
  vi.stubGlobal('fetch', fetchMock)
})
afterEach(() => { fetchMock.mockReset(); vi.unstubAllGlobals() })

function show() {
  render(
    <MantineProvider>
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={['/w/demo/app/1/page/5']}>
          <Routes><Route path="/w/:ws/app/:app/page/:page" element={<PageView />} /></Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </MantineProvider>,
  )
}
const submits = () => fetchMock.mock.calls.filter(([u]) => String(u).endsWith('/submit'))

it('editing a field writes the document JSON to the bound item', async () => {
  show()
  fireEvent.change(await screen.findByLabelText(/Name/), { target: { value: 'Ruby' } })
  await waitFor(() => expect(screen.getByText('DATA=[{"name":"Ruby"}]')).toBeTruthy())
})

it('a missing required field blocks submit; filling it lets submit through', async () => {
  show()
  const name = await screen.findByLabelText(/Name/)
  fireEvent.click(screen.getByRole('button', { name: 'Save' }))
  expect((await screen.findAllByText(/required/i)).length).toBeGreaterThan(0)
  expect(submits().length).toBe(0)
  fireEvent.change(name, { target: { value: 'Ruby' } })
  await waitFor(() => expect(screen.getByText('DATA=[{"name":"Ruby"}]')).toBeTruthy())
  fireEvent.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() => expect(submits().length).toBe(1))
  expect(JSON.parse(submits()[0][1].body as string).items.P5_DATA).toBe('{"name":"Ruby"}')
})

const withOther: ClientPage = {
  ...page,
  regions: [...page.regions, { static_id: 'side', seq: 3, type: 'static', title: '', col_span: 12, settings: {} }],
  items: [{ name: 'P5_OTHER', seq: 1, region_static_id: 'side', type: 'text', label: 'Other', settings: {} }],
  buttons: [...page.buttons, { static_id: 'RELOAD', seq: 2, label: 'Reload', action: 'da' }],
  dynamic_actions: [{
    static_id: 'reload', seq: 1, event: 'click', selector: { type: 'button', name: 'RELOAD' },
    actions: [{ seq: 1, branch: 'true', action: 'refresh', settings: { regions: ['jf'] } }],
  }],
  values: { P5_DATA: '', P5_OTHER: '' },
}
const schemaCalls = () => fetchMock.mock.calls.filter(([u]) => String(u).endsWith('/region/jf/schema'))

it('typing in another item neither refetches nor remounts the form; refreshRegion refetches with current values', async () => {
  let release: () => void = () => {}
  fetchMock.mockImplementation(async (url: string) => {
    if (url.endsWith('/region/jf/schema')) {
      if (schemaCalls().length > 1) await new Promise<void>((r) => { release = r })
      return json({ schema, ui_schema: {} })
    }
    return json(withOther)
  })
  show()
  const name = await screen.findByLabelText(/Name/)
  fireEvent.change(screen.getByLabelText('Other'), { target: { value: 'x' } })
  fireEvent.change(screen.getByLabelText('Other'), { target: { value: 'xy' } })
  await new Promise((r) => setTimeout(r, 50))
  expect(schemaCalls().length).toBe(1)
  expect(screen.getByLabelText(/Name/)).toBe(name)

  fireEvent.click(screen.getByRole('button', { name: 'Reload' }))
  await waitFor(() => expect(schemaCalls().length).toBe(2))
  expect(JSON.parse(schemaCalls()[1][1].body as string).items).toMatchObject({ P5_OTHER: 'xy' })
  expect(screen.getByLabelText(/Name/)).toBe(name) // still mounted while refetching
  release()
  await waitFor(() => expect((screen.getByRole('button', { name: 'Reload' }) as HTMLButtonElement).disabled).toBe(false))
  expect(screen.getByLabelText(/Name/)).toBe(name)
})
