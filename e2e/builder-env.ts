import os from 'node:os'
import path from 'node:path'

/**
 * Environment of the builder end-to-end run (playwright.builder.config.ts): a throwaway database on the
 * private test cluster (port 5433, trust auth), never the dev database on 5432. Everything here is test-only.
 */

/** Superuser URL of the test cluster, without a database. Override with APX_E2E_PG. */
const PG = (process.env.APX_E2E_PG || 'postgres://postgres@localhost:5433').replace(/\/+$/, '')
export const DB_NAME = 'apx_e2e'
export const MAINT_DSN = `${PG}/postgres`
export const ADMIN_DSN = `${PG}/${DB_NAME}`

// The same values the Go tests use (internal/db/testdb): apx_gateway is cluster-global and
// `apx migrate` sets its password, so both suites must agree on it.
const GATEWAY_PASSWORD = 'apx_gateway_test'
const WORKSPACE_SECRET = 'apx_workspace_test'

export const LISTEN = '127.0.0.1:8091'
export const BASE_URL = `http://${LISTEN}`

/** Scratch directory: the built apx binary, the app copy `apx dev` edits, uploaded files, the server log. */
export const TMP = path.join(os.tmpdir(), 'apx-e2e-builder')
export const APP_DIR = path.join(TMP, 'app')
export const APX_EXE = path.join(TMP, process.platform === 'win32' ? 'apx.exe' : 'apx')
export const SERVER_LOG = path.join(TMP, 'apx-dev.log')
export const REPO = path.join(__dirname, '..')

export const DEMO_WS = 'demo'
export const DEMO_USERS = {
  admin: { password: 'e2e-admin-pw', group: 'admins' },
  viewer: { password: 'e2e-viewer-pw', group: 'viewers' },
}
export const BUILDER_USER = { name: 'dev', password: 'e2e-builder-pw', group: 'developers' }

const pgUrl = new URL(PG)
const gatewayDsn = new URL(ADMIN_DSN)
gatewayDsn.username = 'apx_gateway'
gatewayDsn.password = GATEWAY_PASSWORD

/** Environment for every apx command and the `apx dev` server. */
export const APX_ENV: Record<string, string> = {
  APX_ADMIN_DSN: ADMIN_DSN,
  APX_DSN: gatewayDsn.toString(),
  APX_GATEWAY_PASSWORD: GATEWAY_PASSWORD,
  APX_WORKSPACE_SECRET: WORKSPACE_SECRET,
  APX_LISTEN: LISTEN,
  APX_FILES_DIR: path.join(TMP, 'files'),
}

/** Throws unless every DSN points at the test cluster: port 5432 holds the developer's real database. */
export function assertTestCluster() {
  const dsns = [MAINT_DSN, ...Object.entries(APX_ENV).filter(([k]) => k.endsWith('_DSN')).map(([, v]) => v)]
  for (const d of dsns) {
    if (d.includes(':5432')) throw new Error(`builder e2e refuses a DSN on port 5432 (the dev database): ${new URL(d).host}`)
  }
  if (pgUrl.port === '' || pgUrl.port === '5432') throw new Error('APX_E2E_PG must name the test cluster port explicitly (5433)')
}
