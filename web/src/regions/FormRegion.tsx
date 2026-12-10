import { Paper, SimpleGrid, Title } from '@mantine/core'
import { ItemHost } from '../render/ItemHost'
import { usePage } from '../render/PageView'
import type { RegionProps } from '../render/registry'

/** Lays out the region's items in a grid (settings.columns, default 2). Field errors show under each item. */
export function FormRegion({ region, children }: RegionProps) {
  const { page } = usePage()
  const items = page.items.filter((i) => i.region_static_id === region.static_id).sort((a, b) => a.seq - b.seq)
  const n = Number(region.settings.columns)
  const cols = Number.isInteger(n) && n >= 1 ? n : 2
  return (
    <Paper withBorder p="md">
      {region.title && <Title order={4} mb="xs">{region.title}</Title>}
      <SimpleGrid cols={{ base: 1, sm: cols }}>
        {items.map((i) => <ItemHost key={i.name} item={i} />)}
      </SimpleGrid>
      {children}
    </Paper>
  )
}
