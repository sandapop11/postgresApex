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
    expect(dropAction(act({ from: 'canvas', kind: 'item', id: 'A' }), onItem)).toEqual({ type: 'move', kind: 'item', id: 'A', regionId: 'form', index: 2, position: '' })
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

describe('slots', () => {
  const slotted: Page = {
    no: 1,
    regions: [{ static_id: 'rep', seq: 10, type: 'report' }, { static_id: 'plain', seq: 20, type: 'static' }],
    items: [{ name: 'Q', seq: 10, type: 'text', region_static_id: 'rep', position: 'top_left' }],
    buttons: [
      { static_id: 'ADD', seq: 10, region_static_id: 'rep', label: 'Add', position: 'top_right' },
      { static_id: 'NEXT', seq: 20, region_static_id: 'rep', label: 'Next', position: 'bottom_right' },
      { static_id: 'OK', seq: 30, region_static_id: 'rep', label: 'OK' },
    ],
  }
  const show = (selected: { kind: 'region'; id: string } | null = null) => render(
    <MantineProvider>
      <DndContext><Canvas page={slotted} selected={selected} dispatch={vi.fn()} /></DndContext>
    </MantineProvider>,
  )

  it('shows positioned items and buttons in their slot cells, the rest in the body', () => {
    show()
    expect(screen.getByTestId('slot-top_left-rep').contains(screen.getByTestId('item-Q'))).toBe(true)
    expect(screen.getByTestId('slot-top_right-rep').contains(screen.getByTestId('button-ADD'))).toBe(true)
    expect(screen.getByTestId('slot-bottom_right-rep').contains(screen.getByTestId('button-NEXT'))).toBe(true)
    expect(screen.getByTestId('buttons-rep').contains(screen.getByTestId('button-OK'))).toBe(true)
    expect(screen.getByTestId('slot-top_center-rep').textContent).toBe('Top center') // empty cell shows its name
    // A region with nothing slotted hides its bars until selected.
    expect(screen.queryByTestId('slots-top-plain')).toBeNull()
  })

  it('a selected region shows all six slot placeholders', () => {
    show({ kind: 'region', id: 'plain' })
    for (const p of ['top_left', 'top_center', 'top_right', 'bottom_left', 'bottom_center', 'bottom_right']) {
      expect(screen.getByTestId(`slot-${p}-plain`)).toBeTruthy()
    }
  })

  it('a drop on a slot or a slotted component takes its position; on the region body clears it', () => {
    const onSlot = act({ regionId: 'rep', position: 'bottom_center' })
    expect(dropAction(act({ from: 'palette', kind: 'button', type: 'redirect' }), onSlot))
      .toEqual({ type: 'add', kind: 'button', componentType: 'redirect', regionId: 'rep', index: undefined, position: 'bottom_center' })
    expect(dropAction(act({ from: 'canvas', kind: 'item', id: 'Q' }), act({ regionId: 'rep', index: 0, kind: 'item', position: 'top_right' })))
      .toEqual({ type: 'move', kind: 'item', id: 'Q', regionId: 'rep', index: 0, position: 'top_right' })
    expect(dropAction(act({ from: 'canvas', kind: 'button', id: 'ADD' }), act({ regionId: 'rep' })))
      .toEqual({ type: 'move', kind: 'button', id: 'ADD', regionId: 'rep', index: 9999, position: '' })
    expect(dropAction(act({ from: 'canvas', kind: 'region', id: 'plain' }), onSlot))
      .toEqual({ type: 'move', kind: 'region', id: 'plain', regionId: 'rep', index: 9999 })
  })
})
