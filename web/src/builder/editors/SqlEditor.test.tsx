import { fireEvent, render, screen } from '@testing-library/react'
import { MantineProvider } from '@mantine/core'
import { beforeEach, expect, it, vi } from 'vitest'
import { builderApi } from '../api'
import { SqlEditor } from './SqlEditor'

vi.mock('../api', () => ({ builderApi: { validateSql: vi.fn() } }))
const api = vi.mocked(builderApi)
const ui = (sql: string) => render(<MantineProvider><SqlEditor value={sql} onChange={() => {}} /></MantineProvider>)

// CodeMirror measures text with Range geometry that jsdom lacks.
Range.prototype.getClientRects ??= () => [] as unknown as DOMRectList
Range.prototype.getBoundingClientRect ??= () => new DOMRect()

beforeEach(() => vi.resetAllMocks())

it('SqlEditor shows columns on valid SQL and the error on invalid', async () => {
  api.validateSql.mockResolvedValueOnce({ ok: true, columns: [{ name: 'id', type: 'int4' }, { name: 'name', type: 'text' }], binds: ['P1_X'] })
  const { unmount } = ui('select id, name from t where x = :P1_X')
  fireEvent.click(screen.getByRole('button', { name: 'Validate' }))
  expect(await screen.findByText('id')).toBeTruthy()
  expect(screen.getByText('name')).toBeTruthy()
  expect(screen.getByText(/Binds: :P1_X/)).toBeTruthy()
  expect(api.validateSql).toHaveBeenCalledWith('select id, name from t where x = :P1_X')
  unmount()

  api.validateSql.mockResolvedValueOnce({ ok: false, error: 'syntax error at or near "frm"', position: 17 })
  ui('select a\nfrom x frm')
  fireEvent.click(screen.getByRole('button', { name: 'Validate' }))
  expect(await screen.findByText(/syntax error at or near "frm"/)).toBeTruthy()
  expect(screen.getByText(/line 2, col 8/)).toBeTruthy()
})
