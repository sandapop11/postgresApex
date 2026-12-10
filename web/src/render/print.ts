export const isPrintUrl = (url: string | undefined): url is string => !!url && url.startsWith('print:')

export type PrintResult = { href: string; error?: undefined } | { href?: undefined; error: string }

/**
 * Resolves `print:<template>?A=&ITEM.&B=#COL#` to `/api/w/{ws}/app/{app}/print/<template>?...`.
 * `&ITEM.` (page values) and `#COL#` (row, when given) are URL-encoded, not HTML-escaped. Unknown items
 * become empty, unknown columns stay as written. The template name must match [A-Za-z0-9_-]+.
 */
export function printUrl(
  ws: string, app: string, url: string, values: Record<string, string>, row?: Record<string, unknown>,
): PrintResult {
  const rest = url.slice('print:'.length)
  const q = rest.indexOf('?')
  const tpl = q < 0 ? rest : rest.slice(0, q)
  if (!/^[A-Za-z0-9_-]+$/.test(tpl)) return { error: `Invalid print template name: "${tpl}"` }
  const vals = new Map(Object.entries(values).map(([k, v]) => [k.toUpperCase(), v]))
  const cols = new Map(Object.entries(row ?? {}).map(([k, v]) => [k.toUpperCase(), v]))
  const qs = q < 0 ? '' : rest.slice(q + 1).replace(
    /&([A-Za-z_][A-Za-z0-9_$]*)\.|#([A-Za-z_][A-Za-z0-9_$]*)#/g,
    (m, item?: string, col?: string) => {
      if (item) return encodeURIComponent(vals.get(item.toUpperCase()) ?? '')
      const k = (col as string).toUpperCase()
      if (!cols.has(k)) return m
      const v = cols.get(k)
      return v == null ? '' : encodeURIComponent(String(v))
    })
  return { href: `/api/w/${encodeURIComponent(ws)}/app/${encodeURIComponent(app)}/print/${tpl}${qs ? `?${qs}` : ''}` }
}
