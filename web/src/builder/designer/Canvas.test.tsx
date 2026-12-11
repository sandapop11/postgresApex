import { render, screen, fireEvent } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { DndContext } from '@dnd-kit/core'
import { expect, it, vi } from 'vitest'
import type { Page } from '../types'
import { Canvas } from './Canvas'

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
