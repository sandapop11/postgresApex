import type { ClientPage } from '../api/types'
import { bindDynamicActions, jsApi } from '../da/engine'
import type { PageActions } from '../da/events'
import { addStyle, addStylesheet, loadScript, reportAssetError, runGlobalScript } from './assets'

let reload: () => void = () => window.location.reload()
/** Test hook: replaces the full-document reload used when app or page declarations change. */
export function setReload(fn: () => void): void { reload = fn }
export const reloadDocument = (): void => reload()

/** Adds the page's css_files and css while mounted. Returns the cleanup. */
export function applyPageStyles(page: ClientPage, owner: string): () => void {
  const releases = (page.css_files ?? []).map((h) => addStylesheet(h, owner))
  if (page.css) releases.push(addStyle(page.css, owner))
  return () => releases.forEach((r) => r())
}

const declared = new Map<string, string>()

/**
 * Page start: js_files, then js (once per document), then js_onload (every show), then the DAs.
 * A failing file or throwing code is reported and never prevents the next step. Cleanup cancels a
 * start that has not bound yet and unbinds otherwise.
 */
export function startPage(page: ClientPage, actions: PageActions, bind: typeof bindDynamicActions = bindDynamicActions): () => void {
  let cancelled = false
  let unbind: (() => void) | undefined
  const key = `${page.app_id}:${page.page_no}`
  void (async () => {
    await Promise.resolve() // a StrictMode mount/unmount/mount starts once
    for (const s of page.js_files ?? []) {
      if (cancelled) return
      try { await loadScript(s) } catch (err) { reportAssetError(s, err) }
    }
    if (cancelled) return
    const js = page.js ?? ''
    const sig = JSON.stringify([js, page.js_files ?? []])
    const prev = declared.get(key)
    if (prev !== undefined && prev !== sig) { reload(); return }
    declared.set(key, sig)
    if (js) runGlobalScript(js, key)
    if (page.js_onload) {
      try {
        await new Function('values', 'api', page.js_onload)(actions.getValues(), jsApi(actions, 0))
      } catch (err) { reportAssetError(`page ${page.page_no}`, err) }
    }
    if (cancelled) return
    unbind = bind(page, actions)
  })()
  return () => { cancelled = true; unbind?.() }
}
