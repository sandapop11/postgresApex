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
