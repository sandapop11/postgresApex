import type { ReactNode } from 'react'
import { Group } from '@mantine/core'
import type { ClientButton, ClientItem, ClientRegion } from '../api/types'
import { PageButton } from './Buttons'
import { ItemHost } from './ItemHost'
import { usePage } from './PageView'
import { SLOT_CELLS, slotOf, type SlotBar, type SlotCell } from './slots'

type Entry = { seq: number; key: string; node: ReactNode }

const JUSTIFY: Record<SlotCell, string> = { left: 'flex-start', center: 'center', right: 'flex-end' }

/**
 * The bar above (top) or below (bottom) a region's content: three cells, left / center / right, holding the
 * region's items and buttons whose position names that slot, in seq order. Null when nothing visible sits in it.
 */
export function RegionSlotBar({ region, bar }: { region: ClientRegion; bar: SlotBar }) {
  const { page, hidden } = usePage()
  const id = region.static_id
  const cells: Record<SlotCell, Entry[]> = { left: [], center: [], right: [] }
  const add = (pos: string | undefined, e: Entry) => {
    const s = slotOf(pos)
    if (s?.bar === bar) cells[s.cell].push(e)
  }
  page.items
    .filter((i: ClientItem) => i.region_static_id === id && i.type !== 'hidden' && !hidden.has(i.name))
    .forEach((i) => add(i.position, { seq: i.seq, key: `i:${i.name}`, node: <ItemHost item={i} /> }))
  page.buttons
    .filter((b: ClientButton) => b.region_static_id === id && !hidden.has(b.static_id))
    .forEach((b) => add(b.position, { seq: b.seq, key: `b:${b.static_id}`, node: <PageButton button={b} /> }))
  if (SLOT_CELLS.every((c) => cells[c].length === 0)) return null
  return (
    <div
      data-testid={`slots-${bar}-${id}`}
      style={{
        display: 'grid', gridTemplateColumns: '1fr auto 1fr', alignItems: 'end', gap: 'var(--mantine-spacing-xs)',
        ...(bar === 'top' ? { marginBottom: 'var(--mantine-spacing-sm)' } : { marginTop: 'var(--mantine-spacing-md)' }),
      }}
    >
      {SLOT_CELLS.map((c) => (
        <Group key={c} data-testid={`slot-${bar}_${c}-${id}`} gap="xs" align="flex-end" justify={JUSTIFY[c]} wrap="wrap">
          {cells[c].sort((a, b) => a.seq - b.seq).map((e) => <div key={e.key}>{e.node}</div>)}
        </Group>
      ))}
    </div>
  )
}
