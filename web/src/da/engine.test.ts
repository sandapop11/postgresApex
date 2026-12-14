import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { bindDynamicActions } from './engine'
import { createEvents, type PageActions } from './events'
import type { ClientDA, ClientPage, SubmitResult } from '../api/types'

function fakeStore(initial: Record<string, string> = {}) {
  const vals = { ...initial }
  const hidden = new Set<string>()
  const events = createEvents()
  const store: PageActions & { vals: typeof vals; hidden: Set<string> } = {
    ws: 'demo', app: '1', pageNo: 4, vals, hidden, events,
    getValues: () => ({ ...vals }),
    setValue: (n, v, depth = 0) => {
      if ((vals[n] ?? '') === v) return
      vals[n] = v
      void events.emit({ type: 'change', name: n, depth })
    },
    applyItems: (items) => { Object.assign(vals, items) },
    setHidden: (n, on) => { if (on) hidden.add(n); else hidden.delete(n) },
    setDisabled: vi.fn(),
    refreshRegion: vi.fn(async () => {}),
    submit: vi.fn(async (): Promise<SubmitResult | undefined> => ({ ok: true, items: {} })),
    openTarget: vi.fn(async () => {}),
    confirm: vi.fn(async () => true),
    notify: vi.fn(),
    setErrors: vi.fn(),
    setPageErrors: vi.fn(),
    closeDialog: vi.fn(),
  }
  return store
}

const pageOf = (das: ClientDA[]): ClientPage => ({
  files: { app: '', workspace: '' },
  app_id: 1, page_no: 4, title: 'P', mode: 'normal', breadcrumb: [], regions: [], items: [], buttons: [],
  dynamic_actions: das, values: {},
})

const fetchMock = vi.fn()
beforeEach(() => vi.stubGlobal('fetch', fetchMock))
afterEach(() => { fetchMock.mockReset(); vi.unstubAllGlobals() })

it('change with item_equals shows on the true branch and hides on the false branch', async () => {
  const store = fakeStore({ P4_TYPE: '', P4_SIZE: '' })
  const unbind = bindDynamicActions(pageOf([{
    static_id: 'da1', seq: 1, event: 'change', selector: { type: 'item', name: 'P4_TYPE' },
    client_condition: { type: 'item_equals', item: 'P4_TYPE', value: 'RING' },
    actions: [
      { seq: 1, branch: 'true', action: 'show', settings: { items: ['P4_SIZE'] } },
      { seq: 2, branch: 'false', action: 'hide', settings: { items: ['P4_SIZE'] } },
    ],
  }]), store)
  store.setValue('P4_TYPE', 'BAND')
  await vi.waitFor(() => expect(store.hidden.has('P4_SIZE')).toBe(true))
  store.setValue('P4_TYPE', 'RING')
  await vi.waitFor(() => expect(store.hidden.has('P4_SIZE')).toBe(false))
  unbind()
})

const clickSubmit = (): ClientDA => ({
  static_id: 'da2', seq: 1, event: 'click', selector: { type: 'button', name: 'SAVE' },
  actions: [
    { seq: 1, branch: 'true', action: 'confirm', settings: { message: 'Sure?' } },
    { seq: 2, branch: 'true', action: 'submit', settings: { button: 'SAVE' } },
  ],
})

it('a confirm returning false stops the following submit', async () => {
  const store = fakeStore()
  vi.mocked(store.confirm).mockResolvedValue(false)
  bindDynamicActions(pageOf([clickSubmit()]), store)
  expect(await store.events.emit({ type: 'click', name: 'SAVE' })).toBe(false)
  expect(store.confirm).toHaveBeenCalledWith('Sure?')
  expect(store.submit).not.toHaveBeenCalled()
})

it('a confirm returning true lets the submit run', async () => {
  const store = fakeStore()
  bindDynamicActions(pageOf([clickSubmit()]), store)
  expect(await store.events.emit({ type: 'click', name: 'SAVE' })).toBe(true)
  expect(store.submit).toHaveBeenCalledWith('SAVE')
})

it('a failed submit stops the remaining actions', async () => {
  const da: ClientDA = {
    static_id: 'da2b', seq: 1, event: 'click', selector: { type: 'button', name: 'SAVE' },
    actions: [
      { seq: 1, branch: 'true', action: 'submit', settings: { button: 'SAVE' } },
      { seq: 2, branch: 'true', action: 'notify', settings: { message: 'Saved' } },
    ],
  }
  for (const res of [{ ok: false, items: {}, errors: [{ item: 'P4_A', message: 'bad' }] }, undefined]) {
    const store = fakeStore()
    vi.mocked(store.submit).mockResolvedValue(res)
    const unbind = bindDynamicActions(pageOf([da]), store)
    expect(await store.events.emit({ type: 'click', name: 'SAVE' })).toBe(false)
    expect(store.notify).not.toHaveBeenCalled()
    unbind()
  }
  const store = fakeStore()
  bindDynamicActions(pageOf([da]), store)
  expect(await store.events.emit({ type: 'click', name: 'SAVE' })).toBe(true)
  expect(store.notify).toHaveBeenCalledWith('Saved', undefined)
})

it('server_process posts only items_to_submit and applies returned items', async () => {
  fetchMock.mockResolvedValue(new Response(JSON.stringify({ ok: true, items: { P4_TOTAL: '9' } }), {
    status: 200, headers: { 'Content-Type': 'application/json' },
  }))
  const store = fakeStore({ P4_A: '4', P4_B: '5', P4_SECRET: 'x' })
  bindDynamicActions(pageOf([{
    static_id: 'da3', seq: 1, event: 'click', selector: { type: 'button', name: 'CALC' },
    actions: [{ seq: 1, branch: 'true', action: 'server_process', settings: { process: 'calc', items_to_submit: ['P4_A', 'P4_B'] } }],
  }]), store)
  await store.events.emit({ type: 'click', name: 'CALC' })
  const [url, init] = fetchMock.mock.calls[0]
  expect(url).toBe('/api/w/demo/app/1/page/4/process/calc')
  expect(JSON.parse(init.body)).toEqual({ items: { P4_A: '4', P4_B: '5' } })
  expect(store.vals.P4_TOTAL).toBe('9')
})

it('set_value/clear cascade into dependent change DAs but stop at the depth cap', async () => {
  const store = fakeStore({ P4_N: '0' })
  let runs = 0
  const unbind = bindDynamicActions(pageOf([{
    static_id: 'loop', seq: 1, event: 'change', selector: { type: 'item', name: 'P4_N' },
    actions: [{ seq: 1, branch: 'true', action: 'js', settings: { code: 'api.setValue("P4_N", String(Number(values.P4_N) + 1))' } }],
  }]), store)
  store.events.subscribe((ev) => { if (ev.type === 'change') runs++ })
  store.setValue('P4_N', '1')
  await vi.waitFor(() => expect(runs).toBeGreaterThanOrEqual(5))
  await new Promise((r) => setTimeout(r, 20))
  expect(runs).toBeLessThanOrEqual(6)
  unbind()
})

it('set_value with source js and a js condition', async () => {
  const store = fakeStore({ P4_A: '2', P4_B: '3' })
  bindDynamicActions(pageOf([{
    static_id: 'da4', seq: 1, event: 'click', selector: { type: 'button', name: 'SUM' },
    client_condition: { type: 'js', expression: 'Number(values.P4_A) > 1' },
    actions: [{ seq: 1, branch: 'true', action: 'set_value', settings: { items: ['P4_C'], source: 'js', value: 'Number(values.P4_A) + Number(values.P4_B)' } }],
  }]), store)
  await store.events.emit({ type: 'click', name: 'SUM' })
  expect(store.vals.P4_C).toBe('5')
})

const failing = () => new Response(JSON.stringify({ ok: false, items: {}, page_errors: ['Nope'], messages: ['Heads up'] }), {
  status: 200, headers: { 'Content-Type': 'application/json' },
})

it('server_process with ok:false shows errors and stops the remaining actions', async () => {
  fetchMock.mockResolvedValue(failing())
  const store = fakeStore({ P4_A: '1' })
  bindDynamicActions(pageOf([{
    static_id: 'da5', seq: 1, event: 'click', selector: { type: 'button', name: 'GO' },
    actions: [
      { seq: 1, branch: 'true', action: 'server_process', settings: { process: 'calc', items_to_submit: ['P4_A'] } },
      { seq: 2, branch: 'true', action: 'submit', settings: { button: 'SAVE' } },
    ],
  }]), store)
  expect(await store.events.emit({ type: 'click', name: 'GO' })).toBe(false)
  expect(store.setPageErrors).toHaveBeenCalledWith(['Nope'])
  expect(store.submit).not.toHaveBeenCalled()
})

it('set_value from a failing process surfaces the errors, sets nothing and stops', async () => {
  fetchMock.mockResolvedValue(failing())
  const store = fakeStore({ P4_A: '1' })
  bindDynamicActions(pageOf([{
    static_id: 'da6', seq: 1, event: 'click', selector: { type: 'button', name: 'GO' },
    actions: [
      { seq: 1, branch: 'true', action: 'set_value', settings: { items: ['P4_C'], source: 'process', process: 'calc', items_to_submit: ['P4_A'] } },
      { seq: 2, branch: 'true', action: 'notify', settings: { message: 'done' } },
    ],
  }]), store)
  expect(await store.events.emit({ type: 'click', name: 'GO' })).toBe(false)
  expect(store.setPageErrors).toHaveBeenCalledWith(['Nope'])
  expect(store.notify).toHaveBeenCalledWith('Heads up')
  expect(store.notify).not.toHaveBeenCalledWith('done', undefined)
  expect(store.vals.P4_C).toBeUndefined()
})
