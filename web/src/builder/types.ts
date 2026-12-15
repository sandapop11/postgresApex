// TypeScript mirrors of the Go meta types (internal/meta/types.go) and the builder API (internal/builder).
// Field names are the Go JSON tags. Fields that Go omits when empty are optional.
import type { ThemeSpec } from '../api/types'

export interface Nav {
  page?: number
  items?: Record<string, string>
  clear_cache?: boolean
  url?: string
}

export interface Condition {
  type: string
  value?: string
  sql?: string
}

export interface RegionColumn {
  name: string
  seq?: number
  heading?: string
  format?: string
  hidden?: boolean
  link?: Nav | null
  html_expr?: string
  escape?: boolean
  auth_key?: string
}

export interface Region {
  static_id: string
  seq?: number
  type: string
  title?: string
  parent_static_id?: string
  col_span?: number
  source_type?: string
  source?: string
  settings?: Record<string, unknown>
  condition?: Condition | null
  auth_key?: string
  columns?: RegionColumn[]
}

export interface Item {
  name: string
  seq?: number
  region_static_id?: string
  type: string
  label?: string
  source_type?: string
  source?: string
  default_value?: string
  lov_name?: string
  required?: boolean
  format?: string
  settings?: Record<string, unknown>
  condition?: Condition | null
  auth_key?: string
  col_span?: number
  new_row?: boolean
  position?: string
}

export interface Button {
  static_id: string
  seq?: number
  region_static_id?: string
  label?: string
  action?: string
  target?: Nav | null
  hot?: boolean
  condition?: Condition | null
  auth_key?: string
  position?: string
}

export interface Process {
  static_id: string
  seq?: number
  point: string
  type: string
  settings?: Record<string, unknown>
  condition?: Condition | null
  success_message?: string
  error_message?: string
}

export interface Validation {
  static_id: string
  seq?: number
  item_name?: string
  type: string
  expression?: string
  message?: string
  condition?: Condition | null
}

export interface Computation {
  static_id: string
  seq?: number
  item_name: string
  point: string
  type: string
  expression?: string
  condition?: Condition | null
}

export interface Selector {
  type: string
  name?: string
}

export interface DAAction {
  seq?: number
  branch?: string
  action: string
  settings?: Record<string, unknown>
}

export interface DynamicAction {
  static_id: string
  seq?: number
  event: string
  selector: Selector
  client_condition?: Record<string, unknown> | null
  auth_key?: string
  actions?: DAAction[]
}

export interface Page {
  no: number
  alias?: string
  title?: string
  mode?: string
  parent_page?: number
  auth_key?: string
  css_files?: string[]
  js_files?: string[]
  js?: string
  css?: string
  js_onload?: string
  regions?: Region[]
  items?: Item[]
  buttons?: Button[]
  processes?: Process[]
  validations?: Validation[]
  computations?: Computation[]
  dynamic_actions?: DynamicAction[]
}

export interface LOVRow {
  display: string
  return: string
}

export interface LOV {
  name?: string
  type: string
  static_values?: LOVRow[]
  sql?: string
}

export interface NavEntry {
  static_id: string
  parent_static_id?: string
  seq?: number
  label: string
  icon?: string
  target?: Nav | null
  auth_key?: string
}

/** One page of GET app. */
export interface PageInfo {
  no: number
  alias: string
  title: string
  mode: string
  file: string
  hash: string
}

/** GET app. */
export interface BuilderApp {
  app_id: number
  alias: string
  name: string
  workspace: string
  schema: string
  home_page: number
  app_hash: string
  pages: PageInfo[]
  lovs: Record<string, LOV> | null
  nav: NavEntry[]
  auth_keys: string[]
  assets?: AppAttributes
  theme?: ThemeSpec
}

export interface AppAttributes {
  css_files: string[]
  js_files: string[]
  css: string
  js: string
}

export type StaticScope = 'app' | 'workspace'
export interface StaticFile { path: string; mime: string; size: number; sha256: string }
export interface StaticListing { configured: boolean; base: string; files: StaticFile[] }
export interface StaticReference { where: string; kind: 'list' | 'text' }


/** GET page/{no}. */
export interface PageDoc {
  page: Page
  file: string
  hash: string
}

export interface Reference {
  file: string
  where: string
  detail: string
}

export interface TableInfo {
  name: string
  kind: 'table' | 'view'
}

export interface ColumnInfo {
  name: string
  type: string
  nullable: boolean
  pk: boolean
  fk_table: string
  fk_column: string
}

export interface SqlColumn {
  name: string
  type: string
}

/** POST sql/validate. `position` is 1-based, in characters (runes) of the submitted SQL; 0 when unknown. */
export type SqlCheck =
  | { ok: true; columns: SqlColumn[]; binds: string[] }
  | { ok: false; error: string; position: number }

export interface WizardRequest {
  template: 'blank' | 'report' | 'grid' | 'form' | 'list_form'
  no: number
  alias: string
  title: string
  mode: 'normal' | 'modal'
  table: string
  form_no: number
  form_alias: string
  create_lovs: boolean
}
