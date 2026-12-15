import { useDndContext, useDraggable, useDroppable, type Active, type CollisionDetection, type Over, pointerWithin } from '@dnd-kit/core'
import type { CSSProperties, Dispatch, ReactNode } from 'react'
import { Box, Group, Text } from '@mantine/core'
import { layoutItems } from '../../render/itemLayout'
import { POSITION_CHOICES, SLOT_CELLS, slotOf, type SlotBar } from '../../render/slots'
import type { DesignerAction, Kind, Sel } from '../state/designer'
import type { Button, Item, Page, Region } from '../types'

/** What a drag carries: a palette entry (creates) or an existing canvas component (moves). */
export type DragData =
  | { from: 'palette'; kind: Exclude<Kind, 'page'>; type: string }
  | { from: 'canvas'; kind: 'region' | 'item' | 'button'; id: string }
/**
 * Where a drop lands: inside `regionId` ('' = page root) at `index` (omitted = end); for items and buttons, in the
 * region slot `position` (omitted = the body).
 */
export interface DropData {
  regionId: string
  index?: number
  /** Kind of the component the target stands for (its index counts siblings of that kind in the same slot). */
  kind?: 'region' | 'item' | 'button'
  position?: string
}

const bySeq = <T extends { seq?: number }>(a: T, b: T) => (a.seq ?? 0) - (b.seq ?? 0)

/**
 * Translates a finished drag into a designer action (or null when the drop is not allowed). An index is only
 * meaningful among same-kind siblings, so a drop on a component of another kind appends. An item or button takes
 * the slot position of the target ('' = the body).
 */
export function dropAction(active: Active | null, over: Over | null): DesignerAction | null {
  const drag = active?.data.current as DragData | undefined
  const drop = over?.data.current as DropData | undefined
  if (!drag || !drop) return null
  const kind = drag.kind
  if (drag.from === 'palette' && kind !== 'region' && kind !== 'item' && kind !== 'button') return null
  if (kind !== 'region' && !drop.regionId) return null
  const index = drop.kind === kind ? drop.index : undefined
  const position = kind === 'region' ? undefined : drop.position ?? ''
  if (drag.from === 'palette') {
    return {
      type: 'add', kind: kind as 'region' | 'item' | 'button', componentType: drag.type,
      ...(drop.regionId ? { regionId: drop.regionId } : {}), index, ...(position ? { position } : {}),
    }
  }
  return { type: 'move', kind: drag.kind, id: drag.id, regionId: drop.regionId, index: index ?? 9999, ...(position === undefined ? {} : { position }) }
}

/** Pointer-based, innermost droppable first (regions nest, so the default "largest overlap" picks the wrong one). */
export const innermostCollision: CollisionDetection = (args) => {
  const area = (id: string | number) => {
    const r = args.droppableRects.get(id)
    return r ? r.width * r.height : Infinity
  }
  return pointerWithin(args).sort((a, b) => area(a.id) - area(b.id))
}

interface Ctx {
  page: Page
  selected: Sel | null
  select: (sel: Sel) => void
  /** An item or button is being dragged: every region shows its slot bars as drop targets. */
  placing: boolean
}

function useBox(id: string, drag: DragData, drop: DropData) {
  const d = useDraggable({ id: `cmp:${id}`, data: drag })
  const o = useDroppable({ id: `drop:${id}`, data: drop })
  const ref = (el: HTMLElement | null) => { d.setNodeRef(el); o.setNodeRef(el) }
  return { ref, dragProps: { ...d.listeners, ...d.attributes }, dragging: d.isDragging, over: o.isOver }
}

const outline = (selected: boolean, over: boolean, dragging: boolean): CSSProperties => ({
  outline: selected ? '2px solid var(--mantine-color-blue-6)' : over ? '2px dashed var(--mantine-color-blue-4)' : '1px solid var(--mantine-color-gray-4)',
  opacity: dragging ? 0.4 : 1,
  cursor: 'pointer',
})

/** An item: in the body grid (span, first) or, without span, inline in a slot. */
function ItemBox({ item, span, first, index, ctx }: { item: Item; span?: number; first?: boolean; index: number; ctx: Ctx }) {
  const regionId = item.region_static_id ?? ''
  const b = useBox(`item:${item.name}`, { from: 'canvas', kind: 'item', id: item.name }, { regionId, index, kind: 'item', position: item.position ?? '' })
  const selected = ctx.selected?.kind === 'item' && ctx.selected.id === item.name
  return (
    <Box
      ref={b.ref} {...b.dragProps} data-testid={`item-${item.name}`} data-span={span} data-selected={selected}
      p={4} bg="white" style={{ ...outline(selected, b.over, b.dragging), ...(span ? { gridColumn: first ? `1 / span ${span}` : `span ${span}` } : {}) }}
      onClick={(e) => { e.stopPropagation(); ctx.select({ kind: 'item', id: item.name }) }}
    >
      <Text size="xs" fw={600} truncate>{item.label || item.name}</Text>
      <Text size="xs" c="dimmed" truncate>{item.type}</Text>
    </Box>
  )
}

function ButtonBox({ button, index, ctx }: { button: Button; index: number; ctx: Ctx }) {
  const b = useBox(`button:${button.static_id}`, { from: 'canvas', kind: 'button', id: button.static_id },
    { regionId: button.region_static_id ?? '', index, kind: 'button', position: button.position ?? '' })
  const selected = ctx.selected?.kind === 'button' && ctx.selected.id === button.static_id
  return (
    <Box
      ref={b.ref} {...b.dragProps} data-testid={`button-${button.static_id}`} data-selected={selected}
      px="xs" py={2} bg="gray.1" style={outline(selected, b.over, b.dragging)}
      onClick={(e) => { e.stopPropagation(); ctx.select({ kind: 'button', id: button.static_id }) }}
    >
      <Text size="xs">{button.label || button.static_id}</Text>
    </Box>
  )
}

function Grid({ children }: { children: ReactNode }) {
  return <div style={{ display: 'grid', gridTemplateColumns: 'repeat(12, 1fr)', gap: 6 }}>{children}</div>
}

const LABEL = Object.fromEntries(POSITION_CHOICES.map((c) => [c.value, c.label]))

/** One slot cell: a drop target for items and buttons, showing its own components in seq order. */
function SlotZone({ regionId, position, items, buttons, ctx }: { regionId: string; position: string; items: Item[]; buttons: Button[]; ctx: Ctx }) {
  const o = useDroppable({ id: `drop:slot:${regionId}:${position}`, data: { regionId, position } satisfies DropData })
  const cell = position.split('_')[1]
  const empty = items.length === 0 && buttons.length === 0
  return (
    <Group
      ref={o.setNodeRef} data-testid={`slot-${position}-${regionId}`} gap={4} p={2} mih={24} wrap="wrap"
      justify={cell === 'left' ? 'flex-start' : cell === 'center' ? 'center' : 'flex-end'}
      style={{
        border: `1px dashed var(--mantine-color-${o.isOver ? 'blue-5' : 'gray-4'})`, borderRadius: 4,
        background: o.isOver ? 'var(--mantine-color-blue-0)' : undefined,
      }}
    >
      {empty && <Text size="xs" c="dimmed">{LABEL[position]}</Text>}
      {items.map((i, n) => <ItemBox key={i.name} item={i} index={n} ctx={ctx} />)}
      {buttons.map((x, n) => <ButtonBox key={x.static_id} button={x} index={n} ctx={ctx} />)}
    </Group>
  )
}

/** The bar of three slot cells above (top) or below (bottom) a region's body. */
function SlotBar({ regionId, bar, items, buttons, ctx }: { regionId: string; bar: SlotBar; items: Item[]; buttons: Button[]; ctx: Ctx }) {
  const at = (c: { position?: string }, cell: string) => {
    const s = slotOf(c.position)
    return s?.bar === bar && s.cell === cell
  }
  return (
    <div data-testid={`slots-${bar}-${regionId}`} style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 4, margin: '4px 0' }}>
      {SLOT_CELLS.map((cell) => (
        <SlotZone key={cell} regionId={regionId} position={`${bar}_${cell}`} ctx={ctx}
          items={items.filter((i) => at(i, cell))} buttons={buttons.filter((x) => at(x, cell))} />
      ))}
    </div>
  )
}

function RegionBox({ region, ctx }: { region: Region; ctx: Ctx }) {
  const { page } = ctx
  const id = region.static_id
  const b = useBox(`region:${id}`, { from: 'canvas', kind: 'region', id }, { regionId: id })
  const selected = ctx.selected?.kind === 'region' && ctx.selected.id === id
  const span = region.col_span || 12
  const allItems = (page.items ?? []).filter((i) => i.region_static_id === id).sort(bySeq)
  const allButtons = (page.buttons ?? []).filter((x) => x.region_static_id === id).sort(bySeq)
  const items = allItems.filter((i) => !slotOf(i.position))
  const index = new Map(items.map((i, n) => [i, n]))
  const columns = Number((region.settings as { columns?: unknown } | undefined)?.columns) || 2
  const buttons = allButtons.filter((x) => !slotOf(x.position))
  // A bar shows when something sits in it, when the region is selected, or while an item or button is dragged.
  const showBar = (bar: SlotBar) =>
    selected || ctx.placing || [...allItems, ...allButtons].some((c) => slotOf(c.position)?.bar === bar)
  const children = (page.regions ?? []).filter((r) => r.parent_static_id === id).sort(bySeq)
  return (
    <Box
      ref={b.ref} data-testid={`region-${id}`} data-span={span} data-selected={selected}
      p="xs" bg="gray.0" style={{ ...outline(selected, b.over, b.dragging), gridColumn: `span ${span}` }}
      onClick={(e) => { e.stopPropagation(); ctx.select({ kind: 'region', id }) }}
    >
      <Group gap="xs" mb={4} {...b.dragProps} style={{ cursor: 'grab' }}>
        <Text size="xs" fw={700}>{region.title || id}</Text>
        <Text size="xs" c="dimmed">{region.type}</Text>
      </Group>
      {showBar('top') && <SlotBar regionId={id} bar="top" items={allItems} buttons={allButtons} ctx={ctx} />}
      {items.length > 0 && (
        <Grid>
          {layoutItems(items, columns).flatMap((row) =>
            row.map(({ item, span: s }, n) => <ItemBox key={item.name} item={item} span={s} first={n === 0} index={index.get(item)!} ctx={ctx} />),
          )}
        </Grid>
      )}
      {children.length > 0 && <Grid>{children.map((r) => <RegionBox key={r.static_id} region={r} ctx={ctx} />)}</Grid>}
      {buttons.length > 0 && (
        <Group gap={4} mt={6} data-testid={`buttons-${id}`}>
          {buttons.map((x, n) => <ButtonBox key={x.static_id} button={x} index={n} ctx={ctx} />)}
        </Group>
      )}
      {showBar('bottom') && <SlotBar regionId={id} bar="bottom" items={allItems} buttons={allButtons} ctx={ctx} />}
    </Box>
  )
}

/**
 * The page as boxes: regions in a 12-column grid, items laid out by layoutItems, buttons in a strip at the region's
 * bottom, and the slot bars (top/bottom × left/center/right) above and below each region's body.
 */
export function Canvas({ page, selected, dispatch }: { page: Page; selected: Sel | null; dispatch: Dispatch<DesignerAction> }) {
  const root = useDroppable({ id: 'drop:root', data: { regionId: '' } satisfies DropData })
  const dragKind = (useDndContext().active?.data.current as DragData | undefined)?.kind
  const ctx: Ctx = { page, selected, select: (sel) => dispatch({ type: 'select', sel }), placing: dragKind === 'item' || dragKind === 'button' }
  const top = (page.regions ?? []).filter((r) => !r.parent_static_id).sort(bySeq)
  return (
    <Box
      ref={root.setNodeRef} data-testid="canvas" p="xs" mih={300}
      style={root.isOver ? { background: 'var(--mantine-color-blue-0)' } : undefined}
      onClick={() => dispatch({ type: 'select', sel: { kind: 'page', id: '' } })}
    >
      <Grid>{top.map((r) => <RegionBox key={r.static_id} region={r} ctx={ctx} />)}</Grid>
      {top.length === 0 && <Text c="dimmed" size="sm">Drag a region from the palette here.</Text>}
    </Box>
  )
}
