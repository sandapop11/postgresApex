import { fileBases } from './assets'

const ESC: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }
export const escapeHtml = (s: string): string => s.replace(/[&<>"']/g, (c) => ESC[c])

/** Page values plus the built-ins templates may use (APP_USER, APP_ID, APP_PAGE_ID); built-ins win. */
export function templateValues(
  page: { user?: string; app_id: number; page_no: number }, values: Record<string, string>,
): Record<string, string> {
  return { ...values, APP_USER: page.user ?? '', APP_ID: String(page.app_id), APP_PAGE_ID: String(page.page_no) }
}

/**
 * Replace `&ITEM.` with the item's value and `#COL#` with the row's column
 * (both case-insensitive). Unknown items become empty; unknown columns are
 * left as written. Values are HTML-escaped when `escape` is true.
 */
export function substitute(
  tpl: string,
  values: Record<string, string>,
  row?: Record<string, unknown>,
  escape = true,
): string {
  const fix = (s: string) => (escape ? escapeHtml(s) : s)
  const vals = new Map(Object.entries(values).map(([k, v]) => [k.toUpperCase(), v]))
  const cols = new Map(Object.entries(row ?? {}).map(([k, v]) => [k.toUpperCase(), v]))
  // One pass, so substituted values are never re-scanned for placeholders.
  return tpl.replace(/&([A-Za-z_][A-Za-z0-9_$]*)\.|#([A-Za-z_][A-Za-z0-9_$]*)#/g, (m, item?: string, col?: string) => {
    if (item) return fix(vals.get(item.toUpperCase()) ?? '')
    const k = (col as string).toUpperCase()
    if (k === 'APP_FILES') return fileBases().app
    if (k === 'WORKSPACE_FILES') return fileBases().workspace
    if (!cols.has(k)) return m
    const v = cols.get(k)
    return v == null ? '' : fix(String(v))
  })
}
