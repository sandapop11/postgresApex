import { useDraggable } from '@dnd-kit/core'
import { Button, Group, Stack, Tabs, Text } from '@mantine/core'
import { propertySchemas } from '../props/schema'
import type { Kind } from '../state/designer'
import type { DragData } from './Canvas'
import { TypeIcon } from './paletteIcons'

type AddKind = Exclude<Kind, 'page'>
type PaletteGroup = { kind: AddKind; title: string; types: string[] }
const types = (k: keyof typeof propertySchemas) => Object.keys(propertySchemas[k].byType)

/** Palette tabs: regions and items are dragged onto the canvas; everything a page does lives under Actions. */
const TABS: { value: string; label: string; groups: PaletteGroup[] }[] = [
  { value: 'region', label: 'Regions', groups: [{ kind: 'region', title: 'Regions', types: types('region') }] },
  { value: 'item', label: 'Items', groups: [{ kind: 'item', title: 'Items', types: types('item') }] },
  {
    value: 'action', label: 'Actions', groups: [
      { kind: 'button', title: 'Buttons', types: ['submit', 'redirect', 'da'] },
      { kind: 'process', title: 'Processes', types: types('process') },
      { kind: 'validation', title: 'Validations', types: types('validation') },
      { kind: 'computation', title: 'Computations', types: types('computation') },
      { kind: 'da', title: 'Dynamic actions (event)', types: types('da') },
    ],
  },
]
// Only regions, items and buttons have a place on the canvas; the rest are added by click and live in the tree.
const DRAGGABLE: AddKind[] = ['region', 'item', 'button']

function Entry({ kind, type, onAdd }: { kind: AddKind; type: string; onAdd(kind: AddKind, type: string): void }) {
  const data: DragData = { from: 'palette', kind, type }
  const d = useDraggable({ id: `pal:${kind}:${type}`, data, disabled: !DRAGGABLE.includes(kind) })
  if (kind === 'region' || kind === 'item') {
    // A tile: the type's icon over its name.
    return (
      <Button
        ref={d.setNodeRef} {...d.listeners} {...d.attributes} variant="default" w={88} h={58} px={4}
        styles={{ label: { flexDirection: 'column', gap: 4, whiteSpace: 'normal', textAlign: 'center', lineHeight: 1.1 } }}
        data-testid={`palette-${kind}-${type}`} onClick={() => onAdd(kind, type)} title={`${kind}: ${type}`}
      >
        <TypeIcon kind={kind} type={type} />
        <Text span size="xs" fw={500}>{type.replace(/_/g, ' ')}</Text>
      </Button>
    )
  }
  return (
    <Button
      ref={d.setNodeRef} {...d.listeners} {...d.attributes} size="compact-xs" variant="default"
      data-testid={`palette-${kind}-${type}`} onClick={() => onAdd(kind, type)}
    >
      {type}
    </Button>
  )
}

/** Component types in tabs (Regions / Items / Actions): drag a region, item or button onto the canvas, or click any entry to add it. */
export function Palette({ onAdd }: { onAdd(kind: AddKind, type: string): void }) {
  return (
    <Tabs defaultValue="region" keepMounted={false}>
      <Tabs.List>
        {TABS.map((t) => <Tabs.Tab key={t.value} value={t.value} data-testid={`palette-tab-${t.value}`}>{t.label}</Tabs.Tab>)}
      </Tabs.List>
      {TABS.map((t) => (
        <Tabs.Panel key={t.value} value={t.value} pt="xs">
          <Stack gap={6}>
            {t.groups.map((g) => (
              <Stack key={g.kind} gap={2}>
                {t.groups.length > 1 && <Text size="xs" fw={700} tt="uppercase">{g.title}</Text>}
                <Group gap={4}>
                  {g.types.map((ty) => <Entry key={ty} kind={g.kind} type={ty} onAdd={onAdd} />)}
                </Group>
              </Stack>
            ))}
          </Stack>
        </Tabs.Panel>
      ))}
    </Tabs>
  )
}
