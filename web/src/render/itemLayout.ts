/**
 * Splits items into grid rows on a 12-column grid. An item's width is its
 * col_span, or max(1, floor(12 / columns)) when unset (0). A row breaks when the
 * next item does not fit or has new_row set; input order is kept.
 */
export function layoutItems<T extends { col_span?: number; new_row?: boolean }>(
  items: T[],
  columns: number,
): { item: T; span: number }[][] {
  const dflt = Math.max(1, Math.floor(12 / columns))
  const rows: { item: T; span: number }[][] = []
  let used = 0
  for (const item of items) {
    const span = item.col_span || dflt
    const cur = rows[rows.length - 1]
    if (!cur || item.new_row || used + span > 12) {
      rows.push([{ item, span }])
      used = span
    } else {
      cur.push({ item, span })
      used += span
    }
  }
  return rows
}
