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
  qc.setQueryData(['page', 'demo', '100', '1', ''], {})
  qc.setQueryData(['nav', 'demo', '100'], {})
  const invalidated = () => ['page', 'nav'].filter((k) => qc.getQueryCache().findAll({ queryKey: [k] }).every((q) => q.state.isInvalidated))
  expect(invalidated()).toEqual([])
  FakeEventSource.all[0].emit('reload', '100')
  expect(invalidated()).toEqual(['page', 'nav'])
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

it('devReload invalidates only the event\'s app', () => {
  startDevReload(qc, { immediate: true, onError })
  const keys = [
    ['page', 'demo', '100', '1', ''], ['nav', 'demo', '100'],
    ['page', 'builder', '999999', '2', 'P2_PAGE=1'], ['nav', 'builder', '999999'],
  ]
  for (const k of keys) qc.setQueryData(k, {})
  const stale = () => keys.filter((k) => qc.getQueryState(k)?.isInvalidated).map((k) => k.join('/'))
  FakeEventSource.all[0].emit('reload', '100')
  expect(stale()).toEqual(['page/demo/100/1/', 'nav/demo/100'])
})

it('devReload invalidates every app when the event carries no app id', () => {
  startDevReload(qc, { immediate: true, onError })
  const keys = [['page', 'demo', '100', '1', ''], ['nav', 'builder', '999999']]
  for (const k of keys) qc.setQueryData(k, {})
  FakeEventSource.all[0].emit('reload')
  expect(keys.every((k) => qc.getQueryState(k)?.isInvalidated)).toBe(true)
})
