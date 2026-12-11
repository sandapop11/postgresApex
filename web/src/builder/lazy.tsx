import { lazy, Suspense, type ComponentType } from 'react'
import { Loader } from '@mantine/core'
import type { RegionProps } from '../render/registry'

/** A region component loaded on first use, so the builder's code stays out of the main bundle. */
export function lazyRegion(load: () => Promise<{ default: ComponentType<RegionProps> }>): ComponentType<RegionProps> {
  const C = lazy(load)
  return function LazyRegion(props: RegionProps) {
    return <Suspense fallback={<Loader size="sm" />}><C {...props} /></Suspense>
  }
}
