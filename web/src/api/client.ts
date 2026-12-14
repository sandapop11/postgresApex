import type {
  AppTheme,
  AppAssets, ClientPage, LOVRequest, LOVResult, Me, NavTree, RegionData, RegionDataRequest, SubmitResult, SavedView, ViewConfig,
} from './types'

/** Error from the API. `status` 0 means the request never got a response. */
export class ApiError extends Error {
  readonly status: number
  readonly ref?: string
  constructor(status: number, message: string, ref?: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.ref = ref
  }
}

let onUnauthorized = (): void => {
  const m = /^\/w\/([^/]+)/.exec(window.location.pathname)
  if (!m) return
  const next = encodeURIComponent(window.location.pathname + window.location.search)
  window.location.assign(`/w/${m[1]}/login?next=${next}`)
}

/** Replace the 401 behaviour (default: redirect to /w/:ws/login?next=...). */
export function setUnauthorizedHandler(fn: () => void): void {
  onUnauthorized = fn
}

interface Opts {
  /** Skip the 401 redirect (login itself answers 401 for bad credentials). */
  noRedirect?: boolean
}

async function request<T>(method: string, path: string, body?: unknown, opts: Opts = {}): Promise<T> {
  const headers: Record<string, string> = { 'X-APX-Request': '1' }
  let payload: BodyInit | undefined
  if (body instanceof FormData || body instanceof Blob) {
    payload = body // raw bodies (uploads) go as they are
  } else if (body !== undefined) {
    headers['Content-Type'] = 'application/json'
    payload = JSON.stringify(body)
  }
  let res: Response
  try {
    res = await fetch(path, { method, headers, body: payload, credentials: 'include' })
  } catch (e) {
    throw new ApiError(0, e instanceof Error ? e.message : 'network error')
  }
  if (res.ok) return (await res.json()) as T

  let msg = res.statusText || `HTTP ${res.status}`
  let ref: string | undefined
  try {
    const j = (await res.json()) as { error?: string; ref?: string }
    if (j.error) msg = j.error
    ref = j.ref
  } catch { /* non-JSON error body */ }

  if (res.status === 401 && !opts.noRedirect) onUnauthorized()
  if (res.status === 429) {
    const secs = Number(res.headers.get('Retry-After'))
    msg = `Too many attempts. ${secs > 0 ? `Try again in ${secs} seconds.` : 'Try again later.'}`
  }
  throw new ApiError(res.status, msg, ref)
}

export const apiGet = <T>(path: string, opts?: Opts): Promise<T> => request<T>('GET', path, undefined, opts)
export const apiPut = <T>(path: string, body?: unknown, opts?: Opts): Promise<T> => request<T>('PUT', path, body, opts)
export const apiDelete = <T>(path: string, opts?: Opts): Promise<T> => request<T>('DELETE', path, undefined, opts)
export const apiPost = <T>(path: string, body?: unknown, opts?: Opts): Promise<T> => request<T>('POST', path, body, opts)

const pagePath = (ws: string, app: number | string, page: number | string) =>
  `/api/w/${encodeURIComponent(ws)}/app/${app}/page/${page}`

export function getPage(ws: string, app: number | string, page: number | string, params: Record<string, string> = {}) {
  const qs = new URLSearchParams(params).toString()
  return apiGet<ClientPage>(pagePath(ws, app, page) + (qs ? `?${qs}` : ''))
}

export function getRegionData(
  ws: string, app: number | string, page: number | string, region: string, req: Partial<RegionDataRequest> = {},
) {
  const full: RegionDataRequest = { items: {}, offset: 0, limit: 0, sort: [], filters: [], ...req }
  return apiPost<RegionData>(`${pagePath(ws, app, page)}/region/${encodeURIComponent(region)}/data`, full)
}

const viewsPath = (ws: string, app: number | string, page: number | string, region: string) =>
  `${pagePath(ws, app, page)}/region/${encodeURIComponent(region)}/views`

export const getViews = (ws: string, app: number | string, page: number | string, region: string) =>
  apiGet<SavedView[]>(viewsPath(ws, app, page, region))
export const putView = (ws: string, app: number | string, page: number | string, region: string, name: string, config: ViewConfig) =>
  apiPut<SavedView>(`${viewsPath(ws, app, page, region)}/${encodeURIComponent(name)}`, config)
export const deleteView = (ws: string, app: number | string, page: number | string, region: string, name: string) =>
  apiDelete<{ ok: boolean }>(`${viewsPath(ws, app, page, region)}/${encodeURIComponent(name)}`)

export function submitPage(
  ws: string, app: number | string, page: number | string, items: Record<string, string>, button: string,
) {
  return apiPost<SubmitResult>(`${pagePath(ws, app, page)}/submit`, { items, button })
}

export function runProcess(
  ws: string, app: number | string, page: number | string, process: string, items: Record<string, string>,
) {
  return apiPost<SubmitResult>(`${pagePath(ws, app, page)}/process/${encodeURIComponent(process)}`, { items })
}

export function getLov(
  ws: string, app: number | string, page: number | string, item: string, req: Partial<LOVRequest> = {},
) {
  const full: LOVRequest = { items: {}, search: '', offset: 0, limit: 0, ...req }
  return apiPost<LOVResult>(`${pagePath(ws, app, page)}/lov/${encodeURIComponent(item)}`, full)
}

export const getJsonFormSchema = (
  ws: string, app: number | string, page: number | string, region: string, items: Record<string, string> = {},
) => apiPost<{ schema: Record<string, unknown>; ui_schema: Record<string, unknown> }>(
  `${pagePath(ws, app, page)}/region/${encodeURIComponent(region)}/schema`, { items })

export function uploadFile(ws: string, file: File) {
  const fd = new FormData()
  fd.append('file', file)
  return apiPost<{ id: string }>(`/api/w/${encodeURIComponent(ws)}/files`, fd)
}

export const login = (ws: string, username: string, password: string) =>
  apiPost<Me>(`/api/w/${encodeURIComponent(ws)}/login`, { username, password }, { noRedirect: true })
export const logout = (ws: string) => apiPost<{ ok: boolean }>(`/api/w/${encodeURIComponent(ws)}/logout`, {})
export const getMe = (ws: string) => apiGet<Me>(`/api/w/${encodeURIComponent(ws)}/me`)
export const getAppAssets = (ws: string, app: number | string) =>
  apiGet<AppAssets>(`/api/w/${encodeURIComponent(ws)}/app/${app}/assets`)

export const getAppTheme = (ws: string, app: number | string) =>
  apiGet<AppTheme>(`/api/w/${encodeURIComponent(ws)}/app/${app}/theme`)

export const getNav = (ws: string, app: number | string) => apiGet<NavTree>(`/api/w/${encodeURIComponent(ws)}/app/${app}/nav`)
