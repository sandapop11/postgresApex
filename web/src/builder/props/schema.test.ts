import { expect, it } from 'vitest'
import '../../regions'
import '../../items'
import { registeredItemTypes, registeredRegionTypes } from '../../render/registry'
import { propertySchemas } from './schema'

it('every registered region and item type has a schema', () => {
  const regions = registeredRegionTypes().filter((t) => !t.startsWith('builder_'))
  const items = registeredItemTypes().filter((t) => !t.startsWith('builder_'))
  expect(regions.length).toBeGreaterThan(0)
  expect(items.length).toBeGreaterThan(0)
  for (const t of regions) expect(propertySchemas.region.byType, `region ${t}`).toHaveProperty(t)
  for (const t of items) expect(propertySchemas.item.byType, `item ${t}`).toHaveProperty(t)
  const regionTypes = propertySchemas.region.common.find((x) => x.key === 'type')!.options
  expect(regionTypes).toEqual(expect.arrayContaining(regions))
  expect(propertySchemas.item.common.find((x) => x.key === 'type')!.options).toEqual(expect.arrayContaining(items))
})

it('declares the span/new_row fields and a schema for every kind', () => {
  expect(propertySchemas.item.common).toEqual(expect.arrayContaining([
    expect.objectContaining({ key: 'col_span', kind: 'span' }),
    expect.objectContaining({ key: 'new_row', kind: 'bool' }),
  ]))
  expect(propertySchemas.region.common).toEqual(expect.arrayContaining([
    expect.objectContaining({ key: 'col_span', kind: 'span' }),
    expect.objectContaining({ key: 'columns', inSettings: true }),
  ]))
  for (const k of ['page', 'region', 'item', 'button', 'process', 'validation', 'computation', 'da'] as const) {
    expect(propertySchemas[k].common.length).toBeGreaterThan(0)
  }
})

it('pins the button action and computation type options to the DB check constraints', () => {
  const opts = (k: 'button' | 'computation', key: string) => propertySchemas[k].common.find((x) => x.key === key)!.options
  expect(opts('button', 'action')).toEqual(['submit', 'redirect', 'da'])
  expect(opts('computation', 'type')).toEqual(['static', 'sql'])
})
