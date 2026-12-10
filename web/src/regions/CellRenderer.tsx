import { Anchor, Badge, Image } from '@mantine/core'
import { Link } from 'react-router-dom'
import type { ColumnInfo } from '../api/types'
import { formatValue } from '../format/format'
import { usePage } from '../render/PageView'
import { isPrintUrl, printUrl } from '../render/print'
import { substitute } from '../render/template'
import { notify } from '../render/ui'
import { targetHref } from '../shell/Nav'

/**
 * One table cell. Priority: html_expr, link, image, badge, plain text.
 * html_expr is shown as text unless escape === false; then the template itself is HTML, but the substituted
 * #COL# / &ITEM. values are still HTML-escaped (like a static region's raw_html). Values are never raw HTML.
 */
export function CellRenderer({ col, row, region }: { col: ColumnInfo; row: Record<string, unknown>; region?: string }) {
  const { ws, app, values, openTarget } = usePage()
  const v = row[col.name]
  const text = formatValue(v, col.format ?? '')

  if (col.html_expr) {
    if (col.escape === false) return <span dangerouslySetInnerHTML={{ __html: substitute(col.html_expr, values, row) }} />
    return <span>{substitute(col.html_expr, values, row, false)}</span>
  }
  if (col.link && isPrintUrl(col.link.url)) {
    const r = printUrl(ws, app, col.link.url, values, row)
    if (r.error) return <Anchor component="button" type="button" size="sm" onClick={() => notify(r.error, 'red')}>{text}</Anchor>
    return <Anchor href={r.href} target="_blank" rel="noopener noreferrer" size="sm">{text}</Anchor>
  }
  if (col.link) {
    const items = Object.fromEntries(Object.entries(col.link.items ?? {}).map(([k, t]) => [k, substitute(t, values, row, false)]))
    const href = targetHref(ws, app, { ...col.link, items })
    if (href !== undefined) {
      // Plain clicks go through openTarget so modal pages open as modals; the href keeps open-in-new-tab working.
      if (col.link.url !== undefined) return <Anchor href={href} size="sm">{text}</Anchor>
      const nav = { ...col.link, items }
      return (
        <Anchor component={Link} to={href} size="sm" onClick={(e: React.MouseEvent) => {
          if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
          e.preventDefault()
          void openTarget(nav, { region })
        }}>{text}</Anchor>
      )
    }
  }
  if (col.format === 'image') {
    if (!text) return null
    const src = /^(https?:|data:image\/|\/)/.test(text) ? text : `/api/w/${encodeURIComponent(ws)}/files/${encodeURIComponent(text)}`
    return <Image src={src} alt="" w={40} h={40} fit="cover" radius="sm" />
  }
  if (col.format === 'badge') return text ? <Badge variant="light">{text}</Badge> : null
  return <>{text}</>
}
