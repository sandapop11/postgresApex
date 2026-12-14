import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  addStyle, addStylesheet, assetSignature, inlineScriptsRun, loadAppAssets, loadScript, resetInlineScriptProbe,
  runGlobalScript, setAssetErrorHandler,
} from './assets'
import type { AppAssets } from '../api/types'

const files = { app: '/a/', workspace: '/w/' }
const fire = (el: Element, type: 'load' | 'error') => el.dispatchEvent(new Event(type))
const scripts = () => Array.from(document.head.querySelectorAll('script'))
const tick = () => new Promise((r) => setTimeout(r, 0))

beforeEach(() => { document.head.innerHTML = ''; setAssetErrorHandler(() => {}) })

describe('assets', () => {
  it('loads app assets in order', async () => {
    const a: AppAssets = { css_files: ['/c1.css'], js_files: ['/j1.js', '/j2.js'], css: 'b{}', js: 'window.__inl = 1', files }
    const p = loadAppAssets(a)
    await tick()
    expect(document.head.children[0].tagName).toBe('LINK')
    expect(document.head.children[0].getAttribute('href')).toBe('/c1.css')
    expect(document.head.children[1].tagName).toBe('STYLE')
    expect(scripts().map((s) => s.getAttribute('src'))).toEqual(['/j1.js'])
    fire(scripts()[0], 'load'); await tick()
    expect(scripts().map((s) => s.getAttribute('src'))).toEqual(['/j1.js', '/j2.js'])
    expect((window as any).__inl).toBeUndefined()
    fire(scripts()[1], 'load')
    await p
    expect((window as any).__inl).toBe(1)
  })
  it('script failure does not reject', async () => {
    const handler = vi.fn(); setAssetErrorHandler(handler)
    const p = loadAppAssets({ css_files: [], js_files: ['/bad.js'], css: '', js: '', files })
    await tick(); fire(scripts()[0], 'error')
    await expect(p).resolves.toBeUndefined()
    expect(handler).toHaveBeenCalledWith(expect.stringContaining('/bad.js'))
  })
  it('loadScript is once per src', () => {
    void loadScript('/once.js'); void loadScript('/once.js')
    expect(scripts()).toHaveLength(1)
  })
  it('stylesheet stays while another owner holds it', () => {
    const ra = addStylesheet('/s.css', 'A'); const rb = addStylesheet('/s.css', 'B')
    expect(document.head.querySelectorAll('link')).toHaveLength(1)
    ra(); expect(document.head.querySelectorAll('link')).toHaveLength(1)
    rb(); expect(document.head.querySelectorAll('link')).toHaveLength(0)
  })
  it('addStyle release removes the style', () => {
    const r = addStyle('p{}', 'x'); expect(document.head.querySelectorAll('style')).toHaveLength(1)
    r(); expect(document.head.querySelectorAll('style')).toHaveLength(0)
  })
  it('runGlobalScript runs once per key', () => {
    (window as any).__n = 0
    expect(runGlobalScript('window.__n++', 'k1')).toBe(true)
    expect(runGlobalScript('window.__n++', 'k1')).toBe(false)
    expect((window as any).__n).toBe(1)
  })
  it('assetSignature is stable', () => {
    const a: AppAssets = { css_files: ['a'], js_files: [], css: '', js: '', files }
    expect(assetSignature(a)).toBe(assetSignature({ ...a }))
    expect(assetSignature(a)).not.toBe(assetSignature({ ...a, css: 'x' }))
  })
})

describe('runGlobalScript execution', () => {
  afterEach(() => { resetInlineScriptProbe(); vi.restoreAllMocks() })

  it('falls back to indirect eval where inline scripts do not run (jsdom)', () => {
    resetInlineScriptProbe()
    expect(inlineScriptsRun()).toBe(false)
    expect(scripts()).toHaveLength(0) // the probe is removed again
    expect((window as any).__apxInlineProbe).toBeUndefined()
    expect(runGlobalScript('var __fb = 3', 'fb1')).toBe(true)
    expect((window as any).__fb).toBe(3)
  })

  it('runs as a classic inline <script> where the document executes them', () => {
    // Emulate a browser: an appended inline script runs synchronously and an
    // uncaught error is reported as an ErrorEvent on window.
    const head = document.head
    const append = head.appendChild.bind(head)
    // (jsdom runs inline scripts in a separate realm, so its own run is disabled via `type`.)
    vi.spyOn(head, 'appendChild').mockImplementation(<T extends Node>(n: T): T => {
      const inline = n instanceof HTMLScriptElement && !n.src
      if (inline) n.type = 'text/x-emulated'
      const r = append(n)
      if (inline) {
        try { (0, eval)(n.textContent ?? '') } catch (err) {
          window.dispatchEvent(new ErrorEvent('error', { error: err, message: String(err), cancelable: true }))
        }
      }
      return r
    })
    resetInlineScriptProbe()
    expect(inlineScriptsRun()).toBe(true)
    expect(runGlobalScript('var __in = 4', 'in1')).toBe(true)
    expect((window as any).__in).toBe(4)
    expect(scripts().map((s) => s.textContent)).toEqual(['var __in = 4'])
    const handler = vi.fn(); setAssetErrorHandler(handler)
    expect(runGlobalScript('throw new Error("boom")', 'in2')).toBe(true)
    expect(handler).toHaveBeenCalledTimes(1)
    expect(handler).toHaveBeenCalledWith('script in2: boom')
    expect(runGlobalScript('var __in = 5', 'in1')).toBe(false)
    expect((window as any).__in).toBe(4)
    // An error outside the script's run is not attributed to it.
    handler.mockClear()
    const swallow = (e: ErrorEvent) => e.preventDefault()
    window.addEventListener('error', swallow)
    window.dispatchEvent(new ErrorEvent('error', { message: 'later', cancelable: true }))
    window.removeEventListener('error', swallow)
    expect(handler).not.toHaveBeenCalled()
  })
})
