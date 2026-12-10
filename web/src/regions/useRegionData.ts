import { useEffect, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { getRegionData } from '../api/client'
import type { ClientRegion, RegionDataRequest } from '../api/types'
import { regionKey, usePage } from '../render/PageView'

type RegionReq = Omit<Partial<RegionDataRequest>, 'items'>

/**
 * Region rows via TanStack Query under ['region', ws, app, page, id, {paging/sort/filter, instance}].
 * Item values are not part of the key (APEX model): they are read at fetch time, so typing in an item never
 * refetches; the region reloads on page load, on refreshRegion(id) (DA refresh, dialog_closed, submit refresh)
 * and when its own paging/sort/filter changes.
 */
export function useRegionData(region: ClientRegion, req: RegionReq) {
  const { ws, app, pageNo, getValues, instance } = usePage()
  return useQuery({
    queryKey: [...regionKey(ws, app, pageNo, region.static_id), { ...req, instance }],
    queryFn: () => getRegionData(ws, app, pageNo, region.static_id, { ...req, items: getValues() }),
    placeholderData: keepPreviousData,
    refetchOnWindowFocus: false,
    retry: false,
  })
}

/**
 * useRegionData with server paging. The 1-based page index goes back to 1 when the region is refreshed, and is
 * clamped to the last page when a (non-placeholder) result has fewer rows than the current page needs.
 */
export function usePagedRegionData(region: ClientRegion, size: number, req: Omit<RegionReq, 'offset' | 'limit'> = {}) {
  const { onRefresh } = usePage()
  const [pageIdx, setPageIdx] = useState(1)
  const cur = useRef(pageIdx)
  cur.current = pageIdx
  // Synchronous, so the invalidation that follows refetches page 1 rather than the old page.
  useEffect(() => onRefresh(region.static_id, () => {
    if (cur.current !== 1) flushSync(() => setPageIdx(1))
  }), [onRefresh, region.static_id])
  const q = useRegionData(region, { ...req, offset: (pageIdx - 1) * size, limit: size })
  const pages = q.data ? Math.max(1, Math.ceil(q.data.total / size)) : 1
  useEffect(() => {
    if (q.data && !q.isPlaceholderData && pageIdx > pages) setPageIdx(pages)
  }, [q.data, q.isPlaceholderData, pageIdx, pages])
  return { ...q, pageIdx, setPageIdx, pages }
}

export function pageSizeOf(region: ClientRegion): number {
  const n = Number(region.settings.page_size)
  return Number.isInteger(n) && n > 0 ? Math.min(n, 1000) : 25
}
