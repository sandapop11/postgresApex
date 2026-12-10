import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PageView } from '../render/PageView'
import '../regions'
import '../items'
import { adToBs } from '../format/nepali'
import type { ClientItem, ClientPage } from '../api/types'

const item = (name: string, type: string, extra: Partial<ClientItem> = {}): ClientItem => (
  { name, seq: 1, region_static_id: 'f', type, label: name, settings: {}, ...extra })

let items: ClientItem[] = []
const lovCalls: { item: string; body: { items: Record<string, string> } }[] = []

const pageJson = (): ClientPage => ({
  app_id: 1, page_no: 2, title: 'Form', mode: 'normal', breadcrumb: [],
  regions: [
    { static_id: 'f', seq: 1, type: 'form', title: 'Edit', col_span: 12, settings: {} },
    { static_id: 's', seq: 2, type: 'static', title: '', col_span: 12, settings: { template: 'N=[&P_N.] C=[&P_C.] S=[&P_S.] A=[&P_A.]' } },
  ],
  items, buttons: [], dynamic_actions: [], values: {},
})

const json = (b: unknown) => new Response(JSON.stringify(b), { status: 200, headers: { 'Content-Type': 'application/json' } })
const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
  if (url.includes('/lov/')) {
    const body = JSON.parse(String(init?.body))
    lovCalls.push({ item: url.split('/lov/')[1], body })
    return json({ rows: [{ display: `Opt for ${body.items.P_A ?? ''}`, return: 'x' }], more: false })
  }
  return json(pageJson())
})
beforeEach(() => { lovCalls.length = 0; vi.stubGlobal('fetch', fetchMock) })
afterEach(() => { fetchMock.mockClear(); vi.unstubAllGlobals() })

async function show(list: ClientItem[]) {
  items = list
  render(
    <MantineProvider>
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }} initialEntries={['/w/demo/app/1/page/2']}>
          <Routes><Route path="/w/:ws/app/:app/page/:page" element={<PageView />} /></Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </MantineProvider>,
  )
  await screen.findByText('Edit')
}

it('number: lakh grouping on blur, plain string in the store', async () => {
  await show([item('P_N', 'number', { label: 'Amount' })])
  const input = screen.getByLabelText('Amount') as HTMLInputElement
  fireEvent.focus(input)
  fireEvent.change(input, { target: { value: '1234567' } })
  fireEvent.blur(input)
  expect(input.value).toBe('12,34,567.00')
  expect(screen.getByText(/N=\[1234567\]/)).toBeTruthy()
})

it('checkbox stores Y / N', async () => {
  await show([item('P_C', 'checkbox', { label: 'Active' })])
  const box = screen.getByLabelText('Active')
  fireEvent.click(box)
  expect(screen.getByText(/C=\[Y\]/)).toBeTruthy()
  fireEvent.click(box)
  expect(screen.getByText(/C=\[N\]/)).toBeTruthy()
})

it('select re-requests its LOV when a parent item changes', async () => {
  await show([
    item('P_A', 'text', { label: 'Parent' }),
    item('P_S', 'select', { label: 'Child', lov_name: 'KIDS', settings: { parent_items: ['P_A'] } }),
  ])
  await waitFor(() => expect(lovCalls.length).toBe(1))
  expect(lovCalls[0].item).toBe('P_S')
  expect(lovCalls[0].body.items).toEqual({ P_A: '' })
  fireEvent.change(screen.getByLabelText('Parent'), { target: { value: '7' } })
  await waitFor(() => expect(lovCalls.length).toBe(2))
  expect(lovCalls[1].body.items).toEqual({ P_A: '7' })
})

it('select uses the static lov from the page without fetching', async () => {
  await show([item('P_S', 'select', { label: 'Pick', lov: [{ display: 'One', return: '1' }] })])
  expect(lovCalls.length).toBe(0)
  expect(screen.getByLabelText('Pick')).toBeTruthy()
})

it('unknown item types show an unsupported box', async () => {
  await show([item('P_X', 'rich_text', { label: 'Body' })])
  expect(screen.getByText(/Unsupported item type: rich_text/)).toBeTruthy()
})

it('date with calendar bs picks a BS day and stores AD', async () => {
  await show([item('P_A', 'date', { label: 'When', settings: { calendar: 'bs' } })])
  const input = screen.getByLabelText('When') as HTMLInputElement
  fireEvent.click(input)
  fireEvent.click(await screen.findByRole('button', { name: /next month/i }))
  fireEvent.click(screen.getByRole('button', { name: /^BS \d{4}-\d{2}-15$/ }))
  expect(input.value).toMatch(/^\d{4}-\d{2}-15$/)
  const ad = /A=\[(\d{4}-\d{2}-\d{2})\]/.exec(document.body.textContent ?? '')
  expect(ad).not.toBeNull()
  expect(adToBs(ad![1])).toBe(input.value)
})
