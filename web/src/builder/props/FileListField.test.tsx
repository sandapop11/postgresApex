import { fireEvent, render, screen } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { useState } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { builderApi } from '../api'
import { FileListField } from './FileListField'

vi.mock('../api', () => ({ builderApi: { staticFiles: vi.fn() } }))
const api = vi.mocked(builderApi)

let last: string[] = []
function Harness({ initial }: { initial: string[] }) {
  const [v, setV] = useState(initial)
  return <FileListField label="JS files" value={v} onChange={(n) => { last = n; setV(n) }} />
}
const show = (initial: string[]) => render(
  <MantineProvider><QueryClientProvider client={new QueryClient()}><Harness initial={initial} /></QueryClientProvider></MantineProvider>,
)

beforeEach(() => {
  last = []
  api.staticFiles.mockResolvedValue({ configured: false, base: '', files: [] })
})
afterEach(() => vi.restoreAllMocks())

it('renders duplicate entries without key clashes and removes only the one clicked', () => {
  const err = vi.spyOn(console, 'error').mockImplementation(() => {})
  show(['https://x/a.js', 'https://x/b.js', 'https://x/a.js'])
  expect(err.mock.calls.flat().join(' ')).not.toMatch(/same key/)
  fireEvent.click(screen.getAllByLabelText('Remove https://x/a.js')[1])
  expect(last).toEqual(['https://x/a.js', 'https://x/b.js'])
  expect(screen.getAllByLabelText(/^Remove /)).toHaveLength(2)
})

it('does not add a URL that is already in the list', async () => {
  show(['https://x/a.js'])
  fireEvent.click(screen.getByText('Add file'))
  const url = await screen.findByLabelText('URL')
  fireEvent.change(url, { target: { value: 'https://x/a.js' } })
  expect(screen.getByText('Add URL').closest('button')?.disabled).toBe(true)
  fireEvent.change(url, { target: { value: 'https://x/c.js' } })
  fireEvent.click(screen.getByText('Add URL'))
  expect(last).toEqual(['https://x/a.js', 'https://x/c.js'])
})
