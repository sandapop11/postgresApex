// Importing this module registers every built-in region type.
import { registerRegion } from '../render/registry'
import { BreadcrumbRegion } from './BreadcrumbRegion'
import { StaticRegion } from './StaticRegion'

registerRegion('static', StaticRegion)
registerRegion('breadcrumb', BreadcrumbRegion)
