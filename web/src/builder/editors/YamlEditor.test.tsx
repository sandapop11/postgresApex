import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import { builderApi } from '../api'
import YamlEditor from './YamlEditor'

vi.mock('../api', () => ({ builderApi: { file: vi.fn(), saveFile: vi.fn() } }))
const closeDialog = vi.fn()
vi.mock('../../render/PageView', () => ({ usePage: () => ({ values: { P6_PATH: 'pages/p1.yaml' }, closeDialog }) }))
const api = vi.mocked(builderApi)

Range.prototype.getClientRects ??= () => [] as unknown as DOMRectList
Range.prototype.getBoundingClientRect ??= () => new DOMRect()

const region = { static_id: 'y', seq: 1, type: 'builder_yaml_editor', title: '', col_span: 12, settings: {} } as never
const show = () => render(
  <MantineProvider><QueryClientProvider client={new QueryClient()}><YamlEditor region={region} /></QueryClientProvider></MantineProvider>,
)
beforeEach(() => { api.file.mockResolvedValue({ path: 'pages/p1.yaml', content: 'no: 1\n', hash: 'fh' }) })
afterEach(() => { vi.resetAllMocks(); closeDialog.mockReset() })

it('YamlEditor saves and shows 422 message', async () => {
  api.saveFile.mockRejectedValueOnce(new ApiError(422, 'import failed: bad region'))
  show()
  await screen.findByText('pages/p1.yaml')
  await waitFor(() => expect(api.file).toHaveBeenCalledWith('pages/p1.yaml'))
  await screen.findByText('Save')
  await waitFor(() => expect(document.querySelector('.cm-content')).toBeTruthy())
  fireEvent.click(screen.getByText('Save'))
  expect(await screen.findByText('import failed: bad region')).toBeTruthy()
  expect(api.saveFile).toHaveBeenCalledWith('pages/p1.yaml', 'no: 1\n', 'fh')
  expect(closeDialog).not.toHaveBeenCalled()

  api.saveFile.mockResolvedValueOnce({ hash: 'fh2' })
  fireEvent.click(screen.getByText('Save'))
  await waitFor(() => expect(closeDialog).toHaveBeenCalledWith({}))
})
