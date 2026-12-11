import { render, screen, fireEvent } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { DndContext } from '@dnd-kit/core'
import { describe, expect, it, vi } from 'vitest'
import type { Page } from '../types'
import { Canvas, dropAction } from './Canvas'

const page: Page = {
  no: 1,
  regions: [
    { static_id: 'form', seq: 10, type: 'form', settings: { columns: 2 } },
    { static_id: 'side', seq: 20, type: 'static', col_span: 4 },
  ],
  items: [
    { name: 'A', seq: 10, type: 'text', region_static_id: 'form' },
    { name: 'B', seq: 20, type: 'text', region_static_id: 'form' },
    { name: 'C', seq: 30, type: 'text', region_static_id: 'form', col_span: 4, new_row: true },
    { name: 'D', seq: 40, type: 'text', region_static_id: 'form', col_span: 4 },
  ],
  buttons: [{ static_id: 'GO', seq: 10, region_static_id: 'form', label: 'Go', action: 'submit' }],
}
const span = (id: string) => screen.getByTestId(id).getAttribute('data-span')

it('Canvas places items in rows by col_span and new_row', () => {
  const dispatch = vi.fn()
  render(
    <MantineProvider>
      <DndContext><Canvas page={page} selected={null} dispatch={dispatch} /></DndContext>
    </MantineProvider>,
  )
  expect(span('region-form')).toBe('12')
  expect(span('region-side')).toBe('4')
  expect(span('item-A')).toBe('6')
  expect(span('item-B')).toBe('6')
  expect(span('item-C')).toBe('4')
  expect(span('item-D')).toBe('4')
  // C starts a new row (explicit start column 1); D joins C's row
  expect(screen.getByTestId('item-C').style.gridColumn).toBe('1 / span 4')
  expect(screen.getByTestId('item-D').style.gridColumn).toBe('span 4')
  expect(screen.getByTestId('button-GO')).toBeTruthy()
  fireEvent.click(screen.getByTestId('item-A'))
  expect(dispatch).toHaveBeenCalledWith({ type: 'select', sel: { kind: 'item', id: 'A' } })
})

const act = (data: object) => ({ data: { current: data } }) as never
describe('dropAction', () => {
  it('uses the target index only for same-kind drops', () => {
    const onItem = act({ regionId: 'form', index: 2, kind: 'item' })
    expect(dropAction(act({ from: 'canvas', kind: 'item', id: 'A' }), onItem)).toEqual({ type: 'move', kind: 'item', id: 'A', regionId: 'form', index: 2 })
    expect(dropAction(act({ from: 'canvas', kind: 'region', id: 'r' }), onItem)).toEqual({ type: 'move', kind: 'region', id: 'r', regionId: 'form', index: 9999 })
    expect(dropAction(act({ from: 'canvas', kind: 'item', id: 'A' }), act({ regionId: 'form', index: 0, kind: 'button' })))
      .toMatchObject({ index: 9999 })
    expect(dropAction(act({ from: 'palette', kind: 'item', type: 'text' }), onItem))
      .toEqual({ type: 'add', kind: 'item', componentType: 'text', regionId: 'form', index: 2 })
    expect(dropAction(act({ from: 'palette', kind: 'button', type: 'submit' }), onItem))
      .toEqual({ type: 'add', kind: 'button', componentType: 'submit', regionId: 'form', index: undefined })
  })
  it('rejects items and buttons at the page root', () => {
    expect(dropAction(act({ from: 'palette', kind: 'item', type: 'text' }), act({ regionId: '' }))).toBeNull()
    expect(dropAction(act({ from: 'canvas', kind: 'button', id: 'GO' }), act({ regionId: '' }))).toBeNull()
  })
})
