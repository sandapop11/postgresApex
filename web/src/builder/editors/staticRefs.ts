import type { StaticScope } from '../types'

/** Reference token of each scope (resolved to the scope's base URL at render time). */
export const SCOPE_TOKEN: Record<StaticScope, string> = { app: '#APP_FILES#', workspace: '#WORKSPACE_FILES#' }

/** Human size: bytes, KB or MB. */
export function formatSize(n: number): string {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}
