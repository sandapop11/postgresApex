import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { builderApi } from '../api'
import type { BuilderApp } from '../types'
import ThemeEditor, { compactTheme } from './ThemeEditor'

vi.mock('../api', () => ({ builderApi: { app: vi.fn(), saveTheme: vi.fn(), staticFiles: vi.fn() } }))
vi.mock('../../render/ui', () => ({ notify: vi.fn(), confirmDialog: vi.fn() }))
const api = vi.mocked(builderApi)

const app = (): BuilderApp => ({
  app_id: 1, alias: 'a', name: 'Orders', workspace: 'w', schema: 's', home_page: 1, app_hash: 'h0',
  pages: [], lovs: null, auth_keys: [],
  nav: [{ static_id: 'home', label: 'Start', seq: 10 }],
  theme: { primary_color: '#0b7285', footer: { text: 'Old' } },
})
const region = { static_id: 'th', seq: 1, type: 'builder_theme', title: 'Theme', col_span: 12, settings: {} } as never
const show = () => render(
  <MantineProvider><QueryClientProvider client={new QueryClient()}><ThemeEditor region={region} /></QueryClientProvider></MantineProvider>,
)
beforeEach(() => {
  api.app.mockResolvedValue(app())
  api.staticFiles.mockResolvedValue({ configured: true, base: '/b/', files: [{ path: 'img/logo.png', mime: 'image/png', size: 1, sha256: 'a' }] })
})
afterEach(() => vi.resetAllMocks())

it('edits name, menu position and footer with a live preview, and saves only what is set', async () => {
  api.saveTheme.mockResolvedValue({ hash: 'h1' })
  show()
  const name = await screen.findByLabelText(/Application name/)
  expect((name as HTMLInputElement).value).toBe('Orders')
  const preview = screen.getByTestId('theme-preview')
  expect(within(preview).getByText('Start')).toBeTruthy()
  expect(screen.getByTestId('preview-button').style.background).toBe('rgb(11, 114, 133)')

  fireEvent.change(name, { target: { value: 'Acme orders' } })
  fireEvent.click(screen.getByText('Top'))
  fireEvent.change(screen.getByLabelText('Footer text'), { target: { value: '© {year} Acme' } })
  expect(within(preview).getByText('Acme orders')).toBeTruthy()
  expect(screen.queryByTestId('preview-nav')).toBeNull()
  expect(screen.getByTestId('preview-footer').textContent).toBe(`© ${new Date().getFullYear()} Acme`)

  fireEvent.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() => expect(api.saveTheme).toHaveBeenCalledWith(
    'Acme orders', { primary_color: '#0b7285', nav: { layout: 'top' }, footer: { text: '© {year} Acme' } }, 'h0'))
})

it('cannot save without an application name', async () => {
  show()
  fireEvent.change(await screen.findByLabelText(/Application name/), { target: { value: ' ' } })
  expect((screen.getByRole('button', { name: 'Save' }) as HTMLButtonElement).disabled).toBe(true)
})

it('compactTheme drops empty values and empty blocks', () => {
  expect(compactTheme({ primary_color: '', radius: 'md', header: { logo: '', hide_name: false }, nav: { width: 0, layout: 'side' }, footer: {} }))
    .toEqual({ radius: 'md', nav: { layout: 'side' } })
})

it('keeps a named primary color, and offers a custom one', async () => {
  api.app.mockResolvedValue({ ...app(), theme: { primary_color: 'teal' } })
  api.saveTheme.mockResolvedValue({ hash: 'h1' })
  show()
  const pick = await screen.findByRole('textbox', { name: 'Primary color' })
  expect((pick as HTMLInputElement).value).toBe('Teal')
  fireEvent.focus(pick)
  fireEvent.blur(pick)
  expect(screen.queryByLabelText('Custom primary color')).toBeNull()
  expect((screen.getByRole('button', { name: 'Save' }) as HTMLButtonElement).disabled).toBe(true)
  fireEvent.click(pick)
  fireEvent.click(await screen.findByRole('option', { name: 'Custom color…', hidden: true }))
  expect((screen.getByLabelText('Custom primary color') as HTMLInputElement).value).toBe('#12b886')
  fireEvent.click(screen.getByRole('button', { name: 'Save' }))
  await waitFor(() => expect(api.saveTheme).toHaveBeenCalledWith('Orders', { primary_color: '#12b886' }, 'h0'))
})
