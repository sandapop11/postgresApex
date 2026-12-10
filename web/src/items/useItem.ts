import { useCallback, useEffect, useRef, useState } from 'react'
import { getLov } from '../api/client'
import type { ClientItem, LOVRow } from '../api/types'
import { usePage } from '../render/PageView'

/** Value/disabled state of one item, bound to the page store. */
export function useItem(item: ClientItem) {
  const { values, setValue, disabled } = usePage()
  const value = values[item.name] ?? ''
  const set = useCallback((v: string) => setValue(item.name, v), [setValue, item.name])
  return { value, set, disabled: disabled.has(item.name) }
}

/** settings.parent_items as a list of upper-cased item names (accepts an array or a comma-separated string). */
export function parentItems(item: ClientItem): string[] {
  const p = item.settings.parent_items
  const raw = Array.isArray(p) ? p.map(String) : typeof p === 'string' ? p.split(/[,:]/) : []
  return raw.map((s) => s.trim().toUpperCase()).filter(Boolean)
}

export const splitMulti = (v: string): string[] => (v === '' ? [] : v.split(':'))
export const joinMulti = (v: string[]): string => v.join(':')

/**
 * Options for select/radio/checkbox_group/multi_select: the static page lov when there are no parent items,
 * otherwise getLov, re-fetched (and the own value cleared) whenever a parent item value changes.
 */
export const errText = (e: unknown): string => (e instanceof Error ? e.message : 'Could not load list of values')

export function useLovOptions(item: ClientItem): { rows: LOVRow[]; loading: boolean; error: string } {
  const { ws, app, pageNo, values, setValue } = usePage()
  const parents = parentItems(item)
  const parentVals = parents.map((p) => values[p] ?? '')
  const sig = JSON.stringify(parentVals)
  const isStatic = !!item.lov && parents.length === 0
  const [rows, setRows] = useState<LOVRow[]>(item.lov ?? [])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const prevSig = useRef(sig)

  useEffect(() => {
    if (isStatic || !item.lov_name) return
    if (prevSig.current !== sig) { prevSig.current = sig; setValue(item.name, '') }
    let live = true
    const bind: Record<string, string> = {}
    parents.forEach((p, i) => { bind[p] = parentVals[i] })
    setLoading(true)
    setError('')
    getLov(ws, app, pageNo, item.name, { items: bind, limit: 500 })
      .then((r) => { if (live) setRows(r.rows) })
      .catch((e) => { if (live) { setRows([]); setError(errText(e)) } })
      .finally(() => { if (live) setLoading(false) })
    return () => { live = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ws, app, pageNo, item.name, item.lov_name, isStatic, sig])

  return { rows: isStatic ? item.lov! : rows, loading, error }
}
