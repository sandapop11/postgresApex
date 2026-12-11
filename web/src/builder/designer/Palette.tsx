import { useDraggable } from '@dnd-kit/core'
import { Button, Stack, Text } from '@mantine/core'
import { propertySchemas } from '../props/schema'
import type { Kind } from '../state/designer'
import type { DragData } from './Canvas'

type AddKind = Exclude<Kind, 'page'>
const GROUPS: { kind: AddKind; title: string; types: string[] }[] = [
  { kind: 'region', title: 'Regions', types: Object.keys(propertySchemas.region.byType) },
  { kind: 'item', title: 'Items', types: Object.keys(propertySchemas.item.byType) },
  { kind: 'button', title: 'Buttons', types: ['submit', 'redirect', 'da'] },
  { kind: 'process', title: 'Processes', types: Object.keys(propertySchemas.process.byType) },
  { kind: 'validation', title: 'Validations', types: Object.keys(propertySchemas.validation.byType) },
  { kind: 'computation', title: 'Computations', types: Object.keys(propertySchemas.computation.byType) },
  { kind: 'da', title: 'Dynamic actions (event)', types: Object.keys(propertySchemas.da.byType) },
]
// Only regions, items and buttons have a place on the canvas; the rest are added by click and live in the tree.
const DRAGGABLE: AddKind[] = ['region', 'item', 'button']

function Entry({ kind, type, onAdd }: { kind: AddKind; type: string; onAdd(kind: AddKind, type: string): void }) {
  const data: DragData = { from: 'palette', kind, type }
  const d = useDraggable({ id: `pal:${kind}:${type}`, data, disabled: !DRAGGABLE.includes(kind) })
  return (
    <Button
      ref={d.setNodeRef} {...d.listeners} {...d.attributes} size="compact-xs" variant="default" justify="flex-start"
      data-testid={`palette-${kind}-${type}`} onClick={() => onAdd(kind, type)}
    >
      {type}
    </Button>
  )
}

/** Component types by kind: drag a region/item/button onto the canvas, or click any entry to add it. */
export function Palette({ onAdd }: { onAdd(kind: AddKind, type: string): void }) {
  return (
    <Stack gap="sm">
      {GROUPS.map((g) => (
        <Stack key={g.kind} gap={2}>
          <Text size="xs" fw={700} tt="uppercase">{g.title}</Text>
          {g.types.map((t) => <Entry key={t} kind={g.kind} type={t} onAdd={onAdd} />)}
        </Stack>
      ))}
    </Stack>
  )
}
