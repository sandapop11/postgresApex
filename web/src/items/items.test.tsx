import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PageView, usePage } from '../render/PageView'
import { registerItem } from '../render/registry'
import '../regions'
import '../items'
import { adToBs } from '../format/nepali'
import type { ClientItem, ClientPage } from '../api/types'

const item = (name: string, type: string, extra: Partial<ClientItem> = {}): ClientItem => (
  { name, seq: 1, region_static_id: 'f', type, label: name, settings: {}, ...extra })

let items: ClientItem[] = []
let values: Record<string, string> = {}
let formSettings: Record<string, unknown> = {}
let override: ((url: string, init?: RequestInit) => Response | undefined) | null = null

// Test-only item: a button that submits the page so field errors flow through the store.
registerItem('test_submit', () => { const { submit } = usePage(); return <button onClick={() => void submit('go')}>go</button> })
const lovCalls: { item: string; body: { items: Record<string, string> } }[] = []

const pageJson = (): ClientPage => ({
  files: { app: '', workspace: '' },
  app_id: 1, page_no: 2, title: 'Form', mode: 'normal', breadcrumb: [],
  regions: [
    { static_id: 'f', seq: 1, type: 'form', title: 'Edit', col_span: 12, settings: formSettings },
    { static_id: 's', seq: 2, type: 'static', title: '', col_span: 12, settings: { template: 'N=[&P_N.] C=[&P_C.] S=[&P_S.] A=[&P_A.] F=[&P_F.] R=[&P_R.] M=[&P_M.] G=[&P_G.]' } },
  ],
  items, buttons: [], dynamic_actions: [], values,
})

const json = (b: unknown) => new Response(JSON.stringify(b), { status: 200, headers: { 'Content-Type': 'application/json' } })
const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
  const o = override?.(url, init)
  if (o) return o
  if (url.includes('/lov/')) {
    const body = JSON.parse(String(init?.body))
    lovCalls.push({ item: url.split('/lov/')[1], body })
    return json({ rows: [{ display: `Opt for ${body.items.P_A ?? ''}`, return: 'x' }], more: false })
  }
  return json(pageJson())
})
beforeEach(() => { lovCalls.length = 0; values = {}; formSettings = {}; override = null; vi.stubGlobal('fetch', fetchMock) })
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

it('parent_items names are matched case-insensitively (upper-cased)', async () => {
  values = { P_A: '5' }
  await show([
    item('P_A', 'text', { label: 'Parent' }),
    item('P_S', 'select', { label: 'Child', lov_name: 'KIDS', settings: { parent_items: 'p_a' } }),
  ])
  await waitFor(() => expect(lovCalls.length).toBe(1))
  expect(lovCalls[0].body.items).toEqual({ P_A: '5' })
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
  fireEvent.click(await screen.findByRole('button', { hidden: true, name: /^BS \d{4}-\d{2}-15$/ }))
  expect(input.value).toMatch(/^\d{4}-\d{2}-15$/)
  const ad = /A=\[(\d{4}-\d{2}-\d{2})\]/.exec(document.body.textContent ?? '')
  expect(ad).not.toBeNull()
  expect(adToBs(ad![1])).toBe(input.value)
})

const err = (status: number, error: string) => new Response(JSON.stringify({ error }), { status, headers: { 'Content-Type': 'application/json' } })

it('changing a parent item clears the child value', async () => {
  values = { P_S: 'x' }
  await show([
    item('P_A', 'text', { label: 'Parent' }),
    item('P_S', 'select', { label: 'Child', lov_name: 'KIDS', settings: { parent_items: ['P_A'] } }),
  ])
  await waitFor(() => expect(lovCalls.length).toBe(1))
  expect(screen.getByText(/S=\[x\]/)).toBeTruthy()
  fireEvent.change(screen.getByLabelText('Parent'), { target: { value: '7' } })
  await waitFor(() => expect(screen.getByText(/S=\[\]/)).toBeTruthy())
})

it('a failing LOV shows the server message instead of an empty list', async () => {
  override = (url) => (url.includes('/lov/') ? err(400, 'bad lov sql') : undefined)
  await show([item('P_S', 'select', { label: 'Child', lov_name: 'KIDS' })])
  expect((await screen.findByRole('alert')).textContent).toBe('bad lov sql')
})

it('popup_lov searches, pages and stores the return value', async () => {
  const calls: { search: string; offset: number }[] = []
  override = (url, init) => {
    if (!url.includes('/lov/')) return undefined
    const b = JSON.parse(String(init?.body))
    calls.push({ search: b.search, offset: b.offset })
    const rows = b.offset === 0 ? [{ display: 'Alpha', return: 'a1' }] : [{ display: 'Beta', return: 'b2' }]
    return json({ rows: b.search === 'zz' ? [] : rows, more: b.offset === 0 })
  }
  await show([item('P_S', 'popup_lov', { label: 'Pick' })])
  fireEvent.click(screen.getByLabelText('Pick'))
  expect(await screen.findByText('Alpha')).toBeTruthy()
  fireEvent.click(screen.getByRole('button', { name: 'Next' }))
  expect(await screen.findByText('Beta')).toBeTruthy()
  expect(calls.at(-1)).toEqual({ search: '', offset: 20 })
  fireEvent.change(screen.getByLabelText('Search'), { target: { value: 'zz' } })
  expect(await screen.findByText('No matches')).toBeTruthy()
  expect(calls.at(-1)).toEqual({ search: 'zz', offset: 0 })
  fireEvent.change(screen.getByLabelText('Search'), { target: { value: '' } })
  fireEvent.click(await screen.findByText('Alpha'))
  await waitFor(() => expect(screen.getByText(/S=\[a1\]/)).toBeTruthy())
})

it('popup_lov shows a LOV error in the list', async () => {
  override = (url) => (url.includes('/lov/') ? err(500, 'lov exploded') : undefined)
  await show([item('P_S', 'popup_lov', { label: 'Pick' })])
  fireEvent.click(screen.getByLabelText('Pick'))
  expect((await screen.findByRole('alert')).textContent).toBe('lov exploded')
})

const upload = (name: string) => {
  const input = document.querySelector('input[type=file]') as HTMLInputElement
  expect(input).toBeTruthy()
  fireEvent.change(input, { target: { files: [new File(['x'], name, { type: 'text/plain' })] } })
}

it('file: stores the uploaded id, shows the name, and clears', async () => {
  override = (url) => (url.endsWith('/files') ? json({ id: 'f-123' }) : undefined)
  await show([item('P_F', 'file', { label: 'Doc' })])
  upload('a.txt')
  expect(await screen.findByText('Uploaded: a.txt')).toBeTruthy()
  expect(screen.getByText(/F=\[f-123\]/)).toBeTruthy()
  fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
  await waitFor(() => expect(screen.getByText(/F=\[\]/)).toBeTruthy())
})

it('file: a failed upload shows the error and stores nothing', async () => {
  override = (url) => (url.endsWith('/files') ? err(413, 'too big') : undefined)
  await show([item('P_F', 'file', { label: 'Doc' })])
  upload('a.txt')
  expect((await screen.findByRole('alert')).textContent).toBe('too big')
  expect(screen.getByText(/F=\[\]/)).toBeTruthy()
})

const abc = [{ display: 'A', return: 'a' }, { display: 'B', return: 'b' }]

it('radio stores the return value', async () => {
  await show([item('P_R', 'radio', { label: 'Pick', lov: abc })])
  fireEvent.click(screen.getByLabelText('B'))
  expect(screen.getByText(/R=\[b\]/)).toBeTruthy()
})

it('checkbox_group round-trips colon-separated values', async () => {
  values = { P_G: 'a:b' }
  await show([item('P_G', 'checkbox_group', { label: 'Many', lov: abc })])
  expect((screen.getByLabelText('A') as HTMLInputElement).checked).toBe(true)
  expect((screen.getByLabelText('B') as HTMLInputElement).checked).toBe(true)
  fireEvent.click(screen.getByLabelText('A'))
  expect(screen.getByText(/G=\[b\]/)).toBeTruthy()
  fireEvent.click(screen.getByLabelText('A'))
  expect(screen.getByText(/G=\[b:a\]/)).toBeTruthy()
})

it('multi_select reads and writes colon-separated values', async () => {
  values = { P_M: 'a:b' }
  await show([item('P_M', 'multi_select', { label: 'Multi', lov: abc })])
  expect(Array.from(document.querySelectorAll('.mantine-MultiSelect-pill')).map((e) => e.textContent)).toEqual(['A', 'B'])
  const rm = document.querySelectorAll('.mantine-MultiSelect-pill button')
  fireEvent.click(rm[0])
  expect(screen.getByText(/M=\[b\]/)).toBeTruthy()
})

it('field errors from the store render under the item', async () => {
  override = (url) => (url.endsWith('/submit')
    ? json({ ok: false, errors: [{ item: 'p_a', message: 'Must not be empty' }], items: {} }) : undefined)
  await show([item('P_A', 'text', { label: 'Name', required: true }), item('P_B', 'test_submit', { label: 'x' })])
  fireEvent.click(screen.getByRole('button', { name: 'go' }))
  expect(await screen.findByText('Must not be empty')).toBeTruthy()
})

it('settings.columns overrides the default 2-column grid', async () => {
  formSettings = { columns: 3 }
  await show([item('P_A', 'text', { label: 'Name' })])
  expect(document.body.innerHTML).toContain('--col-flex-basis:33.33')
})
