import { Paper, Title } from '@mantine/core'
import { usePage } from '../render/PageView'
import { substitute } from '../render/template'
import type { RegionProps } from '../render/registry'

/** settings: { template, raw_html }. raw_html renders the template as HTML (item values escaped). */
export function StaticRegion({ region, children }: RegionProps) {
  const { values } = usePage()
  const tpl = String(region.settings.template ?? '')
  const raw = region.settings.raw_html === true
  return (
    <Paper withBorder p="md">
      {region.title && <Title order={4} mb="xs">{region.title}</Title>}
      {raw
        ? <div dangerouslySetInnerHTML={{ __html: substitute(tpl, values) }} />
        : <div style={{ whiteSpace: 'pre-wrap' }}>{substitute(tpl, values, undefined, false)}</div>}
      {children}
    </Paper>
  )
}
