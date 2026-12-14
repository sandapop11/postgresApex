import { fireEvent, render, screen } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { DndContext } from '@dnd-kit/core'
import { expect, it, vi } from 'vitest'
import { Palette } from './Palette'

it('Palette shows Regions first and switches to Items and Actions tabs', () => {
  const onAdd = vi.fn()
  render(<MantineProvider><DndContext><Palette onAdd={onAdd} /></DndContext></MantineProvider>)
  expect(screen.getByTestId('palette-region-form')).toBeTruthy()
  expect(screen.getByTestId('palette-region-form').querySelector('[data-icon="region-form"]')).toBeTruthy()
  expect(screen.getByTestId('palette-region-json_form').textContent).toBe('json form')
  expect(screen.queryByTestId('palette-item-text')).toBeNull()

  fireEvent.click(screen.getByTestId('palette-tab-item'))
  expect(screen.getByTestId('palette-item-text')).toBeTruthy()
  expect(screen.queryByTestId('palette-region-form')).toBeNull()

  fireEvent.click(screen.getByTestId('palette-tab-action'))
  for (const id of ['palette-button-submit', 'palette-process-form_dml', 'palette-validation-required', 'palette-da-change']) {
    expect(screen.getByTestId(id)).toBeTruthy()
  }
  fireEvent.click(screen.getByTestId('palette-process-form_dml'))
  expect(onAdd).toHaveBeenCalledWith('process', 'form_dml')
})
