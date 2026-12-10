import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react'
import { Alert, Grid, Loader, Title } from '@mantine/core'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useParams, useSearchParams } from 'react-router-dom'
import { getPage, submitPage } from '../api/client'
import type { ClientPage, FieldError, SubmitResult } from '../api/types'
import { RegionHost } from './RegionHost'

export interface PageStore {
  ws: string
  app: string
  pageNo: number
  page: ClientPage
  values: Record<string, string>
  setValue: (name: string, value: string) => void
  hidden: ReadonlySet<string>
  disabled: ReadonlySet<string>
  setHidden: (name: string, on: boolean) => void
  setDisabled: (name: string, on: boolean) => void
  /** Invalidates the TanStack Query cache entry ['region', ws, app, page, id]. */
  refreshRegion: (id: string) => Promise<void>
  /** Minimal submit; Task 15 replaces it with the full submit flow. */
  submit: (button: string) => Promise<SubmitResult | undefined>
  submitting: boolean
  errors: FieldError[]
  pageErrors: string[]
}

const Ctx = createContext<PageStore | null>(null)

export function usePage(): PageStore {
  const s = useContext(Ctx)
  if (!s) throw new Error('usePage must be used inside <PageView>')
  return s
}

function toggle(set: ReadonlySet<string>, name: string, on: boolean): ReadonlySet<string> {
  if (set.has(name) === on) return set
  const next = new Set(set)
  if (on) next.add(name); else next.delete(name)
  return next
}

function PageStoreProvider({ ws, app, page, children }: { ws: string; app: string; page: ClientPage; children: ReactNode }) {
  const qc = useQueryClient()
  const [values, setValues] = useState<Record<string, string>>(page.values)
  const [hidden, setHiddenSet] = useState<ReadonlySet<string>>(new Set())
  const [disabled, setDisabledSet] = useState<ReadonlySet<string>>(new Set())
  const [submitting, setSubmitting] = useState(false)
  const [errors, setErrors] = useState<FieldError[]>([])
  const [pageErrors, setPageErrors] = useState<string[]>([])

  const setValue = useCallback((name: string, v: string) => setValues((p) => ({ ...p, [name]: v })), [])
  const setHidden = useCallback((n: string, on: boolean) => setHiddenSet((s) => toggle(s, n, on)), [])
  const setDisabled = useCallback((n: string, on: boolean) => setDisabledSet((s) => toggle(s, n, on)), [])
  const refreshRegion = useCallback(
    (id: string) => qc.invalidateQueries({ queryKey: ['region', ws, app, String(page.page_no), id] }),
    [qc, ws, app, page.page_no],
  )

  const submit = useCallback(async (button: string) => {
    setSubmitting(true)
    try {
      const res = await submitPage(ws, app, page.page_no, values, button)
      setValues((p) => ({ ...p, ...(res.items ?? {}) }))
      setErrors(res.errors ?? [])
      setPageErrors(res.page_errors ?? [])
      return res
    } catch (e) {
      setErrors([])
      setPageErrors([e instanceof Error ? e.message : String(e)])
      return undefined
    } finally {
      setSubmitting(false)
    }
  }, [ws, app, page.page_no, values])

  const store = useMemo<PageStore>(() => ({
    ws, app, pageNo: page.page_no, page, values, setValue, hidden, disabled, setHidden, setDisabled,
    refreshRegion, submit, submitting, errors, pageErrors,
  }), [ws, app, page, values, setValue, hidden, disabled, setHidden, setDisabled, refreshRegion, submit, submitting, errors, pageErrors])

  return <Ctx.Provider value={store}>{children}</Ctx.Provider>
}

/** Route element for /w/:ws/app/:app/page/:page; the query string carries item params. */
export function PageView() {
  const { ws = '', app = '', page = '' } = useParams()
  const [search] = useSearchParams()
  const q = search.toString()
  // Each visit re-renders on the server (load processes run), so no caching and no refocus refetch.
  const { data, error, isPending, dataUpdatedAt } = useQuery({
    queryKey: ['page', ws, app, page, q],
    queryFn: () => getPage(ws, app, page, Object.fromEntries(search)),
    gcTime: 0, staleTime: Infinity, refetchOnWindowFocus: false, retry: false,
  })

  if (isPending) return <Loader m="md" />
  if (error) return <Alert color="red" title="Could not load page">{error.message}</Alert>

  const ids = new Set(data.regions.map((r) => r.static_id))
  const roots = data.regions.filter((r) => !r.parent_static_id || !ids.has(r.parent_static_id))
  return (
    <PageStoreProvider key={`${ws}/${app}/${page}/${q}/${dataUpdatedAt}`} ws={ws} app={app} page={data}>
      <Title order={1} mb="md">{data.title}</Title>
      <Grid>
        {roots.map((r) => (
          <Grid.Col key={r.static_id} span={{ base: 12, md: r.col_span || 12 }}>
            <RegionHost region={r} />
          </Grid.Col>
        ))}
      </Grid>
    </PageStoreProvider>
  )
}
