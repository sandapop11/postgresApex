import { Anchor, Badge, Image } from '@mantine/core'
import { Link } from 'react-router-dom'
import type { ColumnInfo } from '../api/types'
import { formatValue } from '../format/format'
import { usePage } from '../render/PageView'
import { substitute } from '../render/template'
import { targetHref } from '../shell/Nav'

/**
 * One table cell. Priority: html_expr, link, image, badge, plain text.
 * html_expr is raw HTML only when escape === false; otherwise it is shown as text.
 */
export function CellRenderer({ col, row }: { col: ColumnInfo; row: Record<string, unknown> }) {
  const { ws, app, values } = usePage()
  const v = row[col.name]
  const text = formatValue(v, col.format ?? '')

  if (col.html_expr) {
    if (col.escape === false) return <span dangerouslySetInnerHTML={{ __html: substitute(col.html_expr, values, row, false) }} />
    return <span>{substitute(col.html_expr, values, row, false)}</span>
  }
  if (col.link) {
    const items = Object.fromEntries(Object.entries(col.link.items ?? {}).map(([k, t]) => [k, substitute(t, values, row, false)]))
    const href = targetHref(ws, app, { ...col.link, items })
    if (href !== undefined) {
      // Modal targets open as modals in Task 15; plain navigation for now.
      return col.link.url !== undefined
        ? <Anchor href={href} size="sm">{text}</Anchor>
        : <Anchor component={Link} to={href} size="sm">{text}</Anchor>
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
