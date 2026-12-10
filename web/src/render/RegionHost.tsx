import { Alert, Grid } from '@mantine/core'
import type { ClientRegion } from '../api/types'
import { Buttons } from './Buttons'
import { RegionItems } from './ItemHost'
import { usePage } from './PageView'
import { RegionErrorBoundary } from './RegionErrorBoundary'
import { getRegion, regionRendersItems } from './registry'

/**
 * Renders one region via the registry, then (as its children) its items unless the region type lays them out
 * itself (form), its child regions nested in a grid, and its buttons. A region that throws while rendering shows
 * an error box in its place; the rest of the page keeps working.
 */
export function RegionHost({ region }: { region: ClientRegion }) {
  return <RegionErrorBoundary id={region.static_id}><RegionBody region={region} /></RegionErrorBoundary>
}

function RegionBody({ region }: { region: ClientRegion }) {
  const { page, hidden } = usePage()
  if (hidden.has(region.static_id)) return null
  const kids = page.regions.filter((r) => r.parent_static_id === region.static_id)
  const nested = (
    <>
      {!regionRendersItems(region.type) && <RegionItems region={region} />}
      {kids.length > 0 && (
        <Grid>
          {kids.map((k) => (
            <Grid.Col key={k.static_id} span={{ base: 12, md: k.col_span || 12 }}>
              <RegionHost region={k} />
            </Grid.Col>
          ))}
        </Grid>
      )}
      <Buttons region={region.static_id} />
    </>
  )
  const Comp = getRegion(region.type)
  if (!Comp) {
    return (
      <Alert color="yellow" title={`Unsupported region type: ${region.type}`}>
        Region {region.static_id} cannot be displayed.
        {nested}
      </Alert>
    )
  }
  return <Comp region={region}>{nested}</Comp>
}
