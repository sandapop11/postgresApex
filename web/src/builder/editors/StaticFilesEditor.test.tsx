import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { builderApi } from '../api'
import { confirmDialog } from '../../render/ui'
import StaticFilesEditor from './StaticFilesEditor'

vi.mock('../api', () => ({
  builderApi: { staticFiles: vi.fn(), uploadStatic: vi.fn(), deleteStatic: vi.fn(), staticReferences: vi.fn() },
}))
vi.mock('../../render/ui', () => ({ notify: vi.fn(), confirmDialog: vi.fn() }))
const api = vi.mocked(builderApi)

const region = { static_id: 'sf', seq: 1, type: 'builder_static_files', title: 'Static files', col_span: 12, settings: {} } as never
const show = () => render(
  <MantineProvider><QueryClientProvider client={new QueryClient()}><StaticFilesEditor region={region} /></QueryClientProvider></MantineProvider>,
)
beforeEach(() => {
  api.staticFiles.mockImplementation(async (scope) => scope === 'app'
    ? { configured: true, base: '/static/w/b/app/1/vabc/', files: [
      { path: 'app.css', mime: 'text/css', size: 120, sha256: 'a' },
      { path: 'img/logo.png', mime: 'image/png', size: 2048, sha256: 'b' },
    ] }
    : { configured: false, base: '', files: [] })
})
afterEach(() => vi.resetAllMocks())

it('lists files with type and size, and a thumbnail for images', async () => {
  show()
  await screen.findByText('app.css')
  expect(screen.getByText('img/logo.png')).toBeTruthy()
  expect(screen.getByText('text/css')).toBeTruthy()
  expect(screen.getByText('2.0 KB')).toBeTruthy()
  expect(screen.getByAltText('img/logo.png').getAttribute('src')).toBe('/static/w/b/app/1/vabc/img/logo.png')
  expect(screen.getByText('Static files are public. Never put secrets or customer data in them.')).toBeTruthy()
})

it('uploads under the folder prefix', async () => {
  api.uploadStatic.mockResolvedValue({ ok: true })
  show()
  await screen.findByText('app.css')
  fireEvent.change(screen.getByLabelText('Folder prefix'), { target: { value: '/img/' } })
  const file = new File(['x'], 'logo.png', { type: 'image/png' })
  fireEvent.change(screen.getByLabelText('Upload files'), { target: { files: [file] } })
  await waitFor(() => expect(api.uploadStatic).toHaveBeenCalledWith('app', 'img/logo.png', file))
})

it('uploads without a prefix under the bare file name', async () => {
  api.uploadStatic.mockResolvedValue({ ok: true })
  show()
  await screen.findByText('app.css')
  const file = new File(['x'], 'b.css')
  fireEvent.change(screen.getByLabelText('Upload files'), { target: { files: [file] } })
  await waitFor(() => expect(api.uploadStatic).toHaveBeenCalledWith('app', 'b.css', file))
})

it('delete of a list-referenced file shows the reference and does not delete', async () => {
  api.staticReferences.mockResolvedValue([{ where: 'app css_files', kind: 'list' }])
  show()
  await screen.findByText('app.css')
  fireEvent.click(screen.getByLabelText('Delete app.css'))
  await screen.findByText(/app css_files/)
  expect(api.deleteStatic).not.toHaveBeenCalled()
  expect(confirmDialog).not.toHaveBeenCalled()
})

it('delete with only text references asks for confirmation', async () => {
  api.staticReferences.mockResolvedValue([{ where: 'page 2 css', kind: 'text' }])
  api.deleteStatic.mockResolvedValue({ ok: true })
  vi.mocked(confirmDialog).mockResolvedValue(true)
  show()
  await screen.findByText('app.css')
  fireEvent.click(screen.getByLabelText('Delete app.css'))
  await waitFor(() => expect(api.deleteStatic).toHaveBeenCalledWith('app', 'app.css'))
  expect(confirmDialog).toHaveBeenCalled()
})

it('declined confirmation keeps the file', async () => {
  api.staticReferences.mockResolvedValue([{ where: 'page 2 css', kind: 'text' }])
  vi.mocked(confirmDialog).mockResolvedValue(false)
  show()
  await screen.findByText('app.css')
  fireEvent.click(screen.getByLabelText('Delete app.css'))
  await waitFor(() => expect(confirmDialog).toHaveBeenCalled())
  expect(api.deleteStatic).not.toHaveBeenCalled()
})

it('copies the reference token', async () => {
  const writeText = vi.fn().mockResolvedValue(undefined)
  Object.assign(navigator, { clipboard: { writeText } })
  show()
  await screen.findByText('app.css')
  fireEvent.click(screen.getByLabelText('Copy reference app.css'))
  await waitFor(() => expect(writeText).toHaveBeenCalledWith('#APP_FILES#app.css'))
})

it('workspace tab says how to configure when unconfigured', async () => {
  show()
  await screen.findByText('app.css')
  fireEvent.click(screen.getByRole('tab', { name: 'Workspace files' }))
  await screen.findByText('Start apx dev with --workspace-files <dir> to manage workspace files')
})
