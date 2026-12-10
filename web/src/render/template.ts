const ESC: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }
export const escapeHtml = (s: string): string => s.replace(/[&<>"']/g, (c) => ESC[c])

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
    if (!cols.has(k)) return m
    const v = cols.get(k)
    return v == null ? '' : fix(String(v))
  })
}
