import type { QueryClient } from '@tanstack/react-query'
import type { Me } from './api/types'

export interface DevReloadOptions {
  /** Connect now (Vite dev build); otherwise only once a /me response says the server streams dev events. */
  immediate: boolean
  /** Shows an app import error sent by `apx dev`. */
  onError: (message: string) => void
}

/**
 * Hot reload for `apx dev`: listens on /api/dev/events (SSE). On `reload` the page and nav queries are
 * invalidated, so the open page re-renders from fresh metadata without a full window reload. On an `error`
 * event (the YAML import failed) the message is shown and nothing reloads. Returns a stop function.
 */
export function startDevReload(qc: QueryClient, { immediate, onError }: DevReloadOptions): () => void {
  let es: EventSource | undefined
  let unsubscribe: (() => void) | undefined

  const connect = () => {
    if (es) return
    unsubscribe?.()
    es = new EventSource('/api/dev/events')
    es.addEventListener('reload', () => {
      void qc.invalidateQueries({ queryKey: ['page'] })
      void qc.invalidateQueries({ queryKey: ['nav'] })
    })
    // Named server events arrive as MessageEvents; a plain Event is a connection error (EventSource retries).
    es.addEventListener('error', (e) => {
      if (e instanceof MessageEvent && typeof e.data === 'string') onError(e.data)
    })
  }

  if (immediate) connect()
  else {
    unsubscribe = qc.getQueryCache().subscribe((ev) => {
      if (ev.type !== 'updated' || ev.query.queryKey[0] !== 'me') return
      if ((ev.query.state.data as Me | undefined)?.dev_events) connect()
    })
  }
  return () => { unsubscribe?.(); es?.close() }
}
