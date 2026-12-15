/** The places an item or button can sit in its region besides the body (position '' or unset). */
export const SLOT_POSITIONS = ['top_left', 'top_center', 'top_right', 'bottom_left', 'bottom_center', 'bottom_right'] as const
export type SlotPosition = (typeof SLOT_POSITIONS)[number]
export type SlotBar = 'top' | 'bottom'
export type SlotCell = 'left' | 'center' | 'right'
export const SLOT_CELLS: readonly SlotCell[] = ['left', 'center', 'right']

const known = new Set<string>(SLOT_POSITIONS)

/** The slot a position names, or null for the body (empty or unknown). */
export function slotOf(position: string | undefined): { bar: SlotBar; cell: SlotCell } | null {
  if (!position || !known.has(position)) return null
  const [bar, cell] = position.split('_') as [SlotBar, SlotCell]
  return { bar, cell }
}

/** True when the component sits in a slot bar rather than the region body. */
export const inSlot = (c: { position?: string }) => slotOf(c.position) !== null

/** Choices for a position picker: the body first, then the slots ("Top left" …). */
export const POSITION_CHOICES: { value: string; label: string }[] = [
  { value: '', label: 'Body (default)' },
  ...SLOT_POSITIONS.map((p) => ({ value: p, label: p[0].toUpperCase() + p.slice(1).replace('_', ' ') })),
]
