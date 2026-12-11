import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import { builderApi } from '../api'
import type { BuilderApp } from '../types'
import CreatePage from './CreatePage'

vi.mock('../api', () => ({ builderApi: { app: vi.fn(), tables: vi.fn(), createPage: vi.fn() } }))
const closeDialog = vi.fn()
vi.mock('../../render/PageView', () => ({ usePage: () => ({ closeDialog }) }))
const api = vi.mocked(builderApi)

const region = { static_id: 'w', seq: 1, type: 'builder_create_page', title: '', col_span: 12, settings: {} } as never
const show = () => render(
  <MantineProvider><QueryClientProvider client={new QueryClient()}><CreatePage region={region} /></QueryClientProvider></MantineProvider>,
)
const appInfo = (): BuilderApp => ({
  app_id: 1, alias: 'a', name: 'A', workspace: 'demo', schema: 'ws_demo', home_page: 1, app_hash: 'x',
  pages: [1, 2, 4].map((no) => ({ no, alias: `p${no}`, title: '', mode: '', file: `pages/p${no}.yaml`, hash: 'h' })),
  lovs: null, nav: [], auth_keys: [],
})
beforeEach(() => {
  api.app.mockResolvedValue(appInfo())
  api.tables.mockResolvedValue([{ name: 'order_items', kind: 'table' }, { name: 'v_sales', kind: 'view' }])
})
afterEach(() => { vi.resetAllMocks(); closeDialog.mockReset() })

it('CreatePage suggests the next free page numbers and posts a list_form request', async () => {
  api.createPage.mockResolvedValue({ pages: [3, 5] })
  show()
  fireEvent.click(await screen.findByText('List with modal form'))
  fireEvent.click(screen.getByText('Next'))
  fireEvent.click(await screen.findByText('order_items'))
  fireEvent.click(screen.getByText('Next'))
  expect((screen.getByLabelText('Page number') as HTMLInputElement).value).toBe('3')
  expect((screen.getByLabelText('Form page number') as HTMLInputElement).value).toBe('5')
  expect((screen.getByLabelText('Alias') as HTMLInputElement).value).toBe('order-items')
  expect((screen.getByLabelText('Form alias') as HTMLInputElement).value).toBe('order-items-form')
  fireEvent.change(screen.getByLabelText('Title'), { target: { value: 'Order items' } })
  fireEvent.click(screen.getByLabelText('Create LOVs for foreign keys'))
  fireEvent.click(screen.getByText('Create'))
  await waitFor(() => expect(api.createPage).toHaveBeenCalledWith({
    template: 'list_form', no: 3, alias: 'order-items', title: 'Order items', mode: 'normal',
    table: 'order_items', form_no: 5, form_alias: 'order-items-form', create_lovs: true,
  }))
  await waitFor(() => expect(closeDialog).toHaveBeenCalledWith({ P2_PAGE: '3' }))
})

it('CreatePage shows a 422 message, keeps the state and retries', async () => {
  api.createPage.mockRejectedValueOnce(new ApiError(422, 'page 3 already exists'))
  show()
  fireEvent.click(await screen.findByText('Blank page'))
  fireEvent.click(screen.getByText('Next'))
  fireEvent.change(screen.getByLabelText('Alias'), { target: { value: 'hello' } })
  fireEvent.click(screen.getByText('Create'))
  expect(await screen.findByText('page 3 already exists')).toBeTruthy()
  expect(closeDialog).not.toHaveBeenCalled()
  expect((screen.getByLabelText('Alias') as HTMLInputElement).value).toBe('hello')
  api.createPage.mockResolvedValueOnce({ pages: [3] })
  fireEvent.click(screen.getByText('Create'))
  await waitFor(() => expect(closeDialog).toHaveBeenCalledWith({ P2_PAGE: '3' }))
  expect(api.createPage).toHaveBeenLastCalledWith({
    template: 'blank', no: 3, alias: 'hello', title: '', mode: 'normal', table: '', form_no: 0, form_alias: '', create_lovs: false,
  })
})
