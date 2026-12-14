import type { AppAssets, FileBases } from '../api/types'

export { getAppAssets } from '../api/client'

let bases: FileBases = { app: '', workspace: '' }
export const setFileBases = (f: FileBases): void => { bases = f }
export const fileBases = (): FileBases => bases

let onError: (msg: string) => void = () => {}
export const setAssetErrorHandler = (fn: (msg: string) => void): void => { onError = fn }

/** Report a failing file or throwing code; never throws and never blocks rendering. */
export function reportAssetError(what: string, err: unknown): void {
  const msg = `${what}: ${err instanceof Error ? err.message : String(err)}`
  console.error(msg)
  try { onError(msg) } catch { /* ignore */ }
}

const links = new Map<string, { el: HTMLLinkElement; owners: Map<string, number> }>()

/** Add a stylesheet link, ref-counted by href across owners. Returns a release function. */
export function addStylesheet(href: string, owner: string): () => void {
  let e = links.get(href)
  if (!e) {
    const el = document.createElement('link')
    el.rel = 'stylesheet'
    el.href = href
    el.addEventListener('error', () => reportAssetError(`stylesheet ${href}`, 'failed to load'))
    document.head.appendChild(el)
    e = { el, owners: new Map() }
    links.set(href, e)
  }
  const entry = e
  entry.owners.set(owner, (entry.owners.get(owner) ?? 0) + 1)
  let done = false
  return () => {
    if (done) return
    done = true
    const n = (entry.owners.get(owner) ?? 1) - 1
    if (n > 0) entry.owners.set(owner, n); else entry.owners.delete(owner)
    if (entry.owners.size === 0 && links.get(href) === entry) {
      entry.el.remove()
      links.delete(href)
    }
  }
}

/** Add an inline <style>. Returns a function that removes it. */
export function addStyle(css: string, owner: string): () => void {
  const el = document.createElement('style')
  el.dataset.owner = owner
  el.textContent = css
  document.head.appendChild(el)
  return () => el.remove()
}

const scriptLoads = new Map<string, Promise<void>>()

/** Load an external script once per src per document. Rejects on `error`. */
export function loadScript(src: string): Promise<void> {
  const known = scriptLoads.get(src)
  if (known) return known
  const p = new Promise<void>((resolve, reject) => {
    const el = document.createElement('script')
    el.src = src
    el.async = false
    el.addEventListener('load', () => resolve())
    el.addEventListener('error', () => reject(new Error(`failed to load ${src}`)))
    document.head.appendChild(el)
  })
  scriptLoads.set(src, p)
  return p
}

const ranKeys = new Set<string>()

let inlineScripts: boolean | undefined
const PROBE = '__apxInlineProbe'

/** Whether this document executes appended inline `<script>` elements (browsers do, jsdom does not). Probed once. */
export function inlineScriptsRun(): boolean {
  if (inlineScripts === undefined) {
    const w = window as unknown as Record<string, unknown>
    const el = document.createElement('script')
    el.textContent = `window.${PROBE} = true`
    document.head.appendChild(el)
    el.remove()
    inlineScripts = w[PROBE] === true
    delete w[PROBE]
  }
  return inlineScripts
}

/** Test hook: probe again on the next inlineScriptsRun(). */
export function resetInlineScriptProbe(): void { inlineScripts = undefined }

/**
 * Runs code as a classic inline `<script>` (appended to head; it executes synchronously). An uncaught
 * error is reported via a `window` 'error' listener that is attached only while the script runs.
 */
function runInlineScript(code: string, key: string): void {
  const el = document.createElement('script')
  el.dataset.apxScript = key
  el.textContent = code
  const onError = (ev: ErrorEvent) => {
    ev.preventDefault() // reported below instead of as an uncaught error
    reportAssetError(`script ${key}`, ev.error ?? ev.message)
  }
  window.addEventListener('error', onError)
  try {
    document.head.appendChild(el)
  } finally {
    window.removeEventListener('error', onError)
  }
}

/**
 * Run inline code as a global script once per key (top-level `function` / `var` become globals).
 * Returns false if already run. Uses an inline `<script>`; where the document does not execute
 * those (jsdom), indirect eval, which also runs in global scope.
 */
export function runGlobalScript(code: string, key: string): boolean {
  if (ranKeys.has(key)) return false
  ranKeys.add(key)
  if (inlineScriptsRun()) {
    runInlineScript(code, key)
    return true
  }
  try {
    ;(0, eval)(code) // fallback: indirect eval, global scope
  } catch (err) {
    reportAssetError(`script ${key}`, err)
  }
  return true
}

/** Load app-level assets in order: css_files, css, js_files (sequential), js. Never throws. */
export async function loadAppAssets(a: AppAssets): Promise<void> {
  setFileBases(a.files)
  for (const h of a.css_files ?? []) addStylesheet(h, 'app')
  if (a.css) addStyle(a.css, 'app')
  for (const s of a.js_files ?? []) {
    try { await loadScript(s) } catch (err) { reportAssetError(s, err) }
  }
  if (a.js) runGlobalScript(a.js, 'app')
}

export const assetSignature = (a: AppAssets): string =>
  JSON.stringify([a.css_files, a.js_files, a.css, a.js])
