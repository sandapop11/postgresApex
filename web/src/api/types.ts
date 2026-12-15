// Mirrors the Go JSON shapes (internal/runtime, internal/meta, internal/httpapi).

export interface Nav {
  page?: number
  items?: Record<string, string>
  clear_cache?: boolean
  url?: string
}

export interface LOVRow {
  display: string
  return: string
}

export interface Selector {
  type: 'item' | 'button' | 'region' | 'page' | string
  name?: string
}

export interface DAAction {
  seq: number
  branch: string
  action: string
  settings: Record<string, unknown>
}

export interface Crumb {
  page_no: number
  title: string
}

export interface ClientColumn {
  name: string
  seq: number
  heading: string
  format?: string
  hidden?: boolean
  link?: Nav
  html_expr?: string
  escape: boolean
}

export interface ClientRegion {
  static_id: string
  seq: number
  type: string
  title: string
  parent_static_id?: string
  col_span: number
  settings: Record<string, unknown>
  columns?: ClientColumn[]
}

export interface ClientItem {
  name: string
  seq: number
  region_static_id?: string
  type: string
  label: string
  default_value?: string
  lov_name?: string
  required?: boolean
  format?: string
  settings: Record<string, unknown>
  lov?: LOVRow[]
  col_span?: number
  new_row?: boolean
  /** Region slot (top_left … bottom_right); unset = the body grid. */
  position?: string
}

export interface ClientButton {
  static_id: string
  seq: number
  region_static_id?: string
  label: string
  action: 'submit' | 'redirect' | 'da' | string
  target?: Nav
  hot?: boolean
  /** Region slot (top_left … bottom_right); unset = the strip below the region content. */
  position?: string
}

export interface ClientDA {
  static_id: string
  seq: number
  event: string
  selector: Selector
  client_condition?: Record<string, unknown>
  actions: DAAction[]
}

export interface ClientPage {
  app_id: number
  page_no: number
  title: string
  mode: string
  /** APP_USER, for templates (&APP_USER.). */
  user?: string
  breadcrumb: Crumb[]
  regions: ClientRegion[]
  items: ClientItem[]
  buttons: ClientButton[]
  dynamic_actions: ClientDA[]
  values: Record<string, string>
  /** Base URLs (with trailing slash) for #APP_FILES# / #WORKSPACE_FILES#. */
  files: FileBases
  css_files?: string[]
  js_files?: string[]
  js?: string
  /** Runs on every page show. */
  js_onload?: string
  css?: string
}

export interface FileBases {
  app: string
  workspace: string
}

/** An app's look (app.yaml "theme:"); every field optional. */
export interface ThemeSpec {
  primary_color?: string
  color_scheme?: 'light' | 'dark' | 'auto' | ''
  radius?: 'xs' | 'sm' | 'md' | 'lg' | 'xl' | ''
  font_family?: string
  header?: { logo?: string; hide_name?: boolean; background?: string; color?: string }
  nav?: { layout?: 'side' | 'top' | 'none' | ''; width?: number; background?: string; color?: string; show_icons?: boolean }
  footer?: { text?: string; background?: string; color?: string }
}

/** GET /app/{app}/theme: the app's name and theme, the header logo resolved to a URL. */
export interface AppTheme {
  name: string
  theme: ThemeSpec
}

export interface AppAssets {
  css_files: string[]
  js_files: string[]
  css: string
  js: string
  files: FileBases
}

export interface SortSpec {
  column: string
  desc: boolean
}

export interface Filter {
  column: string
  op: string
  value?: string
  values?: string[]
}

export interface RegionDataRequest {
  items: Record<string, string>
  offset: number
  limit: number
  sort: SortSpec[]
  filters: Filter[]
}

export interface ColumnInfo {
  name: string
  heading: string
  format?: string
  hidden?: boolean
  link?: Nav
  html_expr?: string
  escape: boolean
}

export interface RegionData {
  columns: ColumnInfo[]
  rows: Record<string, unknown>[]
  total: number
}

export interface FieldError {
  item: string
  message: string
}

export interface SubmitResult {
  ok: boolean
  errors?: FieldError[]
  page_errors?: string[]
  items: Record<string, string>
  messages?: string[]
  redirect?: Nav
  close_dialog?: boolean
  refresh?: string[]
}

export interface LOVResult {
  rows: LOVRow[]
  more: boolean
}

export interface LOVRequest {
  items: Record<string, string>
  search: string
  offset: number
  limit: number
}

export interface Me {
  username: string
  workspace: string
  permissions: string[]
  /** The workspace's apps this user may open. */
  apps?: AppSummary[]
  /** Set when the server streams /api/dev/events (apx dev). */
  dev_events?: boolean
}

export interface AppSummary {
  id: number
  name: string
  home_page: number
}

export interface NavEntry {
  static_id: string
  label: string
  icon?: string
  target?: Nav
  children?: NavEntry[]
}
export type NavTree = NavEntry[]

export interface ViewConfig {
  sort: SortSpec[]
  filters: Filter[]
  hidden_columns: string[]
}
export interface SavedView {
  name: string
  config: ViewConfig
}
