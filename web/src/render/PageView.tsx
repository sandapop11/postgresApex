import { createContext, useCallback, useContext, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Alert, Grid, Loader, Title } from '@mantine/core'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { getPage } from '../api/client'
import type { ClientPage, FieldError } from '../api/types'
import { createEvents, type PageActions } from '../da/events'
import { targetHref } from '../shell/Nav'
import { Buttons } from './Buttons'
import { isPrintUrl, printUrl } from './print'
import { useModalHost, type ModalCtl } from './modalContext'
import { setFileBases } from './assets'
import { applyPageStyles, startPage } from './pageScripts'
import { RegionHost } from './RegionHost'
import { submitPage, type SubmitCtx } from './submit'
import { confirmDialog, notify } from './ui'

export interface PageStore extends PageActions {
  page: ClientPage
  values: Record<string, string>
  hidden: ReadonlySet<string>
  disabled: ReadonlySet<string>
  /** Registers a client-side validator run before every submit; returns an unregister function. */
  registerPreSubmit: (fn: () => FieldError[]) => () => void
  submitting: boolean
  errors: FieldError[]
  pageErrors: string[]
  /** Unique per page load (PageStore instance); part of region query keys so a new load never shows old rows. */
  instance: number
  /**
   * Subscribes to refreshRegion(id); the callback runs synchronously before the region's queries are
   * invalidated (e.g. to reset pagination). Returns an unsubscribe function.
   */
  onRefresh: (id: string, fn: () => void) => () => void
}

let instances = 0

/** Query-key prefix of a region's server data (rows, json_form schema); refreshRegion invalidates it. */
export const regionKey = (ws: string, app: string, pageNo: number | string, id: string) =>
  ['region', ws, app, String(pageNo), id] as const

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

interface ProviderProps { ws: string; app: string; page: ClientPage; modal?: ModalCtl; children: ReactNode }

function PageStoreProvider({ ws, app, page, modal, children }: ProviderProps) {
  // The page payload carries the current static-file bases (route pages and modals alike); set them
  // before the regions render so #APP_FILES# / #WORKSPACE_FILES# resolve to this version. Idempotent.
  if (page.files) setFileBases(page.files)
  const qc = useQueryClient()
  const navigate = useNavigate()
  const host = useModalHost()
  const [values, setValues] = useState<Record<string, string>>(page.values)
  const valuesRef = useRef(page.values)
  const [hidden, setHiddenSet] = useState<ReadonlySet<string>>(new Set())
  const [disabled, setDisabledSet] = useState<ReadonlySet<string>>(new Set())
  const [submitting, setSubmitting] = useState(false)
  const [errors, setErrors] = useState<FieldError[]>([])
  const [pageErrors, setPageErrors] = useState<string[]>([])
  const events = useMemo(createEvents, [])
  const validators = useRef(new Set<() => FieldError[]>())
  const refreshers = useRef(new Map<string, Set<() => void>>())
  const [instance] = useState(() => ++instances)
  // Latest router/modal handles for the stable action object below.
  const env = useRef({ navigate, qc, host, modal })
  env.current = { navigate, qc, host, modal }

  // Stable for the life of this page: the DA engine holds on to it.
  const actions = useMemo<SubmitCtx>(() => {
    const pageNo = page.page_no
    const commit = (v: Record<string, string>) => { valuesRef.current = v; setValues(v) }
    const self: SubmitCtx = {
      ws, app, pageNo, events,
      getValues: () => valuesRef.current,
      setValue: (name, v, depth = 0) => {
        if ((valuesRef.current[name] ?? '') === v) return
        commit({ ...valuesRef.current, [name]: v })
        void events.emit({ type: 'change', name, depth })
      },
      applyItems: (items) => commit({ ...valuesRef.current, ...items }),
      setHidden: (n, on) => setHiddenSet((s) => toggle(s, n, on)),
      setDisabled: (n, on) => setDisabledSet((s) => toggle(s, n, on)),
      refreshRegion: (id) => {
        refreshers.current.get(id)?.forEach((fn) => fn())
        return env.current.qc.invalidateQueries({ queryKey: regionKey(ws, app, pageNo, id) })
      },
      submit: (button) => submitPage(self, button),
      openTarget: async (nav, from) => {
        if (isPrintUrl(nav?.url)) {
          const r = printUrl(ws, app, nav.url, valuesRef.current)
          if (r.error) notify(r.error, 'red')
          else window.open(r.href, '_blank', 'noopener')
          return
        }
        const href = targetHref(ws, app, nav)
        if (!nav || href === undefined) return
        const { navigate: go, qc: client, host: modals } = env.current
        if (nav.url !== undefined || !nav.page) { window.location.assign(href); return }
        // Fetch the target to learn its mode; the result seeds the page cache so a normal navigation doesn't refetch.
        const qs = new URLSearchParams(nav.items ?? {})
        if (nav.clear_cache) qs.set('clear', '1')
        const no = nav.page
        let target: ClientPage | undefined
        try {
          target = await client.fetchQuery({
            queryKey: ['page', ws, app, String(no), qs.toString()],
            queryFn: () => getPage(ws, app, no, Object.fromEntries(qs)),
            gcTime: 5000,
          })
        } catch { /* let the destination page show the error */ }
        if (target?.mode === 'modal' && modals) {
          modals.open({ ws, app, page: target, opener: { events, applyItems: self.applyItems, region: from?.region } })
        } else {
          modals?.closeAll()
          go(href)
        }
      },
      confirm: confirmDialog,
      notify,
      setErrors,
      setPageErrors,
      closeDialog: (items) => env.current.modal?.close(items),
      setSubmitting,
      preSubmit: () => [...validators.current].flatMap((v) => v()),
    }
    return self
  }, [ws, app, page.page_no, events])

  useLayoutEffect(() => applyPageStyles(page, `page-${instance}`), [page, instance])
  useEffect(() => startPage(page, actions), [page, actions])

  const registerPreSubmit = useCallback((fn: () => FieldError[]) => {
    validators.current.add(fn)
    return () => { validators.current.delete(fn) }
  }, [])
  const onRefresh = useCallback((id: string, fn: () => void) => {
    const set = refreshers.current.get(id) ?? new Set<() => void>()
    refreshers.current.set(id, set.add(fn))
    return () => { set.delete(fn) }
  }, [])

  const store = useMemo<PageStore>(() => ({
    ...actions, page, values, hidden, disabled, submitting, errors, pageErrors, instance, registerPreSubmit, onRefresh,
  }), [actions, page, values, hidden, disabled, submitting, errors, pageErrors, instance, registerPreSubmit, onRefresh])

  return <Ctx.Provider value={store}>{children}</Ctx.Provider>
}

function PageBody({ showTitle }: { showTitle: boolean }) {
  const { page, pageErrors } = usePage()
  const ids = new Set(page.regions.map((r) => r.static_id))
  const roots = page.regions.filter((r) => !r.parent_static_id || !ids.has(r.parent_static_id))
  return (
    <>
      {showTitle && <Title order={1} mb="md">{page.title}</Title>}
      {pageErrors.length > 0 && (
        <Alert color="red" mb="md">
          {pageErrors.map((m, i) => <div key={i}>{m}</div>)}
        </Alert>
      )}
      <Grid>
        {roots.map((r) => (
          <Grid.Col key={r.static_id} span={{ base: 12, md: r.col_span || 12 }}>
            <RegionHost region={r} />
          </Grid.Col>
        ))}
      </Grid>
      <Buttons />
    </>
  )
}

/** A loaded page with its own PageStore: the route page, or a page shown in a modal (`modal` set). */
export function PageHost({ ws, app, page, modal, showTitle = true }: {
  ws: string; app: string; page: ClientPage; modal?: ModalCtl; showTitle?: boolean
}) {
  return (
    <PageStoreProvider ws={ws} app={app} page={page} modal={modal}>
      <PageBody showTitle={showTitle} />
    </PageStoreProvider>
  )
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

  return <PageHost key={`${ws}/${app}/${page}/${q}/${dataUpdatedAt}`} ws={ws} app={app} page={data} />
}
