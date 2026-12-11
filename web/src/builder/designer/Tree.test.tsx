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
