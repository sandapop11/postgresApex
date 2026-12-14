import { afterEach, beforeEach } from 'vitest'
import { setReload } from '../render/pageScripts'
import { resetAppAssetsGate } from '../shell/AppAssetsGate'
import { cleanup } from '@testing-library/react'

afterEach(cleanup)
// Module state must not leak between tests, and jsdom's location.reload must never be hit.
beforeEach(() => { setReload(() => {}); resetAppAssetsGate() })

// Mantine needs these in jsdom.
window.matchMedia ??= ((query: string) => ({
  matches: false, media: query, onchange: null,
  addListener() {}, removeListener() {}, addEventListener() {}, removeEventListener() {}, dispatchEvent: () => false,
})) as unknown as typeof window.matchMedia
class RO { observe() {} unobserve() {} disconnect() {} }
;(globalThis as { ResizeObserver?: unknown }).ResizeObserver ??= RO
