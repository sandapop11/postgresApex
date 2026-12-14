import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { builderApi } from '../api'
import type { BuilderApp } from '../types'
import AppAttributesEditor from './AppAttributesEditor'

vi.mock('../api', () => ({ builderApi: { app: vi.fn(), saveAssets: vi.fn(), staticFiles: vi.fn() } }))
vi.mock('../../render/ui', () => ({ notify: vi.fn(), confirmDialog: vi.fn() }))
// CodeMirror needs layout APIs jsdom lacks; a textarea stands in for it.
vi.mock('../props/CodeField', () => ({
  CodeField: ({ value, onChange, label }: { value: string; onChange(v: string): void; label?: string }) =>
    <textarea aria-label={label} value={value} onChange={(e) => onChange(e.currentTarget.value)} />,
}))
const api = vi.mocked(builderApi)

const app = (): BuilderApp => ({
  app_id: 1, alias: 'a', name: 'A', workspace: 'w', schema: 's', home_page: 1, app_hash: 'h0',
  pages: [], lovs: null, auth_keys: [], nav: [],
  assets: { css_files: [], js_files: [], css: '', js: '' },
})
const region = { static_id: 'aa', seq: 1, type: 'builder_app_attributes', title: 'Application', col_span: 12, settings: {} } as never
const show = () => render(
  <MantineProvider><QueryClientProvider client={new QueryClient()}><AppAttributesEditor region={region} /></QueryClientProvider></MantineProvider>,
)
beforeEach(() => {
  api.app.mockResolvedValue(app())
  api.staticFiles.mockImplementation(async (scope) => scope === 'app'
    ? { configured: true, base: '/b/', files: [{ path: 'app.css', mime: 'text/css', size: 1, sha256: 'a' }] }
    : { configured: false, base: '', files: [] })
})
afterEach(() => vi.resetAllMocks())

it('saves inline CSS and a picked file with the base hash', async () => {
  api.saveAssets.mockResolvedValue({ hash: 'h1' })
  show()
  fireEvent.change(await screen.findByLabelText('Inline CSS'), { target: { value: 'body{margin:0}' } })
  fireEvent.click(screen.getAllByText('Add file')[0])
  fireEvent.change(await screen.findByLabelText('Pick a file'), { target: { value: '#APP_FILES#app.css' } })
  fireEvent.click(screen.getByText('Add selected'))
  fireEvent.click(screen.getByText('Save'))
  await waitFor(() => expect(api.saveAssets).toHaveBeenCalledWith(
    { css_files: ['#APP_FILES#app.css'], js_files: [], css: 'body{margin:0}', js: '' }, 'h0'))
})
