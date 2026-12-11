import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import { hasUnsavedChanges } from '../../shell/leaveGuard'
import { builderApi } from '../api'
import type { BuilderApp } from '../types'
import LovEditor from './LovEditor'

vi.mock('../api', () => ({ builderApi: { app: vi.fn(), saveLovs: vi.fn(), validateSql: vi.fn() } }))
vi.mock('../../render/ui', () => ({ notify: vi.fn(), confirmDialog: vi.fn() }))
const api = vi.mocked(builderApi)

Range.prototype.getClientRects ??= () => [] as unknown as DOMRectList
Range.prototype.getBoundingClientRect ??= () => new DOMRect()

const app = (): BuilderApp => ({
  app_id: 1, alias: 'a', name: 'A', workspace: 'w', schema: 's', home_page: 1, app_hash: 'h0', pages: [],
  lovs: { yesno: { type: 'static', static_values: [{ display: 'Yes', return: 'Y' }] } }, nav: [], auth_keys: [],
})
const region = { static_id: 'lov', seq: 1, type: 'builder_lov_editor', title: 'LOVs', col_span: 12, settings: {} } as never
const show = () => render(
  <MantineProvider><QueryClientProvider client={new QueryClient()}><LovEditor region={region} /></QueryClientProvider></MantineProvider>,
)
beforeEach(() => { api.app.mockResolvedValue(app()) })
afterEach(() => vi.resetAllMocks())

it('LovEditor adds a static LOV and saves with app_hash', async () => {
  api.saveLovs.mockResolvedValue({ hash: 'h1' })
  show()
  await screen.findByText('yesno')
  fireEvent.click(screen.getByText('Add LOV'))
  fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'colors' } })
  fireEvent.click(screen.getByText('Add row'))
  fireEvent.change(screen.getByLabelText('Display 1'), { target: { value: 'Red' } })
  fireEvent.change(screen.getByLabelText('Return 1'), { target: { value: 'R' } })
  expect(hasUnsavedChanges()).toBe(true) // in-app navigation asks first
  fireEvent.click(screen.getByText('Save'))
  await waitFor(() => expect(api.saveLovs).toHaveBeenCalledWith({
    yesno: { type: 'static', static_values: [{ display: 'Yes', return: 'Y' }] },
    colors: { type: 'static', static_values: [{ display: 'Red', return: 'R' }] },
  }, 'h0'))
  await waitFor(() => expect(hasUnsavedChanges()).toBe(false))
  await waitFor(() => expect(api.app).toHaveBeenCalledTimes(2)) // app query invalidated
})

it('LovEditor blocks a static row without a return value', async () => {
  show()
  await screen.findByText('yesno')
  fireEvent.click(screen.getByText('Add row'))
  expect(await screen.findByText(/without a return value/)).toBeTruthy()
  expect((screen.getByText('Save').closest('button') as HTMLButtonElement).disabled).toBe(true)
})

it('LovEditor shows the stale dialog on 409 and reload refetches', async () => {
  api.saveLovs.mockRejectedValue(new ApiError(409, 'stale'))
  show()
  await screen.findByText('yesno')
  fireEvent.click(screen.getByText('Add row'))
  fireEvent.change(screen.getByLabelText('Return 2'), { target: { value: 'M' } })
  fireEvent.click(screen.getByText('Save'))
  fireEvent.click(await screen.findByText('Reload'))
  await waitFor(() => expect(api.app).toHaveBeenCalledTimes(2))
})
