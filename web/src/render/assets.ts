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

/** Run inline code as a global script once per key. Returns false if already run. */
export function runGlobalScript(code: string, key: string): boolean {
  if (ranKeys.has(key)) return false
  ranKeys.add(key)
  try {
    ;(0, eval)(code) // indirect eval: global scope, same as an inline <script>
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
