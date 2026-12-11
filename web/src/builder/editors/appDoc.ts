import { useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError } from '../../api/client'
import { notify } from '../../render/ui'
import { useUnsavedGuard } from '../../shell/leaveGuard'
import { builderApi } from '../api'
import { BUILDER_APP_KEY } from '../PageListRegion'
import type { BuilderApp } from '../types'

/**
 * Editing state for a part of app.yaml (LOVs, navigation): a local draft seeded from GET app, the app.yaml hash it
 * holds (the save's base hash, replaced by each save's response), and the 409 (stale) / 422,400 (invalid) outcomes.
 */
export function useAppDoc<T>(pick: (app: BuilderApp) => T, persist: (draft: T, baseHash: string) => Promise<{ hash: string }>, what: string) {
  const qc = useQueryClient()
  const app = useQuery({ queryKey: BUILDER_APP_KEY, queryFn: builderApi.app, retry: false, refetchOnWindowFocus: false })
  const [draft, setDraftState] = useState<T | null>(null)
  const [dirty, setDirty] = useState(false)
  const [saving, setSaving] = useState(false)
  const [stale, setStale] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const hash = useRef('')
  const seeded = useRef(false)
  useUnsavedGuard(dirty)

  useEffect(() => {
    if (app.data && !seeded.current) {
      seeded.current = true
      hash.current = app.data.app_hash
      setDraftState(pick(app.data))
    }
  }, [app.data, pick])

  const setDraft = (v: T) => { setDraftState(v); setDirty(true) }

  const save = async (value: T): Promise<boolean> => {
    setSaving(true)
    setError(null)
    try {
      const r = await persist(value, hash.current)
      hash.current = r.hash
      setDraftState(value)
      setDirty(false)
      notify(`${what} saved`)
      void qc.invalidateQueries({ queryKey: BUILDER_APP_KEY })
      return true
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) setStale(true)
      else setError(e instanceof Error ? e.message : 'Save failed')
      return false
    } finally {
      setSaving(false)
    }
  }

  const reload = async () => {
    setStale(false)
    setError(null)
    const r = await app.refetch()
    if (r.data) {
      hash.current = r.data.app_hash
      setDraftState(pick(r.data))
      setDirty(false)
    }
  }

  return { app, draft, setDraft, dirty, saving, save, stale, dismissStale: () => setStale(false), error, dismissError: () => setError(null), reload }
}
