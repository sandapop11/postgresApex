import { beforeEach, describe, expect, it, vi } from 'vitest'
import { runGlobalScript, setAssetErrorHandler } from './assets'
import { applyPageStyles, setReload, startPage } from './pageScripts'
import type { ClientPage } from '../api/types'
import type { PageActions } from '../da/events'

const mk = (no: number, extra: Partial<ClientPage> = {}): ClientPage => ({
  files: { app: '', workspace: '' }, app_id: 900, page_no: no, title: 't', mode: 'normal', breadcrumb: [],
  regions: [], items: [], buttons: [], dynamic_actions: [], values: {}, ...extra,
})
const actions = { getValues: () => ({}) } as unknown as PageActions
const tick = () => new Promise((r) => setTimeout(r, 0))

beforeEach(() => { document.head.innerHTML = ''; setAssetErrorHandler(() => {}); setReload(() => {}) })

describe('pageScripts', () => {
  it('onload runs before load DAs and on every show', async () => {
    const order: string[] = []
    ;(window as any).__order = order
    const bind = vi.fn(() => { order.push('bind'); return () => {} })
    const page = mk(1, { js: 'window.__decl = (window.__decl || 0) + 1', js_onload: 'window.__order.push("onload")' })
    startPage(page, actions, bind); await tick()
    expect(order).toEqual(['onload', 'bind'])
    startPage(page, actions, bind); await tick()
    expect(order).toEqual(['onload', 'bind', 'onload', 'bind'])
    expect((window as any).__decl).toBe(1)
  })
  it('throwing onload still binds DAs', async () => {
    const handler = vi.fn(); setAssetErrorHandler(handler)
    const bind = vi.fn(() => () => {})
    startPage(mk(3, { js_onload: "throw new Error('x')" }), actions, bind); await tick()
    expect(bind).toHaveBeenCalledTimes(1)
    expect(handler).toHaveBeenCalledWith(expect.stringContaining('page 3'))
  })
  it('changed declarations reload', async () => {
    const reload = vi.fn(); setReload(reload)
    const bind = vi.fn(() => () => {})
    startPage(mk(4, { js: 'var a=1' }), actions, bind); await tick()
    expect(reload).not.toHaveBeenCalled()
    startPage(mk(4, { js: 'var a=2' }), actions, bind); await tick()
    expect(reload).toHaveBeenCalledTimes(1)
  })
  it('cleanup before the start finishes never binds', async () => {
    const bind = vi.fn(() => () => {})
    startPage(mk(5), actions, bind)()
    await tick()
    expect(bind).not.toHaveBeenCalled()
  })
  it('applyPageStyles adds and removes page css', () => {
    const off = applyPageStyles(mk(6, { css: '.x{}', css_files: ['/p.css'] }), 'o')
    expect(document.head.querySelector('style')).toBeTruthy()
    expect(document.head.querySelector('link')?.getAttribute('href')).toBe('/p.css')
    off()
    expect(document.head.children).toHaveLength(0)
  })
  it('runGlobalScript creates globals (indirect eval)', () => {
    runGlobalScript('function __f(){return 1}; var __v = 2', 'r2')
    expect(typeof (window as any).__f).toBe('function')
    expect((window as any).__v).toBe(2)
  })
})

describe('pageScripts js_files change', () => {
  it('changed js_files version reloads; same values do not', async () => {
    const reload = vi.fn(); setReload(reload)
    const bind = vi.fn(() => () => {})
    startPage(mk(7, { js: 'var b=1' }), actions, bind); await tick()
    startPage(mk(7, { js: 'var b=1' }), actions, bind); await tick()
    expect(reload).not.toHaveBeenCalled()
    // js_files changed (new URL version); scripts are not loaded here, the reload fires after the loads settle
    const p = mk(7, { js: 'var b=1', js_files: ['/static/v2/a.js'] })
    startPage(p, actions, bind)
    await tick()
    document.head.querySelector('script')?.dispatchEvent(new Event('load'))
    await tick()
    expect(reload).toHaveBeenCalledTimes(1)
  })
})
