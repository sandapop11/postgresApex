import { Alert, Grid } from '@mantine/core'
import type { ClientRegion } from '../api/types'
import { Buttons } from './Buttons'
import { usePage } from './PageView'
import { getRegion } from './registry'

/** Renders one region via the registry, with its child regions nested in a grid and its buttons below. */
export function RegionHost({ region }: { region: ClientRegion }) {
  const { page, hidden } = usePage()
  if (hidden.has(region.static_id)) return null
  const kids = page.regions.filter((r) => r.parent_static_id === region.static_id)
  const nested = (
    <>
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
