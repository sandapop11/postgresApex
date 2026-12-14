import { useReducer } from 'react'
import { fireEvent, render, screen } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { beforeEach, expect, it, vi } from 'vitest'
import { builderApi } from '../api'
import { designerReducer, initialDesigner, type DesignerAction, type DesignerState } from '../state/designer'
import type { BuilderApp, Page } from '../types'
import { PropertyPanel } from './PropertyPanel'

vi.mock('../api', () => ({
  builderApi: { tables: vi.fn(async () => []), columns: vi.fn(async () => []), validateSql: vi.fn() },
}))
void builderApi
// CodeMirror needs layout APIs jsdom lacks; a textarea stands in for it.
vi.mock('./CodeField', () => ({
  CodeField: ({ value, onChange, onBlur, label }: { value: string; onChange(v: string): void; onBlur?(): void; label?: string }) =>
    <textarea aria-label={label} value={value} onChange={(e) => onChange(e.currentTarget.value)} onBlur={onBlur} />,
}))

const app = { lovs: { COLORS: { type: 'static' } }, auth_keys: ['admin'], pages: [{ no: 1, alias: 'home', title: 'Home' }] } as unknown as BuilderApp
const page: Page = {
  no: 1,
  regions: [{ static_id: 'form', type: 'form', settings: { columns: 2, custom_key: 'keep me' } }],
  items: [{ name: 'P1_NAME', type: 'text', region_static_id: 'form', settings: { odd: 1 } }],
}
const state = (sel: DesignerState['selected']): DesignerState => ({ ...initialDesigner(page, 'h'), selected: sel })
const wrap = (el: React.ReactNode) => render(<MantineProvider>{el}</MantineProvider>)

beforeEach(() => vi.clearAllMocks())

it('PropertyPanel edits col_span and new_row of an item', () => {
  const dispatch = vi.fn()
  wrap(<PropertyPanel state={state({ kind: 'item', id: 'P1_NAME' })} dispatch={dispatch} app={app} />)
  const sel = Object.fromEntries([['kind', 'item'], ['id', 'P1_NAME']])
  fireEvent.change(screen.getByLabelText('Column span'), { target: { value: '4' } })
  expect(dispatch).toHaveBeenLastCalledWith({ type: 'update', sel, patch: { col_span: 4 } })
  fireEvent.click(screen.getByLabelText('New row'))
  expect(dispatch).toHaveBeenLastCalledWith({ type: 'update', sel, patch: { new_row: true } })
})

function Harness({ sel, probe }: { sel: DesignerState['selected']; probe: (s: DesignerState) => void }) {
  const [s, d] = useReducer(designerReducer, state(sel))
  probe(s)
  return <PropertyPanel state={s} dispatch={d as (a: DesignerAction) => void} app={app} />
}

it('unknown settings keys are preserved on update', () => {
  let latest!: DesignerState
  wrap(<Harness sel={{ kind: 'region', id: 'form' }} probe={(s) => { latest = s }} />)
  expect(screen.getByText('Other settings')).toBeTruthy()
  expect(screen.getByText(/custom_key/)).toBeTruthy()
  const cols = screen.getByLabelText('Item columns')
  fireEvent.change(cols, { target: { value: '3' } })
  fireEvent.blur(cols)
  expect(latest.page.regions![0].settings).toEqual({ columns: 3, custom_key: 'keep me' })
  expect(latest.past).toHaveLength(1)
})

it('does not dispatch on typing, only on blur, and ignores invalid JSON', () => {
  const dispatch = vi.fn()
  wrap(<PropertyPanel state={state({ kind: 'region', id: 'form' })} dispatch={dispatch} app={app} />)
  const title = screen.getByLabelText('Title')
  fireEvent.change(title, { target: { value: 'Hello' } })
  expect(dispatch).not.toHaveBeenCalled()
  fireEvent.blur(title)
  expect(dispatch).toHaveBeenCalledWith(expect.objectContaining({ patch: { title: 'Hello' } }))
  dispatch.mockClear()
  const json = screen.getByLabelText('Columns (JSON)')
  fireEvent.change(json, { target: { value: '[{' } })
  fireEvent.blur(json)
  expect(dispatch).not.toHaveBeenCalled()
  expect(screen.getByText(/Invalid JSON/)).toBeTruthy()
})

it('edits DA actions as a typed list: type, settings, branch, add, reorder, remove; unknown settings are kept', () => {
  const daPage: Page = {
    ...page,
    regions: [...page.regions!, { static_id: 'grid', type: 'report' }],
    dynamic_actions: [{
      static_id: 'd1', seq: 10, event: 'change', selector: { type: 'item', name: 'P1_NAME' },
      actions: [{ seq: 10, action: 'refresh', settings: { regions: ['grid'], custom: 1 } }],
    }],
  }
  let latest!: DesignerState
  function DaHarness() {
    const [s, d] = useReducer(designerReducer, { ...initialDesigner(daPage, 'h'), selected: { kind: 'da', id: 'd1' } })
    latest = s
    return <PropertyPanel state={s} dispatch={d as (a: DesignerAction) => void} app={app} />
  }
  wrap(<DaHarness />)
  const actions = () => latest.page.dynamic_actions![0].actions!

  expect(screen.getAllByLabelText('Regions').length).toBeGreaterThan(0) // refresh reads settings.regions
  expect((screen.getByLabelText('Other settings (JSON)') as HTMLTextAreaElement).value).toContain('"custom": 1')

  fireEvent.change(screen.getByLabelText('Action 1'), { target: { value: 'notify' } })
  expect(actions()[0]).toEqual({ seq: 10, action: 'notify', settings: { regions: ['grid'], custom: 1 } })
  const msg = screen.getByLabelText('Message')
  fireEvent.change(msg, { target: { value: 'Saved' } })
  fireEvent.blur(msg)
  expect(actions()[0].settings).toEqual({ regions: ['grid'], custom: 1, message: 'Saved' })
  fireEvent.change(screen.getByLabelText('Branch'), { target: { value: 'false' } })
  expect(actions()[0].branch).toBe('false')

  fireEvent.click(screen.getByRole('button', { name: 'Add action' }))
  expect(actions()).toHaveLength(2)
  expect(actions()[1]).toEqual({ seq: 20, action: 'show' })
  fireEvent.change(screen.getByLabelText('Action 2'), { target: { value: 'set_value' } })
  expect(screen.getByLabelText(/^Value/)).toBeTruthy()
  fireEvent.change(screen.getByLabelText('Source'), { target: { value: 'process' } })
  expect(screen.queryByLabelText(/^Value/)).toBeNull() // source process: process fields instead
  expect(screen.getByLabelText('Process (ajax)')).toBeTruthy()

  fireEvent.click(screen.getByRole('button', { name: 'Move action 2 up' }))
  expect(actions().map((a) => [a.seq, a.action])).toEqual([[10, 'set_value'], [20, 'notify']])
  fireEvent.click(screen.getByRole('button', { name: 'Remove action 1' }))
  expect(actions().map((a) => a.action)).toEqual(['notify'])
  expect(latest.page.dynamic_actions![0].selector).toEqual({ type: 'item', name: 'P1_NAME' })
})

it('page selection shows the file lists and code fields; js_onload edits the page draft', () => {
  let latest!: DesignerState
  wrap(<Harness sel={{ kind: 'page', id: '' }} probe={(s) => { latest = s }} />)
  for (const l of ['CSS files', 'JavaScript files', 'Inline CSS', 'JavaScript: function and global variable declarations', 'JavaScript: execute when page loads']) {
    expect(screen.getByLabelText(l)).toBeTruthy()
  }
  const onload = screen.getByLabelText('JavaScript: execute when page loads')
  fireEvent.change(onload, { target: { value: 'console.log(1)' } })
  fireEvent.blur(onload)
  expect(latest.page.js_onload).toBe('console.log(1)')
})
