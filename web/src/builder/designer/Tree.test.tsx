import { fireEvent, render, screen } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { expect, it, vi } from 'vitest'
import type { Page } from '../types'
import { Tree } from './Tree'

it('Tree lists page-level buttons (no region, or a missing one) so they can be selected', () => {
  const page: Page = {
    no: 6,
    regions: [{ static_id: 'main', seq: 10, type: 'report' }],
    buttons: [
      { static_id: 'IN_REGION', seq: 10, region_static_id: 'main', label: 'In region', action: 'submit' },
      { static_id: 'CREATE', seq: 20, label: 'Create', action: 'redirect' },
      { static_id: 'ORPHAN', seq: 30, region_static_id: 'gone', label: 'Orphan', action: 'submit' },
    ],
  }
  const dispatch = vi.fn()
  render(<MantineProvider><Tree page={page} selected={null} dispatch={dispatch} /></MantineProvider>)
  expect(screen.getByTestId('tree-button-IN_REGION')).toBeTruthy()
  expect(screen.getByTestId('tree-button-ORPHAN')).toBeTruthy() // its region does not exist
  fireEvent.click(screen.getByTestId('tree-button-CREATE'))
  expect(dispatch).toHaveBeenCalledWith({ type: 'select', sel: { kind: 'button', id: 'CREATE' } })
})

it('Tree lists processes in run order with Up/Down buttons that reorder within their point', () => {
  const page: Page = {
    no: 6,
    processes: [
      { static_id: 'close', seq: 20, point: 'submit', type: 'close_dialog' },
      { static_id: 'dml', seq: 10, point: 'submit', type: 'form_dml' },
      { static_id: 'fetch', seq: 30, point: 'load', type: 'form_fetch' },
    ],
    dynamic_actions: [{ static_id: 'd1', seq: 10, event: 'load', selector: { type: 'page' } }],
  }
  const dispatch = vi.fn()
  render(<MantineProvider><Tree page={page} selected={null} dispatch={dispatch} /></MantineProvider>)
  const rows = screen.getAllByTestId(/^tree-process-/).map((r) => r.dataset.testid)
  expect(rows).toEqual(['tree-process-fetch', 'tree-process-dml', 'tree-process-close'])
  const button = (name: string) => screen.getByRole('button', { name }) as HTMLButtonElement
  expect(button('Move fetch up').disabled).toBe(true) // alone at its point
  expect(button('Move fetch down').disabled).toBe(true)
  expect(button('Move dml up').disabled).toBe(true)
  expect(button('Move close down').disabled).toBe(true)
  expect(button('Move d1 up').disabled).toBe(true)
  fireEvent.click(button('Move close up'))
  expect(dispatch).toHaveBeenCalledWith({ type: 'reorder', kind: 'process', id: 'close', delta: -1 })
})
