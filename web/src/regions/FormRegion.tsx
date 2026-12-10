import { Paper, Title } from '@mantine/core'
import { RegionItems } from '../render/ItemHost'
import type { RegionProps } from '../render/registry'

/** Lays out the region's items in a grid (settings.columns, default 2). Field errors show under each item. */
export function FormRegion({ region, children }: RegionProps) {
  return (
    <Paper withBorder p="md">
      {region.title && <Title order={4} mb="xs">{region.title}</Title>}
      <RegionItems region={region} />
      {children}
    </Paper>
  )
}
