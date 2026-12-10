import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { getRegionData } from '../api/client'
import type { ClientRegion, RegionDataRequest } from '../api/types'
import { usePage } from '../render/PageView'

/** Region rows via TanStack Query under ['region', ws, app, page, id, req], so refreshRegion(id) invalidates it. */
export function useRegionData(region: ClientRegion, req: Partial<RegionDataRequest>) {
  const { ws, app, pageNo, values } = usePage()
  const full = { items: values, ...req }
  return useQuery({
    queryKey: ['region', ws, app, String(pageNo), region.static_id, full],
    queryFn: () => getRegionData(ws, app, pageNo, region.static_id, full),
    placeholderData: keepPreviousData,
    retry: false,
  })
}

export function pageSizeOf(region: ClientRegion): number {
  const n = Number(region.settings.page_size)
  return Number.isInteger(n) && n > 0 ? Math.min(n, 1000) : 25
}
