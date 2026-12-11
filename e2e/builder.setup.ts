import { spawn, spawnSync, type ChildProcess } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import {
  ADMIN_DSN, APP_DIR, APX_ENV, APX_EXE, BASE_URL, BUILDER_USER, DB_NAME, DEMO_USERS, DEMO_WS, MAINT_DSN, REPO,
  SERVER_LOG, TMP, assertTestCluster,
} from './builder-env'

/**
 * Global setup of the builder end-to-end run. Builds the web UI and apx, recreates database apx_e2e on the
 * test cluster (the demo workspace with its seed data, users and groups as scripts/demo-setup.ps1 makes them,
 * plus the e2e_country / e2e_supplier tables), copies demo/app to a scratch directory, starts
 * `apx dev demo <copy>` and, once it has provisioned the builder workspace, adds the builder user.
 * The returned teardown stops the server and drops the database and its workspace roles
 * (roles are cluster-global; the Go tests create ws_builder too); a failed setup cleans up the same way.
 * APX_E2E_KEEP=1 keeps them.
 */

const PSQL = process.env.PSQL || (process.platform === 'win32' ? 'C:/Program Files/PostgreSQL/17/bin/psql.exe' : 'psql')
const env = { ...process.env, ...APX_ENV }

function run(cmd: string, args: string[], opts: { input?: string; shell?: boolean } = {}) {
  const r = spawnSync(cmd, args, { cwd: REPO, env, input: opts.input, shell: opts.shell, encoding: 'utf8' })
  if (r.status !== 0) {
    throw new Error(`${path.basename(cmd)} ${args.join(' ')} failed (${r.error?.message ?? `exit ${r.status}`}):\n${r.stdout ?? ''}${r.stderr ?? ''}`)
  }
  return r.stdout
}
const apx = (args: string[], input?: string) => run(APX_EXE, args, { input })
const psql = (dsn: string, args: string[]) => run(PSQL, [dsn, '-X', '-q', '-v', 'ON_ERROR_STOP=1', ...args])

// Lookup tables for the exit-criterion test: a supplier refers to a country (popup LOV).
const E2E_TABLES = `
create table e2e_country (id serial primary key, name text not null);
insert into e2e_country (name) values ('Bhutan'), ('India'), ('Nepal');
create table e2e_supplier (id serial primary key, name text not null, country_id int references e2e_country(id));
`

function dropDatabase() {
  // Dropping the database first frees the workspace roles (they own only objects in it).
  psql(MAINT_DSN, ['-c', `drop database if exists ${DB_NAME} with (force)`,
    '-c', `drop role if exists ws_${DEMO_WS}`, '-c', 'drop role if exists ws_builder'])
}

/**
 * Refuses to take over workspace roles another suite holds: without apx_e2e, existing ws_demo / ws_builder
 * roles are not ours (e.g. the Go builder tests are running on the same cluster).
 */
function assertRolesFree() {
  const out = psql(MAINT_DSN, ['-At', '-c',
    `select (select count(*) from pg_database where datname = '${DB_NAME}') || ' ' ||
            coalesce((select string_agg(rolname, ',') from pg_roles where rolname in ('ws_${DEMO_WS}', 'ws_builder')), '')`]).trim()
  const [db, roles] = out.split(' ')
  if (db === '0' && roles) {
    throw new Error(`roles ${roles} exist but database ${DB_NAME} does not: another suite (the Go tests?) is using them. ` +
      'Wait for it to finish, or drop the roles if they are stale.')
  }
}

const answers = async (url: string) => {
  try { return (await fetch(url)).ok } catch { return false }
}

async function waitForServer(server: ChildProcess) {
  let exited: string | null = null
  server.once('exit', (code) => { exited = `exit ${code ?? -1}` })
  server.once('error', (e) => { exited = e.message })
  const deadline = Date.now() + 60_000
  while (Date.now() < deadline) {
    if (exited !== null) throw new Error(`apx dev stopped (${exited}); see ${SERVER_LOG}:\n${fs.readFileSync(SERVER_LOG, 'utf8').slice(-2000)}`)
    if (await answers(`${BASE_URL}/w/${DEMO_WS}/login`)) return
    await new Promise((r) => setTimeout(r, 250))
  }
  throw new Error(`apx dev did not answer on ${BASE_URL} within 60s; see ${SERVER_LOG}`)
}

export default async function globalSetup() {
  assertTestCluster()
  fs.mkdirSync(TMP, { recursive: true })
  if (await answers(`${BASE_URL}/w/${DEMO_WS}/login`)) {
    throw new Error(`something already answers on ${BASE_URL} (a server left over from an interrupted run?); stop it first`)
  }

  if (process.env.APX_E2E_SKIP_WEB_BUILD !== '1') run('npm', ['--prefix', 'web', 'run', 'build'], { shell: true })
  run('go', ['build', '-o', APX_EXE, './cmd/apx'])
  assertRolesFree()

  let server: ChildProcess | undefined
  let log: number | undefined
  let dbCreated = false
  // Idempotent, safe after a partial setup: Playwright runs the returned teardown only when setup succeeds.
  const cleanup = async () => {
    const s = server
    server = undefined
    if (s && s.pid !== undefined && s.exitCode === null && s.signalCode === null) {
      const exited = new Promise((r) => s.once('exit', r))
      s.kill()
      await exited
    }
    if (log !== undefined) {
      fs.closeSync(log)
      log = undefined
    }
    if (dbCreated && process.env.APX_E2E_KEEP !== '1') {
      dropDatabase()
      dbCreated = false
    }
  }

  try {
    dbCreated = true // from here on, cleanup drops whatever exists (a leftover of an earlier run included)
    dropDatabase()
    psql(MAINT_DSN, ['-c', `create database ${DB_NAME}`])
    apx(['migrate'])
    apx(['workspace', 'create', DEMO_WS])
    const schema = `ws_${DEMO_WS}`
    const tables = path.join(TMP, 'e2e-tables.sql')
    fs.writeFileSync(tables, E2E_TABLES)
    psql(ADMIN_DSN, ['--single-transaction', '-c', 'set client_min_messages = warning',
      '-c', `set role ${schema}`, '-c', `set search_path = ${schema}, apx_api`,
      '-f', path.join(REPO, 'demo/schema.sql'), '-f', path.join(REPO, 'demo/seed.sql'), '-f', tables])
    apx(['group', 'grant', DEMO_WS, 'admins', 'Order_View', 'Order_Edit', 'Order_UpdateStatus', 'CostPrice_View'])
    apx(['group', 'grant', DEMO_WS, 'viewers', 'Order_View'])
    for (const [name, u] of Object.entries(DEMO_USERS)) apx(['user', 'add', DEMO_WS, name, u.group], `${u.password}\n`)

    // The builder edits this copy; the repository's demo/app stays untouched.
    fs.rmSync(APP_DIR, { recursive: true, force: true })
    fs.cpSync(path.join(REPO, 'demo/app'), APP_DIR, { recursive: true })
    fs.rmSync(path.join(TMP, 'files'), { recursive: true, force: true })

    log = fs.openSync(SERVER_LOG, 'w')
    server = spawn(APX_EXE, ['dev', DEMO_WS, APP_DIR], { cwd: TMP, env, stdio: ['ignore', log, log] })
    await waitForServer(server)
    // `apx dev` provisions the builder workspace (builder.Bootstrap) before it starts listening.
    apx(['user', 'add', 'builder', BUILDER_USER.name, BUILDER_USER.group], `${BUILDER_USER.password}\n`)
    apx(['group', 'grant', 'builder', BUILDER_USER.group, 'Builder'])
  } catch (e) {
    try {
      await cleanup()
    } catch (c) {
      console.error('builder e2e: cleanup after the failed setup also failed:', c)
    }
    throw e
  }
  return cleanup
}
