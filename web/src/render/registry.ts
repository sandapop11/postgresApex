import type { ComponentType } from 'react'
import type { ClientItem, ClientRegion } from '../api/types'

export interface RegionProps {
  region: ClientRegion
  /** Rendered child regions (those with parent_static_id = this region). */
  children?: React.ReactNode
}
export interface ItemProps {
  item: ClientItem
}

const regions = new Map<string, ComponentType<RegionProps>>()
const items = new Map<string, ComponentType<ItemProps>>()

export const registerRegion = (type: string, c: ComponentType<RegionProps>): void => { regions.set(type, c) }
export const registerItem = (type: string, c: ComponentType<ItemProps>): void => { items.set(type, c) }
export const getRegion = (type: string) => regions.get(type)
export const getItem = (type: string) => items.get(type)
