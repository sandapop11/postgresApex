// Importing this module registers every built-in region type.
import { registerRegion } from '../render/registry'
import { BreadcrumbRegion } from './BreadcrumbRegion'
import { ChartRegion } from './ChartRegion'
import { FormRegion } from './FormRegion'
import { GridRegion } from './GridRegion'
import { JsonFormRegion } from './JsonFormRegion'
import { ReportRegion } from './ReportRegion'
import { StaticRegion } from './StaticRegion'

registerRegion('static', StaticRegion)
registerRegion('breadcrumb', BreadcrumbRegion)
registerRegion('form', FormRegion, { rendersItems: true })
registerRegion('report', ReportRegion)
registerRegion('grid', GridRegion)
registerRegion('chart', ChartRegion)
registerRegion('json_form', JsonFormRegion)
