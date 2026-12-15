import type { ComponentType } from 'react'
import type { ClientItem, ClientRegion } from '../api/types'

export interface RegionProps {
  region: ClientRegion
  /** Rendered child regions (those with parent_static_id = this region). */
  children?: React.ReactNode
  /** The region's top slot bar (items and buttons positioned top_left/center/right); render it under the title. */
  top?: React.ReactNode
}
export interface ItemProps {
  item: ClientItem
}

const regions = new Map<string, ComponentType<RegionProps>>()
const ownItems = new Set<string>()
const items = new Map<string, ComponentType<ItemProps>>()

/** rendersItems: the region lays out its own items; otherwise RegionHost renders them below the region content. */
export const registerRegion = (type: string, c: ComponentType<RegionProps>, opts: { rendersItems?: boolean } = {}): void => {
  regions.set(type, c)
  if (opts.rendersItems) ownItems.add(type)
  else ownItems.delete(type)
}
export const regionRendersItems = (type: string) => ownItems.has(type)
export const registerItem = (type: string, c: ComponentType<ItemProps>): void => { items.set(type, c) }
export const getRegion = (type: string) => regions.get(type)
export const getItem = (type: string) => items.get(type)
export const registeredRegionTypes = (): string[] => [...regions.keys()]
export const registeredItemTypes = (): string[] => [...items.keys()]
