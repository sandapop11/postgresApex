import { afterEach, expect, it, vi } from 'vitest'
import { ApiError, apiGet, apiPost, setUnauthorizedHandler } from './client'

const json = (status: number, body: unknown, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json', ...headers } })

afterEach(() => vi.unstubAllGlobals())

it('sends CSRF header and credentials on GET and POST', async () => {
  const f = vi.fn().mockImplementation(() => Promise.resolve(json(200, { ok: 1 })))
  vi.stubGlobal('fetch', f)
  await apiGet('/api/x')
  await apiPost('/api/y', { a: 1 })
  for (const [, init] of f.mock.calls) {
    expect(new Headers(init.headers).get('X-APX-Request')).toBe('1')
    expect(init.credentials).toBe('include')
  }
  expect(f.mock.calls[1][1].body).toBe('{"a":1}')
})

it('maps errors: message+ref, 429 Retry-After, 401 handler', async () => {
  const unauth = vi.fn()
  setUnauthorizedHandler(unauth)
  vi.stubGlobal('fetch', vi.fn()
    .mockResolvedValueOnce(json(500, { error: 'boom (ref ab12)', ref: 'ab12' }))
    .mockResolvedValueOnce(json(429, { error: 'too many' }, { 'Retry-After': '60' }))
    .mockResolvedValueOnce(json(401, { error: 'not logged in' }))
    .mockResolvedValueOnce(json(401, { error: 'invalid' })))
  await expect(apiGet('/a')).rejects.toMatchObject({ status: 500, message: 'boom (ref ab12)', ref: 'ab12' })
  const e = (await apiGet('/b').catch((x: unknown) => x)) as ApiError
  expect(e.status).toBe(429)
  expect(e.message).toMatch(/too many attempts.*60 seconds/i)
  await expect(apiGet('/c')).rejects.toMatchObject({ status: 401 })
  expect(unauth).toHaveBeenCalledTimes(1)
  await expect(apiPost('/d', {}, { noRedirect: true })).rejects.toMatchObject({ status: 401 })
  expect(unauth).toHaveBeenCalledTimes(1)
})
