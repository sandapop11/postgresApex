import { Alert, Grid, Input, Stack } from '@mantine/core'
import type { ClientItem, ClientRegion } from '../api/types'
import { layoutItems } from './itemLayout'
import { usePage } from './PageView'
import { getItem } from './registry'
import { inSlot } from './slots'

// These render their own label next to the control.
const INLINE_LABEL = new Set(['checkbox', 'switch'])

/** Renders one item via the registry with its label, required marker and field errors. */
export function ItemHost({ item }: { item: ClientItem }) {
  const { hidden, errors } = usePage()
  if (item.type === 'hidden' || hidden.has(item.name)) return null
  const Comp = getItem(item.type)
  if (!Comp) {
    return (
      <Alert color="yellow" title={`Unsupported item type: ${item.type}`}>
        Item {item.name} cannot be displayed.
      </Alert>
    )
  }
  const msgs = errors.filter((e) => e.item.toUpperCase() === item.name.toUpperCase()).map((e) => e.message)
  const error = msgs.length ? msgs.join(' ') : undefined
  const inline = INLINE_LABEL.has(item.type)
  return (
    <Input.Wrapper id={item.name} label={inline ? undefined : item.label} withAsterisk={!!item.required && !inline} error={error}>
      <Comp item={item} />
    </Input.Wrapper>
  )
}

/**
 * The body items of one region in a grid (region settings.columns, default 2); null when it has none to show.
 * Items with a slot position render in RegionSlotBar instead.
 */
export function RegionItems({ region }: { region: ClientRegion }) {
  const { page, hidden } = usePage()
  const items = page.items
    .filter((i) => i.region_static_id === region.static_id && i.type !== 'hidden' && !hidden.has(i.name) && !inSlot(i))
    .sort((a, b) => a.seq - b.seq)
  if (items.length === 0) return null
  const n = Number(region.settings.columns)
  const cols = Number.isInteger(n) && n >= 1 ? n : 2
  // One Grid per row. The Stack keeps rows apart by the column gutter (md), as the single SimpleGrid did before
  // rows existed: a Grid's negative margins would otherwise collapse across rows and halve the gap.
  return (
    <Stack gap="md">
      {layoutItems(items, cols).map((row, r) => (
        <Grid key={r}>
          {row.map(({ item, span }) => (
            <Grid.Col key={item.name} span={{ base: 12, sm: span }}>
              <ItemHost item={item} />
            </Grid.Col>
          ))}
        </Grid>
      ))}
    </Stack>
  )
}
