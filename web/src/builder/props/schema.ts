import type { Kind } from '../state/designer'
import { regionCommon, regionByType } from './regions'
import { itemCommon, itemByType } from './items'
import { buttonCommon, computationCommon, computationByType, daByEvent, daCommon, pageCommon, processCommon, processByType, validationByType, validationCommon } from './components'
import type { KindSchema } from './fields'

export type { Field, FieldKind, KindSchema } from './fields'

/** Editable properties per component kind: `common` for every component of the kind, `byType` by its type (DA: event). */
export const propertySchemas: Record<Kind, KindSchema> = {
  page: { common: pageCommon, byType: {} },
  region: { common: regionCommon, byType: regionByType },
  item: { common: itemCommon, byType: itemByType },
  button: { common: buttonCommon, byType: {} },
  process: { common: processCommon, byType: processByType },
  validation: { common: validationCommon, byType: validationByType },
  computation: { common: computationCommon, byType: computationByType },
  da: { common: daCommon, byType: daByEvent },
}
