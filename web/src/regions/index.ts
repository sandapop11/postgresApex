// Importing this module registers every built-in region type.
import { registerRegion } from '../render/registry'
import { lazyRegion } from '../builder/lazy'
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

// Builder regions load on first use (see src/builder).
registerRegion('builder_page_list', lazyRegion(() => import('../builder/PageListRegion')))
registerRegion('builder_page_designer', lazyRegion(() => import('../builder/designer/PageDesigner')))
registerRegion('builder_lov_editor', lazyRegion(() => import('../builder/editors/LovEditor')))
registerRegion('builder_nav_editor', lazyRegion(() => import('../builder/editors/NavEditor')))
registerRegion('builder_static_files', lazyRegion(() => import('../builder/editors/StaticFilesEditor')))
registerRegion('builder_app_attributes', lazyRegion(() => import('../builder/editors/AppAttributesEditor')))
registerRegion('builder_theme', lazyRegion(() => import('../builder/editors/ThemeEditor')))
registerRegion('builder_create_page', lazyRegion(() => import('../builder/wizard/CreatePage')))
registerRegion('builder_yaml_editor', lazyRegion(() => import('../builder/editors/YamlEditor')))
