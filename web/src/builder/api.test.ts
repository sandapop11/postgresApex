import { afterEach, expect, it, vi } from 'vitest'
import { builderApi } from './api'

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
afterEach(() => vi.unstubAllGlobals())

it('builderApi.savePage sends base_hash and maps 409', async () => {
  const f = vi.fn()
    .mockResolvedValueOnce(json(200, { file: 'pages/p1.yaml', hash: 'h2' }))
    .mockResolvedValueOnce(json(409, { error: 'changed on disk; reload', current_hash: 'h3' }))
  vi.stubGlobal('fetch', f)
  const page = { no: 1, title: 'T' }
  await expect(builderApi.savePage(1, page, 'h1')).resolves.toEqual({ file: 'pages/p1.yaml', hash: 'h2' })
  expect(f.mock.calls[0][0]).toBe('/api/w/builder/builder/page/1')
  expect(f.mock.calls[0][1].method).toBe('PUT')
  expect(JSON.parse(f.mock.calls[0][1].body)).toEqual({ page, base_hash: 'h1' })
  await expect(builderApi.savePage(1, page, 'stale')).rejects.toMatchObject({ name: 'ApiError', status: 409 })
})

it('builderApi builds delete, references, columns and file URLs', async () => {
  const f = vi.fn().mockImplementation(() => Promise.resolve(json(200, { references: [], columns: [], ok: true })))
  vi.stubGlobal('fetch', f)
  await builderApi.deletePage(7, 'h', true)
  await builderApi.deletePage(7, 'h', false)
  await builderApi.references(7)
  await builderApi.columns('a b')
  await builderApi.file('pages/p 1.yaml')
  const urls = f.mock.calls.map(([u, i]) => `${i.method} ${u}`)
  expect(urls).toEqual([
    'DELETE /api/w/builder/builder/page/7?base_hash=h&confirm=1',
    'DELETE /api/w/builder/builder/page/7?base_hash=h',
    'GET /api/w/builder/builder/page/7/references',
    'GET /api/w/builder/builder/schema/columns?table=a+b',
    'GET /api/w/builder/builder/file?path=pages%2Fp+1.yaml',
  ])
})
