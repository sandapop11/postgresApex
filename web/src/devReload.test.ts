import { QueryClient } from '@tanstack/react-query'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { startDevReload } from './devReload'

class FakeEventSource {
  static all: FakeEventSource[] = []
  listeners = new Map<string, ((e: Event) => void)[]>()
  closed = false
  constructor(public url: string) { FakeEventSource.all.push(this) }
  addEventListener(type: string, fn: (e: Event) => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn])
  }
  close() { this.closed = true }
  emit(type: string, data?: string) {
    const e = data === undefined ? new Event(type) : new MessageEvent(type, { data })
    for (const fn of this.listeners.get(type) ?? []) fn(e)
  }
}

let qc: QueryClient
const onError = vi.fn()
beforeEach(() => {
  FakeEventSource.all = []
  vi.stubGlobal('EventSource', FakeEventSource)
  qc = new QueryClient()
})
afterEach(() => { vi.unstubAllGlobals(); onError.mockReset() })

it('connects at once in dev builds and invalidates page and nav queries on reload', async () => {
  const stop = startDevReload(qc, { immediate: true, onError })
  expect(FakeEventSource.all.map((s) => s.url)).toEqual(['/api/dev/events'])
  const spy = vi.spyOn(qc, 'invalidateQueries')
  FakeEventSource.all[0].emit('reload', '100')
  const keys = spy.mock.calls.map(([f]) => f?.queryKey?.[0])
  expect(keys).toContain('page')
  expect(keys).toContain('nav')
  stop()
  expect(FakeEventSource.all[0].closed).toBe(true)
})

it('reports import errors and ignores connection errors', () => {
  startDevReload(qc, { immediate: true, onError })
  const es = FakeEventSource.all[0]
  es.emit('error') // connection problem: EventSource retries by itself
  expect(onError).not.toHaveBeenCalled()
  es.emit('error', 'pages/p1.yaml: bad')
  expect(onError).toHaveBeenCalledWith('pages/p1.yaml: bad')
})

it('in production builds waits for /me to say the server streams dev events', () => {
  startDevReload(qc, { immediate: false, onError })
  qc.setQueryData(['me', 'demo'], { username: 'a', workspace: 'demo', permissions: [] })
  expect(FakeEventSource.all).toHaveLength(0)
  qc.setQueryData(['me', 'demo'], { username: 'a', workspace: 'demo', permissions: [], dev_events: true })
  qc.setQueryData(['me', 'other'], { username: 'a', workspace: 'other', permissions: [], dev_events: true })
  expect(FakeEventSource.all).toHaveLength(1) // once only
})
