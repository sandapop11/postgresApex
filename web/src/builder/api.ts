import type { ThemeSpec } from '../api/types'
import { apiDelete, apiGet, apiPost, apiPut } from '../api/client'
import type {
  AppAttributes, BuilderApp, ColumnInfo, LOV, NavEntry, Page, PageDoc, Reference, SqlCheck, StaticListing, StaticReference, StaticScope, TableInfo, WizardRequest,
} from './types'

const base = '/api/w/builder/builder'
const staticPath = (p: string) => p.split('/').map(encodeURIComponent).join('/')
const q = (params: Record<string, string>) => new URLSearchParams(params).toString()

/**
 * Client for the builder API (internal/builder). Saves carry the hash the editor loaded (`base_hash`); a stale
 * hash is answered 409 and rejects with an ApiError whose status is 409.
 */
export const builderApi = {
  app: () => apiGet<BuilderApp>(`${base}/app`),
  page: (no: number) => apiGet<PageDoc>(`${base}/page/${no}`),
  savePage: (no: number, page: Page, baseHash: string) =>
    apiPut<{ file: string; hash: string }>(`${base}/page/${no}`, { page, base_hash: baseHash }),
  /** `confirm` is required by the server only when the page is referenced. */
  deletePage: (no: number, baseHash: string, confirm: boolean) =>
    apiDelete<{ ok: boolean }>(`${base}/page/${no}?${q({ base_hash: baseHash, ...(confirm ? { confirm: '1' } : {}) })}`),
  references: async (no: number) =>
    (await apiGet<{ references: Reference[] }>(`${base}/page/${no}/references`)).references,
  saveLovs: (lovs: Record<string, LOV>, baseHash: string) =>
    apiPut<{ hash: string }>(`${base}/app/lovs`, { lovs, base_hash: baseHash }),
  saveNav: (nav: NavEntry[], baseHash: string) =>
    apiPut<{ hash: string }>(`${base}/app/nav`, { nav, base_hash: baseHash }),
  staticFiles: (scope: StaticScope) => apiGet<StaticListing>(`${base}/static?${q({ scope })}`),
  /** Raw-body upload; `path` is the file's path inside the scope. */
  uploadStatic: (scope: StaticScope, path: string, file: Blob) =>
    apiPut<{ ok: boolean }>(`${base}/static/${scope}/${staticPath(path)}`, file),
  deleteStatic: (scope: StaticScope, path: string) =>
    apiDelete<{ ok: boolean }>(`${base}/static/${scope}/${staticPath(path)}`),
  staticReferences: async (scope: StaticScope, path: string) =>
    (await apiGet<{ references: StaticReference[] }>(`${base}/static-references/${scope}?${q({ path })}`)).references,
  saveAssets: (assets: AppAttributes, baseHash: string) =>
    apiPut<{ hash: string }>(`${base}/app/assets`, { ...assets, base_hash: baseHash }),
  saveTheme: (name: string, theme: ThemeSpec, baseHash: string) =>
    apiPut<{ hash: string }>(`${base}/app/theme`, { name, theme, base_hash: baseHash }),
  file: (path: string) => apiGet<{ path: string; content: string; hash: string }>(`${base}/file?${q({ path })}`),
  saveFile: (path: string, content: string, baseHash: string) =>
    apiPut<{ hash: string }>(`${base}/file`, { path, content, base_hash: baseHash }),
  tables: async () => (await apiGet<{ tables: TableInfo[] }>(`${base}/schema/tables`)).tables,
  columns: async (table: string) =>
    (await apiGet<{ columns: ColumnInfo[] }>(`${base}/schema/columns?${q({ table })}`)).columns,
  validateSql: (sql: string) => apiPost<SqlCheck>(`${base}/sql/validate`, { sql }),
  createPage: (req: WizardRequest) => apiPost<{ pages: number[] }>(`${base}/page`, req),
}
