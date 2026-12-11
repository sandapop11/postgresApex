import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { builderApi } from '../api'
import type { BuilderApp } from '../types'
import NavEditor, { navProblem, newNavId, subtreeIds } from './NavEditor'

vi.mock('../api', () => ({ builderApi: { app: vi.fn(), saveNav: vi.fn() } }))
vi.mock('../../render/ui', () => ({ notify: vi.fn(), confirmDialog: vi.fn() }))
const api = vi.mocked(builderApi)

const app = (): BuilderApp => ({
  app_id: 1, alias: 'a', name: 'A', workspace: 'w', schema: 's', home_page: 1, app_hash: 'h0',
  pages: [{ no: 1, alias: 'home', title: 'Home', mode: '', file: 'pages/p1.yaml', hash: 'x' }],
  lovs: null, auth_keys: ['admin'],
  nav: [
    { static_id: 'nav1', label: 'Home', seq: 5, target: { page: 1 } },
    { static_id: 'nav3', label: 'Docs', seq: 7, target: { url: 'https://x.y' } },
  ],
})
const region = { static_id: 'nav', seq: 1, type: 'builder_nav_editor', title: 'Nav', col_span: 12, settings: {} } as never
const show = () => render(
  <MantineProvider><QueryClientProvider client={new QueryClient()}><NavEditor region={region} /></QueryClientProvider></MantineProvider>,
)
beforeEach(() => { api.app.mockResolvedValue(app()) })
afterEach(() => vi.resetAllMocks())

it('NavEditor reorders and saves seq 10,20,…', async () => {
  api.saveNav.mockResolvedValue({ hash: 'h1' })
  show()
  await screen.findByDisplayValue('Docs')
  fireEvent.click(screen.getByLabelText('Move nav3 up'))
  fireEvent.click(screen.getByText('Add entry'))
  fireEvent.click(screen.getByText('Save'))
  await waitFor(() => expect(api.saveNav).toHaveBeenCalledWith([
    { static_id: 'nav3', label: 'Docs', seq: 10, target: { url: 'https://x.y' } },
    { static_id: 'nav1', label: 'Home', seq: 20, target: { page: 1 } },
    { static_id: 'nav2', label: 'New entry', seq: 30, target: null },
  ], 'h0'))
})

it('newNavId picks the smallest unused number', () => {
  expect(newNavId([{ static_id: 'nav1', label: '' }, { static_id: 'nav3', label: '' }])).toBe('nav2')
})

it('NavEditor creates a URL target', async () => {
  api.saveNav.mockResolvedValue({ hash: 'h1' })
  show()
  await screen.findByDisplayValue('Docs')
  fireEvent.click(screen.getByText('Add entry'))
  fireEvent.change(screen.getByLabelText('Target nav2'), { target: { value: 'url' } })
  fireEvent.change(screen.getByLabelText('URL nav2'), { target: { value: 'https://z.io' } })
  fireEvent.click(screen.getByText('Save'))
  await waitFor(() => expect(api.saveNav).toHaveBeenCalled())
  expect(api.saveNav.mock.calls[0][0][2]).toMatchObject({ static_id: 'nav2', target: { url: 'https://z.io' } })
})

it('NavEditor parent options exclude the entry and its descendants; cycles block saving', async () => {
  api.app.mockResolvedValue({ ...app(), nav: [
    { static_id: 'nav1', label: 'A' }, { static_id: 'nav2', label: 'B', parent_static_id: 'nav1' }, { static_id: 'nav3', label: 'C', parent_static_id: 'nav2' },
  ] })
  show()
  await screen.findByDisplayValue('C')
  const opts = (id: string) => Array.from((screen.getByLabelText(`Parent ${id}`) as HTMLSelectElement).options).map((o) => o.value)
  expect(opts('nav1')).toEqual([''])
  expect(opts('nav2')).toEqual(['', 'nav1'])
  expect(subtreeIds([{ static_id: 'a', label: '' }, { static_id: 'b', label: '', parent_static_id: 'a' }], 'a').has('b')).toBe(true)
  expect(navProblem([{ static_id: 'a', label: 'x', parent_static_id: 'b' }, { static_id: 'b', label: 'x', parent_static_id: 'a' }])).toMatch(/cycle/)
  expect(navProblem([{ static_id: 'a', label: 'x', parent_static_id: 'zz' }])).toMatch(/does not exist/)
})
