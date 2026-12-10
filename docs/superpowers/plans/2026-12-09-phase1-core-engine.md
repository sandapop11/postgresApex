# Phase 1 — Core Engine + Runtime Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A working APEX-style runtime on PostgreSQL: apps defined as metadata (authored in YAML, stored in the `apx` schema) render as working pages — grids, reports, forms, modals, charts, JSON-schema forms, LOVs, validations, processes, dynamic actions, permissions, file upload, print — proven by a sample "demo ERP" app.

**Architecture:** One Postgres 17 database. `apx` holds framework metadata/users/sessions; `apx_api` holds functions workspace code may call; each client workspace is a schema `ws_<name>` owned by a role `ws_<name>`. A Go gateway (single binary, login role `apx_gateway`) reads metadata as itself; every piece of workspace SQL runs on a per-workspace connection pool that logs in as the LOGIN role `ws_<name>` itself (spec §5.1, amended after the phase-1 final review: `apx_gateway` is a member of no workspace role). The React/TS frontend fetches page metadata as JSON (never SQL) and renders it generically.

**Tech Stack:** Go 1.26 (stdlib `net/http` ServeMux, `jackc/pgx/v5`, `golang.org/x/crypto/argon2`, `gopkg.in/yaml.v3`, `fsnotify`), PostgreSQL 17, React 18 + TypeScript + Vite, Mantine v7 (`@mantine/core`, `@mantine/dates`, `@mantine/notifications`, `@mantine/modals`), TanStack Query + TanStack Table, ECharts (`echarts-for-react`), `@rjsf/mantine` + `@rjsf/validator-ajv8`, `nepali-date-converter`, Vitest + Testing Library, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-09-postgres-apex-design.md` (phase 1 row of §7; §5, §5.1–5.7). Phase 1 creates the customization tables (§6) but does not implement patch merging (phase 3).

## Global Constraints

- Module path `apx`; binary `cmd/apx`. Go 1.26, Node 22, PostgreSQL 17 (local service `postgresql-x64-17`; no Docker on the dev machine).
- Schemas: `apx`, `apx_api`. Roles: `apx_owner` (NOLOGIN, owns `apx`/`apx_api`), `apx_gateway` (LOGIN, `NOINHERIT`), workspace role = schema name = `ws_<name>` (LOGIN, password derived as `hex(HMAC-SHA256(APX_WORKSPACE_SECRET, "ws:"+name))`, set as a SCRAM verifier; member of no other role; `apx_gateway` is not a member of it), `<name>` matches `^[a-z][a-z0-9_]{1,30}$`.
- Roles are cluster-global: every `CREATE ROLE` is idempotent (`DO` block checking `pg_roles`), and tests use unique workspace names (`t<random8>`).
- Per-request workspace transaction, exactly (§5.1), on the workspace's own pool (session user `ws_x`; `QueryExecModeExec`, no statement cache; `DISCARD ALL` whenever a connection is released): `SET LOCAL search_path = ws_x, apx_api; set_config('apx.user'|'apx.app_id'|'apx.page_id'|'apx.session_id'|'apx.items', …, true); SET LOCAL statement_timeout = '30s'`. No `SET ROLE`. Only `LOCAL`/transaction-scoped settings, and anything session-level that workspace SQL does is discarded on release — nothing may leak to the next request on a pooled connection. `PUBLIC` has no `TEMPORARY` on the database.
- Workspace roles get no privileges on `apx`; they get `USAGE` on `apx_api` + `EXECUTE` on its functions.
- SQL never leaves the server. In SQL only `:NAME` binds (no `&ITEM.` substitution in SQL). Bind names are case-insensitive, normalized to upper case. Missing bind or empty string → `NULL`.
- Templates (`&ITEM.`, `#COLUMN#`) are HTML-escaped unless the component has `escape: false` / `raw_html: true` (developer-only flags).
- Non-GET API requests and JSON GET routes (`me`, `nav`, `page`) require header `X-APX-Request: 1` (CSRF guard); file download and print GETs are navigations and exempt. Failed logins are throttled per client IP and per account (HTTP 429); argon2 operations run under a concurrency cap (default `runtime.NumCPU()`). Session cookie `apx_session`: HttpOnly, SameSite=Lax, Secure when not dev. Idle timeout 2h, absolute 12h. Passwords argon2id (m=64MiB, t=3, p=2, 16-byte salt, 32-byte key), PHC-style encoded string.
- Errors: a workspace `RAISE EXCEPTION` (SQLSTATE `P0001`) message is shown to the user; a bound value of the wrong type (`22P02`, `22007`, `22008`, `22003`) is HTTP 400; any other DB error returns `"An unexpected error occurred (ref <id>)"` and logs details, unless dev mode (`APX_DEV=1`), which returns the DB message.
- Region data limit: max 1000 rows per request; default page size 25.
- Config env vars: `APX_ADMIN_DSN` (superuser; migrate/import/workspace/user commands), `APX_DSN` (gateway role), `APX_GATEWAY_PASSWORD`, `APX_WORKSPACE_SECRET` (derives workspace role passwords; falls back to `APX_GATEWAY_PASSWORD`; `apx migrate` re-syncs workspace roles), `APX_WORKSPACE_POOL_SIZE` (max connections per workspace pool, default 4), `APX_LISTEN` (default `:8080`), `APX_FILES_DIR` (default `./data/files`), `APX_DEV`. Tests: `APX_TEST_ADMIN_DSN` (default `postgres://postgres:postgres@localhost:5432/postgres`).
- Nepali dates: stored as AD `date`/`timestamptz`; BS is display/picker only. Numbers in `en-IN` grouping.

## Review Focus

1. **Typed binds:** item values arrive as strings but bind against `int`, `numeric`, `date`, `uuid` columns (`where id = :P3_ID`); they must work, and `''` must behave as `NULL`. → tests in Task 5 and Task 9.
2. **Pooled-connection leakage:** after a workspace transaction commits or fails, the next query on the same pooled connection runs with default `search_path`, no `apx.*` settings and none of the session-level settings or temp tables workspace SQL created; workspace SQL cannot `SET ROLE` to another workspace role or `apx_gateway`. → tests in Task 2 (TestNoLeakAfterTx, TestNoSessionLeak, TestCannotSwitchRole).
3. **Client-controlled identifiers:** sort/filter column names, item names, region/process ids in requests are never interpolated; unknown ones → HTTP 400. → test in Task 9.
4. **Tampering with items:** submitted values for items not on the page, hidden by condition, or behind a permission the user lacks are ignored (not bound, not saved to session state). → test in Task 10.
5. **Partial failure:** a failing process after an earlier DML process rolls back everything; a `P0001` message reaches the user, other errors are generic in prod mode. → test in Task 10.

---

## File Structure

```
go.mod
cmd/apx/main.go                    CLI: migrate | workspace create | user add | import | export | serve | dev
internal/config/config.go          env config
internal/db/migrate.go             embedded migration runner
internal/db/migrations/0001_core.sql      roles, schemas, workspace/user/session/state/file/saved_view tables, grants
internal/db/migrations/0002_meta.sql      metadata tables, customization, schema_change, NOTIFY trigger
internal/db/migrations/0003_api.sql       apx_api functions
internal/db/testdb/testdb.go       per-test database helper
internal/workspace/workspace.go    create workspace (role, schema, grants, row)
internal/runtime/tx.go             InTx: workspace transaction
internal/runtime/errors.go         DB error → user error mapping
internal/runtime/cond.go           condition evaluation
internal/runtime/state.go          item resolution + session state
internal/runtime/page.go           RenderPage (+ permission filtering, on-load)
internal/runtime/region.go         RegionData
internal/runtime/submit.go         Submit, RunAjax
internal/runtime/lov.go            LOV
internal/meta/types.go             metadata structs
internal/meta/load.go              LoadApp from DB
internal/meta/cache.go             cache + LISTEN invalidation
internal/yamlio/yamlio.go          ImportDir / ExportDir
internal/sqlbind/sqlbind.go        :NAME → $n translation
internal/auth/password.go          argon2id
internal/auth/service.go           login, sessions, permissions, hooks
internal/files/files.go            disk storage
internal/print/print.go            print templates
internal/httpapi/server.go         routes, middleware, JSON helpers
internal/httpapi/handlers_*.go     auth, page, region, submit, lov, files, print, views, dev
web/                               Vite React app (src/api, src/shell, src/render, src/items, src/regions, src/format, src/da)
demo/schema.sql, demo/seed.sql     ws_demo tables, PL/pgSQL, synthetic data
demo/app/app.yaml, demo/app/pages/*.yaml   sample app 100
e2e/                               Playwright smoke tests
```

---

### Task 1: Go scaffold, migration runner, core schema, test DB helper

**Files:**
- Create: `go.mod`, `internal/config/config.go`, `internal/db/migrate.go`, `internal/db/migrations/0001_core.sql`, `internal/db/testdb/testdb.go`
- Test: `internal/db/migrate_test.go`

**Interfaces:**
- Produces: `db.Migrate(ctx context.Context, adminDSN, gatewayPassword string) error` (idempotent; records versions in `apx.schema_migrations(version text primary key, applied_at timestamptz)`); `testdb.New(t *testing.T) *testdb.DB` with fields `AdminDSN, GatewayDSN string; Admin, Gateway *pgxpool.Pool` (creates database `apx_test_<random>`, migrates, drops on `t.Cleanup`; fails the test with a clear message if `APX_TEST_ADMIN_DSN` is unreachable); `config.Load() config.Config`.
- `0001_core.sql` tables (all in `apx`, owner `apx_owner`):
  - `workspace(id bigserial pk, name text unique, schema_name text unique, login_hook text null, legacy_verify_fn text null, created_at timestamptz default now())`
  - `app_user(id bigserial pk, workspace_id → workspace, username text, password_hash text null, legacy_hash text null, active bool default true, last_login timestamptz, unique(workspace_id, lower(username)))`
  - `user_group(id bigserial pk, workspace_id, name, unique(workspace_id,name))`, `group_member(group_id, user_id, pk both)`, `group_permission(group_id, permission_key text, pk both)`
  - `session(id_hash bytea pk, user_id → app_user, workspace_id, created_at, last_seen, app_items jsonb default '{}')`
  - `session_state(id_hash → session on delete cascade, app_id int, item text, value text, pk(id_hash, app_id, item))`
  - `saved_view(id bigserial pk, user_id, app_id int, page_no int, region_static_id text, name text, config jsonb, unique(user_id, app_id, page_no, region_static_id, name))`
  - `file(id uuid pk default gen_random_uuid(), workspace_id, storage_key text, filename text, mime text, size bigint, created_by text, created_at)`
  - Grants: `apx_gateway` gets `USAGE` on `apx`, `SELECT` on all `apx` tables, `INSERT/UPDATE/DELETE` on `session`, `session_state`, `saved_view`, `file`, and `UPDATE (password_hash, legacy_hash, last_login)` on `app_user` (column grant, migration 0004). `apx_gateway` login password is set from `gatewayPassword` on every `Migrate`.

- [ ] **Step 1: Write the failing test** `TestMigrateIdempotent`: `testdb.New(t)`; call `db.Migrate` a second time on the same DB → no error; `select count(*) from apx.schema_migrations` equals number of embedded files; `select current_user` on `Gateway` pool = `apx_gateway`; gateway `insert into apx.workspace` fails with SQLSTATE `42501`.
- [ ] **Step 2: Run** `go test ./internal/db/...` → FAIL (package missing).
- [ ] **Step 3: Implement** `go.mod` (deps: pgx/v5), config, `migrate.go` (embed `migrations/*.sql`, apply each unapplied file in name order in its own transaction, as admin; `SET ROLE apx_owner` inside so objects are owned by `apx_owner`; role creation statements run before that), `0001_core.sql`, `testdb`.
- [ ] **Step 4: Run** `go test ./internal/db/...` → PASS.
- [ ] **Step 5: Commit** `feat: core schema, migration runner, test db helper`.

---

### Task 2: Workspace provisioning, `apx_api`, workspace transactions

**Files:**
- Create: `internal/workspace/workspace.go`, `internal/db/migrations/0003_api.sql`, `internal/runtime/tx.go`
- Test: `internal/workspace/workspace_test.go`, `internal/runtime/tx_test.go`

**Interfaces:**
- Consumes: Task 1 `testdb`.
- Produces:
  - `workspace.Create(ctx, admin *pgxpool.Pool, name string) (workspace.Workspace, error)`; `type Workspace struct{ ID int64; Name, Schema string }` — creates role `ws_<name>` LOGIN with the derived password (amended: `workspace.Create(ctx, admin, name, secret)`; `workspace.SyncRoles(ctx, admin, secret)` re-applies LOGIN/password and revokes old `apx_gateway` memberships), schema `ws_<name>` AUTHORIZATION that role, no grant to `apx_gateway`, `GRANT USAGE ON SCHEMA apx_api` + `EXECUTE ON ALL FUNCTIONS IN SCHEMA apx_api` to it, inserts `apx.workspace`. Invalid name → `workspace.ErrInvalidName`.
  - `runtime.ReqCtx struct{ Schema, User, SessionID string; AppID, PageNo int; Items map[string]string }`
  - `runtime.InTx(ctx, pool *pgxpool.Pool, rc ReqCtx, fn func(pgx.Tx) error) error` (now `wstx.InTx`, with `wstx.Pools` / `wstx.PoolConfig` for the per-workspace pools) — applies the exact settings in Global Constraints and refuses a connection whose `session_user` is not `rc.Schema`; `apx.items` = JSON object of `rc.Items` (upper-case keys).
  - `0003_api.sql`: `apx_api.v(p_name text) returns text` (`APP_USER`→`apx.user`, `APP_ID`, `APP_PAGE_ID`, `APP_SESSION`; otherwise `current_setting('apx.items', true)::jsonb ->> upper(p_name)`), `apx_api.app_user() returns text`. Both `STABLE`, `SECURITY INVOKER`.

- [ ] **Step 1: Write failing tests**
  - `TestCreateWorkspace`: create `t<rand>`; schema exists, owned by role of same name; `workspace.Create(ctx, admin, "Bad-Name")` → `ErrInvalidName`.
  - `TestWorkspaceIsolation`: create workspaces A and B; as admin create table `A.secret(x int)`; `InTx` as B running `select * from ws_a.secret` → SQLSTATE `42501`; `InTx` as B `select count(*) from apx.app_user` → `42501`.
  - `TestInTxSettings`: `InTx` with `User:"alice", Items:{"P1_X":"5"}` → `select apx_api.v('app_user'), apx_api.v('p1_x'), current_user` = `alice, 5, ws_<name>`.
  - `TestNoLeakAfterTx` (Review Focus 2): workspace pool (`wstx.PoolConfig`) with `MaxConns=1`; run `InTx` that succeeds, then one whose fn returns an error; then `select current_user, current_setting('search_path'), current_setting('apx.user', true)` on the pool → `ws_<name>`, default search_path, empty/NULL.
- [ ] **Step 2: Run** `go test ./internal/workspace/... ./internal/runtime/...` → FAIL.
- [ ] **Step 3: Implement** the three files.
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: workspace provisioning, apx_api.v, workspace transactions`.

---

### Task 3: Metadata schema, Go types, loader, cache

**Files:**
- Create: `internal/db/migrations/0002_meta.sql`, `internal/meta/types.go`, `internal/meta/load.go`, `internal/meta/cache.go`
- Test: `internal/meta/load_test.go`, `internal/meta/cache_test.go`

**Interfaces:**
- `0002_meta.sql` tables (owner `apx_owner`; `apx_gateway` SELECT). Every child row keyed by `(app_id, page_no, static_id|name)`; `jsonb` columns default `'{}'`:
  - `app(id int pk, workspace_id, alias text, name text, version text, home_page int, auth_key text)`
  - `page(app_id, page_no int, alias, title, mode text check (mode in ('normal','modal')), parent_page int, auth_key, js text, css text)`
  - `region(…, static_id, seq int, type text, title, parent_static_id, col_span int default 12, source_type text check in ('none','sql','table'), source text, settings jsonb, condition jsonb, auth_key)`
  - `region_column(…, region_static_id, name, seq, heading, format text, hidden bool, link jsonb, html_expr text, escape bool default true, auth_key)`
  - `item(…, name, seq, region_static_id, type, label, source_type check in ('none','column','sql','static'), source, default_value, lov_name, required bool, format, settings jsonb, condition jsonb, auth_key)`
  - `button(…, static_id, seq, region_static_id, label, action check in ('submit','redirect','da'), target jsonb, hot bool, condition jsonb, auth_key)`
  - `process(…, static_id, seq, point check in ('load','submit','ajax'), type check in ('sql','form_fetch','form_dml','close_dialog','clear_state'), settings jsonb, condition jsonb, success_message, error_message)`
  - `validation(…, static_id, seq, item_name, type check in ('required','regex','sql_error','sql_exists','sql_not_exists'), expression, message, condition jsonb)`
  - `computation(…, static_id, seq, item_name, point check in ('load','submit'), type check in ('static','sql'), expression, condition jsonb)`
  - `dynamic_action(…, static_id, seq, event check in ('load','change','click','dialog_closed'), selector jsonb, client_condition jsonb, auth_key)`, `da_action(…, da_static_id, seq, branch check in ('true','false'), action text, settings jsonb)`
  - `lov(app_id, name, type check in ('static','sql'), static_values jsonb, sql text)`, `nav_entry(app_id, static_id, parent_static_id, seq, label, icon, target jsonb, auth_key)`, `app_item(app_id, name)`, `print_template(app_id, name, data_sql, template_html, page_size text)`
  - `customization(id, workspace_id, app_id, target_type, target_static_id, op check in ('add','modify','hide'), payload jsonb, created_by, created_at, active bool)` and `schema_change(id, workspace_id, ddl text, reverse_ddl text, preview jsonb, created_by, created_at)` — tables only in phase 1.
  - Statement-level trigger on every metadata table → `pg_notify('apx_meta_changed', app_id::text)` (one per statement is fine; payload may repeat).
- Produces (`internal/meta/types.go`, JSON tags snake_case, YAML tags identical):
  - `App{ID int; Workspace, Alias, Name, Version string; HomePage int; AuthKey string; Pages map[int]*Page; LOVs map[string]*LOV; Nav []NavEntry; AppItems []string; PrintTemplates map[string]*PrintTemplate}`
  - `Page{No int; Alias, Title, Mode string; ParentPage int; AuthKey, JS, CSS string; Regions []Region; Items []Item; Buttons []Button; Processes []Process; Validations []Validation; Computations []Computation; DynamicActions []DynamicAction}` (slices sorted by `Seq`)
  - `Region{StaticID string; Seq int; Type, Title, ParentStaticID string; ColSpan int; SourceType, Source string; Settings map[string]any; Condition *Condition; AuthKey string; Columns []RegionColumn}`
  - `RegionColumn{Name string; Seq int; Heading, Format string; Hidden bool; Link *Nav; HTMLExpr string; Escape bool; AuthKey string}`
  - `Item{Name string; Seq int; RegionStaticID, Type, Label, SourceType, Source, DefaultValue, LOVName string; Required bool; Format string; Settings map[string]any; Condition *Condition; AuthKey string}`
  - `Button{StaticID string; Seq int; RegionStaticID, Label, Action string; Target *Nav; Hot bool; Condition *Condition; AuthKey string}`
  - `Process{StaticID string; Seq int; Point, Type string; Settings map[string]any; Condition *Condition; SuccessMessage, ErrorMessage string}`
  - `Validation{StaticID string; Seq int; ItemName, Type, Expression, Message string; Condition *Condition}`
  - `Computation{StaticID string; Seq int; ItemName, Point, Type, Expression string; Condition *Condition}`
  - `DynamicAction{StaticID string; Seq int; Event string; Selector Selector; ClientCondition map[string]any; AuthKey string; Actions []DAAction}`; `Selector{Type, Name string}` (type `item|button|region|page`); `DAAction{Seq int; Branch, Action string; Settings map[string]any}`
  - `Condition{Type, Value, SQL string}` — types `always|button|item_not_null|item_null|item_equals|sql_exists`; `item_equals` uses `Value` = `"P1_X=val"`.
  - `Nav{Page int; Items map[string]string; ClearCache bool; URL string}`
  - `LOV{Name, Type string; StaticValues []LOVRow; SQL string}`, `LOVRow{Display, Return string}`
  - `NavEntry{StaticID, ParentStaticID string; Seq int; Label, Icon string; Target *Nav; AuthKey string}`, `PrintTemplate{Name, DataSQL, TemplateHTML, PageSize string}`
  - `meta.LoadApp(ctx, q Querier, workspace string, appID int) (*App, error)`; `Querier` = `interface{ Query(...) (pgx.Rows, error) }`; `meta.ErrNotFound`.
  - `meta.NewCache(pool *pgxpool.Pool) *Cache`; `(*Cache).App(ctx, workspace string, appID int) (*App, error)`; `(*Cache).Listen(ctx) error` (blocks; on notification drops that app id); `(*Cache).Invalidate(appID int)`.
  - Settings keys used later (pin): region `static{template, raw_html}`, `report{page_size}`, `grid{page_size, export}`, `form{table, pk_column}`, `chart{chart_type: bar|line|pie|area, label_column, value_columns}`, `json_form{schema_sql, item}`, `breadcrumb{}`; process `sql{sql, items_to_return}`, `form_fetch{table, pk_column, pk_item}`, `form_dml{table, pk_column, pk_item, create_button, save_button, delete_button}`, `clear_state{pages}`; item `number{decimals}`, `date{calendar: ad|bs|both, with_time}`, `popup_lov/select{parent_items}`.

- [ ] **Step 1: Write failing tests** — `TestLoadApp`: insert (as admin) app 100 with one page, two regions out of seq order, a region column, an item, a process; `LoadApp` returns regions sorted by seq, column attached to its region, `Item.Settings["decimals"] == float64(2)`. `TestCacheInvalidation`: `Cache.App` once; start `Listen`; update `apx.page` title as admin; within 2s `Cache.App` returns new title.
- [ ] **Step 2: Run** `go test ./internal/meta/...` → FAIL.
- [ ] **Step 3: Implement** migration, types, loader (one query per table, filtered by app id), cache (`sync.RWMutex` map; `Listen` uses a dedicated `pgx.Conn` from the pool, `LISTEN apx_meta_changed`).
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: metadata schema, types, loader, cache`.

---

### Task 4: YAML import/export + CLI

**Files:**
- Create: `internal/yamlio/yamlio.go`, `cmd/apx/main.go`
- Test: `internal/yamlio/yamlio_test.go`, `internal/yamlio/testdata/app1/{app.yaml,pages/p00001-home.yaml}`

**Interfaces:**
- Consumes: Task 3 types (YAML tags), Task 2 `workspace.Create`, Task 6 `auth.HashPassword` (CLI `user add` is wired in Task 6).
- Produces: `yamlio.ImportDir(ctx, admin *pgxpool.Pool, workspace, dir string) (appID int, err error)` — replaces the whole app in one transaction (delete app's metadata rows, insert all); `yamlio.ExportDir(ctx, q meta.Querier, workspace string, appID int, dir string) error`.
- Layout: `dir/app.yaml` = `App` without `Pages`; `dir/pages/p%05d-<alias>.yaml` = one `Page`. Example page:

```yaml
no: 2
alias: order-list
title: Orders
mode: normal
regions:
  - static_id: orders
    type: grid
    title: Orders
    source_type: sql
    source: select id, customer_name, order_date from v_order_list where (:P2_STATUS is null or status_id = :P2_STATUS::int)
    settings: {page_size: 25, export: true}
    columns:
      - {name: id, hidden: true}
      - {name: customer_name, heading: Customer, link: {page: 3, items: {P3_ID: "#ID#"}}}
items:
  - {name: P2_STATUS, type: select, label: Status, lov_name: order_status, region_static_id: orders}
```

- CLI (`cmd/apx`): `apx migrate`, `apx workspace create <name>`, `apx import <workspace> <dir>`, `apx export <workspace> <appID> <dir>`, `apx serve` (Task 7), `apx dev <workspace> <dir>` (Task 17), `apx user add` (Task 6). Uses `APX_ADMIN_DSN` / `APX_DSN`.

- [ ] **Step 1: Write failing test** `TestRoundTrip`: import `testdata/app1` → export to temp dir → re-parse both directories into `meta.App` and `reflect.DeepEqual` (normalize: defaults filled, slices sorted by seq). `TestImportReplaces`: import, remove a region from the YAML in a temp copy, import again → region gone in `apx.region`.
- [ ] **Step 2: Run** `go test ./internal/yamlio/...` → FAIL.
- [ ] **Step 3: Implement** yamlio and the CLI commands listed (import/export/migrate/workspace now).
- [ ] **Step 4: Run** → PASS; `go build ./cmd/apx` succeeds.
- [ ] **Step 5: Commit** `feat: YAML import/export and apx CLI`.

---

### Task 5: Bind translation

**Files:**
- Create: `internal/sqlbind/sqlbind.go`
- Test: `internal/sqlbind/sqlbind_test.go`

**Interfaces:**
- Produces: `sqlbind.Translate(sql string) (out string, names []string, err error)` — replaces `:NAME` (`[A-Za-z_][A-Za-z0-9_$#]*`) with `$n`, reusing `$n` for repeated names; skips single-quoted strings (with `''` escapes), `E''` strings, double-quoted identifiers, `--` and `/* */` comments, dollar-quoted bodies (`$$…$$`, `$tag$…$tag$`), and `::type` casts. `names` are upper-case in `$n` order. `sqlbind.Args(names []string, resolve func(name string) (string, bool)) []any` — missing or `""` → `nil`, else the string.
- Typing rule (Review Focus 1): string args must be sent so the server infers the parameter type from context. Execute with `pgx.QueryExecModeExec` and verify; if pgx sends string args as `text`, pass them as a value whose `pgtype` encoding uses OID 0 (unknown) instead. The DB test below decides.

- [ ] **Step 1: Write failing tests** — table test `TestTranslate`:
  - `select * from t where a = :p1_x and b = :P1_X` → `select * from t where a = $1 and b = $1`, names `[P1_X]`
  - `select ':P1_X', x::int, $$:Y$$ from t -- :Z` → unchanged, names `[]`
  - `select :A, :B, :A` → `$1, $2, $1`, `[A B]`
  - `TestTypedBinds` (uses `testdb`): `select $1 = 5::int, $2 = date '2024-04-13', $3 is null` via `Translate`+`Args` with values `"5"`, `"2024-04-13"`, `""` → `true, true, true`; and `select :ID::int + 1` with `"41"` → `42`.
- [ ] **Step 2: Run** `go test ./internal/sqlbind/...` → FAIL.
- [ ] **Step 3: Implement** a single-pass scanner.
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: :ITEM bind translation`.

---

### Task 6: Authentication, sessions, permissions

**Files:**
- Create: `internal/auth/password.go`, `internal/auth/service.go`
- Modify: `cmd/apx/main.go` (add `apx user add <workspace> <username> --groups a,b` reading password from stdin; `apx group grant <workspace> <group> <PERM_KEY...>`)
- Test: `internal/auth/password_test.go`, `internal/auth/service_test.go`

**Interfaces:**
- Consumes: Task 2 `runtime.InTx` (to call hooks as the workspace role).
- Produces:
  - `auth.HashPassword(pw string) (string, error)`; `auth.VerifyPassword(encoded, pw string) (bool, error)` (constant-time compare).
  - `auth.NewService(gateway *pgxpool.Pool) *Service`
  - `(*Service).Login(ctx, workspace, username, password string, ip netip.Addr, headers http.Header) (token string, s *Session, err error)`; errors `auth.ErrInvalidCredentials`, `auth.ErrRejected{Message string}` (from hook).
  - `(*Service).Lookup(ctx, token string) (*Session, error)` — `auth.ErrNoSession` if missing, idle > 2h, or age > 12h; updates `last_seen`.
  - `(*Service).Logout(ctx, token string) error`
  - `type Session struct{ IDHash []byte; UserID int64; Username, Workspace, Schema string; Permissions map[string]bool; AppItems map[string]string }`
  - `auth.Allowed(perms map[string]bool, key string) bool` — `""` → true; `"!K"` → `!perms[K]`; else `perms[K]`.
- Login flow: find active user (case-insensitive) → if `password_hash` set, verify; else if `legacy_hash` set and workspace has `legacy_verify_fn`, call `<fn>(p_user text, p_password text, p_legacy_hash text) returns boolean` via `InTx`; on success store argon2 hash, null `legacy_hash` → if workspace has `login_hook`, call `<fn>(p_user text, p_ip inet, p_headers jsonb) returns jsonb` expecting `{"allow": bool, "message": text, "app_items": {..}}` → create session (token = 32 random bytes base64url; store sha256), stamp `last_login`.

- [ ] **Step 1: Write failing tests**
  - `TestPasswordRoundTrip`: hash verifies; wrong password false; two hashes of same password differ; encoded starts with `$argon2id$v=19$m=65536,t=3,p=2$`.
  - `TestLoginAndPermissions`: user in group with `Order_View`; `Login` ok; `Lookup(token).Permissions["Order_View"]` is true (keys are case-sensitive, stored as written); `Allowed(p,"!Order_View")` false; wrong password → `ErrInvalidCredentials`; inactive user → `ErrInvalidCredentials`.
  - `TestLegacyHashMigrates`: workspace fn `legacy_ok(u,p,h) = (h = md5(u||p))`; user with only `legacy_hash`; login ok; afterwards `password_hash` set and `legacy_hash` null; second login uses argon2.
  - `TestLoginHookRejects`: hook returning `{"allow":false,"message":"LAN only"}` when `p_ip << '192.168.0.0/16'` is false → `ErrRejected{"LAN only"}` for `10.0.0.1`, success with `app_items` stored for `192.168.1.5`.
  - `TestSessionExpiry`: set `last_seen = now() - interval '3 hours'` → `Lookup` → `ErrNoSession`.
- [ ] **Step 2: Run** `go test ./internal/auth/...` → FAIL.
- [ ] **Step 3: Implement** password, service, CLI commands.
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: authentication, sessions, permission keys, login hooks`.

---

### Task 7: HTTP server skeleton, auth endpoints, navigation

**Files:**
- Create: `internal/httpapi/server.go`, `internal/httpapi/handlers_auth.go`, `internal/runtime/errors.go`
- Modify: `cmd/apx/main.go` (`apx serve`)
- Test: `internal/httpapi/auth_test.go`, `internal/runtime/errors_test.go`

**Interfaces:**
- Consumes: Task 6 `auth.Service`, Task 3 `meta.Cache`.
- Produces:
  - `httpapi.New(deps httpapi.Deps) http.Handler`; `Deps{ Auth *auth.Service; Engine *runtime.Engine; Cache *meta.Cache; Files *files.Store; Dev bool; Web fs.FS }` (fields filled as later tasks land).
  - Middleware: JSON errors `{"error": string, "ref": string?}`; `X-APX-Request: 1` required on non-GET and on JSON GETs (me, nav, page; amended) (else 403); session from cookie `apx_session`, and the session's workspace must equal the `{ws}` path segment (else 401).
  - Routes: `POST /api/w/{ws}/login {username,password}` → sets cookie, returns `{username, permissions:[...]}`; `POST /api/w/{ws}/logout`; `GET /api/w/{ws}/me`; `GET /api/w/{ws}/app/{app}/nav` → `[]NavEntry` filtered by `auth.Allowed`, children nested (`children` field).
  - `runtime.UserError(err error, dev bool) (status int, msg string, ref string)` — `P0001` → 422 + DB message; `ErrNotFound` → 404; `ErrBadRequest` → 400; other → 500 + generic message + ref (logged with `slog`), dev → DB message.
- [ ] **Step 1: Write failing tests** with `httptest`: login ok sets HttpOnly cookie; POST without `X-APX-Request` → 403; session cookie from workspace A used on `/api/w/b/me` → 401; nav hides entries whose `auth_key` the user lacks. `TestUserError`: `&pgconn.PgError{Code:"P0001", Message:"Stock too low"}` → 422 `"Stock too low"`; `Code:"23505"` with dev=false → 500, message starts `"An unexpected error occurred (ref "`.
- [ ] **Step 2: Run** `go test ./internal/httpapi/... ./internal/runtime/...` → FAIL.
- [ ] **Step 3: Implement**; `apx serve` wires config → pools → cache (`go cache.Listen`) → handler → `http.ListenAndServe`.
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: HTTP server, auth endpoints, navigation`.

---

### Task 8: Page rendering — conditions, permissions, on-load, session state

**Files:**
- Create: `internal/runtime/engine.go`, `internal/runtime/cond.go`, `internal/runtime/state.go`, `internal/runtime/page.go`, `internal/httpapi/handlers_page.go`
- Test: `internal/runtime/page_test.go`

**Interfaces:**
- Consumes: Tasks 2, 3, 5, 6.
- Produces:
  - `runtime.NewEngine(gateway *pgxpool.Pool, cache *meta.Cache, dev bool) *Engine`
  - Item resolution order for binds and `apx.items` (amended in the final-review fix wave): built-ins (`APP_USER`, `APP_ID`, `APP_PAGE_ID`, `APP_SESSION`) → session app items → page values (client values only via the acceptance rule: visible, not `display_only`) → session state for this app. Built-ins and app items cannot be shadowed by client-settable page values; page items may not use built-in names (rejected at import). Unknown → NULL.
  - `(*Engine).RenderPage(ctx, s *auth.Session, appID, pageNo int, params map[string]string) (*ClientPage, error)` — params are page items set via URL (`?P3_ID=5`), allowed only for items on this page; if `Nav.ClearCache` semantics requested via `?clear=1`, page session state is cleared first. Runs, in one workspace tx: load computations, then `point=load` processes (`form_fetch`: `select * from <table> where <pk_column> = $1` with pk item value; each item with `source_type=column` gets the column value as text, NULL → `""`). Saves resulting item values to `apx.session_state`. Evaluates conditions; drops components failing conditions or `auth.Allowed`; drops columns the user may not see.
  - `ClientPage{AppID, PageNo int; Title, Mode string; Breadcrumb []Crumb; Regions []ClientRegion; Items []ClientItem; Buttons []ClientButton; DynamicActions []ClientDA; Values map[string]string; JS, CSS string}` — `ClientRegion` = Region minus `Source`, `SourceType`, `Condition`, `AuthKey`, and minus SQL-bearing settings (`schema_sql`); `ClientItem` = Item minus `Source`, `Condition`, `AuthKey`, plus `LOV []meta.LOVRow` for static LOVs; `ClientDA` minus `AuthKey`, server actions reference process static ids only. `Crumb{PageNo int; Title string}` from `ParentPage` chain.
  - Route: `GET /api/w/{ws}/app/{app}/page/{page}` (query = params). App/page `auth_key` failure → 403.
- [ ] **Step 1: Write failing tests** (seed via YAML import into a test workspace with table `t(id int primary key, name text, secret numeric)`):
  - form_fetch with `?P2_ID=1` returns `Values["P2_NAME"]=="Alpha"`, and `apx.session_state` has `P2_NAME`.
  - Region with `auth_key: CostPrice_View` absent for a user without it; column `secret` with that key absent from `Regions[0].Columns`.
  - Region with condition `{type: item_null, value: P2_ID}` hidden when `P2_ID` set.
  - JSON of `ClientPage` (marshalled) does not contain the substring `select` from any region source (no SQL leak).
  - `?P9_OTHER=1` (item not on page) ignored — not in `Values`, not in session state.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: page rendering with conditions, permissions, on-load processes, session state`.

---

### Task 9: Region data

**Files:**
- Create: `internal/runtime/region.go`, `internal/httpapi/handlers_region.go`
- Test: `internal/runtime/region_test.go`

**Interfaces:**
- Consumes: Task 8 engine and item resolution, Task 5 binds.
- Produces:
  - `RegionDataRequest{Items map[string]string; Offset, Limit int; Sort []SortSpec; Filters []Filter}`; `SortSpec{Column string; Desc bool}`; `Filter{Column, Op string; Value string; Values []string}` with `Op` in `eq|neq|contains|gte|lte|in|is_null|not_null`.
  - `RegionData{Columns []ColumnInfo; Rows []map[string]any; Total int64}`; `ColumnInfo{Name, Heading, Format string; Hidden bool; Link *meta.Nav; HTMLExpr string; Escape bool}`.
  - `(*Engine).RegionData(ctx, s, appID, pageNo int, regionID string, req RegionDataRequest) (*RegionData, error)` — region must be visible to the user (permission + condition) else 404. Source `sql` → `select q.*, count(*) over() as __total from (<translated sql>) q [where …] [order by …] limit $n offset $m`; source `table` → `select * from <quoted table>` as the inner query. Result columns come from the query's field descriptions; declared `region_column`s supply headings/formats; undeclared columns appear with defaults; columns the user may not see are removed from rows. Sort/filter columns must be in the visible result column set (else `ErrBadRequest`); identifiers quoted with `pgx.Identifier`; values bound. `Limit` 0 → region `page_size` or 25; >1000 → 1000. `contains` = `q.col::text ilike '%' || $k || '%'`.
  - Route: `POST /api/w/{ws}/app/{app}/page/{page}/region/{region}/data`.
- [ ] **Step 1: Write failing tests**
  - paging: 30 rows, `Limit:10, Offset:20` → 10 rows, `Total 30`.
  - typed bind (Review Focus 1): region `select * from t where id = :P2_ID` with item `"3"` returns row 3; `""` returns zero rows (NULL compare).
  - sort desc by `name`; filter `contains "lph"` matches `Alpha`.
  - Review Focus 3: sort column `"name; drop table t"` → `ErrBadRequest`; filter on hidden-by-permission column `secret` → `ErrBadRequest`; unknown region id → `ErrNotFound`.
  - `Limit: 5000` → at most 1000 rows.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: region data endpoint with paging, sort, filter`.

---

### Task 10: Submit pipeline, AJAX processes, LOVs

**Files:**
- Create: `internal/runtime/submit.go`, `internal/runtime/lov.go`, `internal/httpapi/handlers_submit.go`
- Test: `internal/runtime/submit_test.go`, `internal/runtime/lov_test.go`

**Interfaces:**
- Consumes: Tasks 8, 9.
- Produces:
  - `SubmitRequest{Items map[string]string; Button string}`; `SubmitResult{OK bool; Errors []FieldError; PageErrors []string; Items map[string]string; Messages []string; Redirect *meta.Nav; CloseDialog bool; Refresh []string}`; `FieldError{Item, Message string}`.
  - `(*Engine).Submit(ctx, s, appID, pageNo int, req SubmitRequest) (*SubmitResult, error)` — accepted items = page items visible to the user (condition + permission) and not `display_only`; others dropped (Review Focus 4). Button must be a visible button on the page. One workspace tx: submit computations → validations (`required` items and `required` type; `regex` on item value; `sql_error` returns text → error when non-null; `sql_exists`/`sql_not_exists`) — any failure → rollback, `OK=false`, errors returned → processes in seq (`sql` with `items_to_return` mapping result columns to items by upper-cased column name; `form_dml`: `create_button` → `insert … returning <pk>` into pk item, `save_button` → `update … where pk`, `delete_button` → `delete`; columns = items with `source_type=column`, `""` → NULL; `close_dialog` → `CloseDialog=true`; `clear_state` → delete session state for listed pages). Any process error → rollback, mapped by `UserError` into `PageErrors` (P0001 text) or returned error. On success: session state updated, `Messages` from `success_message`, `Redirect` from button `target`.
  - `(*Engine).RunAjax(ctx, s, appID, pageNo int, processID string, items map[string]string) (*SubmitResult, error)` — only `point=ajax` processes; same item filtering.
  - `LOVRequest{Items map[string]string; Search string; Offset, Limit int}`; `LOVResult{Rows []meta.LOVRow; More bool}`; `(*Engine).LOV(ctx, s, appID, pageNo int, itemName string, req LOVRequest) (*LOVResult, error)` — LOV SQL returns `(display, return)` as first two columns; wrapped as `select * from (<sql>) q where ($s = '' or q.<first col>::text ilike …) limit …`; binds resolve parent items (cascading).
  - Routes: `POST …/page/{page}/submit`, `POST …/page/{page}/process/{process}`, `POST …/page/{page}/lov/{item}`.
- [ ] **Step 1: Write failing tests**
  - create: SAVE/CREATE via `form_dml` inserts row, `Items["P4_ID"]` holds new pk.
  - `required` item empty → `Errors[0].Item=="P4_NAME"`, no row inserted.
  - Review Focus 5: processes `[form_dml insert, sql "select ws.fail()"]` where `fail()` raises `'Gold weight exceeds issued'` → `PageErrors==["Gold weight exceeds issued"]`, insert rolled back (count unchanged).
  - Review Focus 4: item `P4_SECRET` with `auth_key: Admin` submitted by non-admin with value `"999"` → column stays NULL; item `P7_X` (other page) ignored.
  - `sql` process `select 'ok' as p4_status` with `items_to_return: [P4_STATUS]` → `Items["P4_STATUS"]=="ok"`.
  - LOV with parent item: `select name, id from city where state_id = :P4_STATE` returns only that state's cities; `Search:"kat"` filters.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: submit pipeline, ajax processes, LOVs`.

---

### Task 11: Files and print templates

**Files:**
- Create: `internal/files/files.go`, `internal/print/print.go`, `internal/httpapi/handlers_files.go`, `internal/httpapi/handlers_print.go`
- Test: `internal/files/files_test.go`, `internal/print/print_test.go`

**Interfaces:**
- Produces:
  - `files.NewStore(gateway *pgxpool.Pool, dir string) *Store`; `(*Store).Save(ctx, s *auth.Session, filename, mime string, r io.Reader) (uuid string, err error)` (max 20 MB; storage key `<workspace>/<yyyy>/<mm>/<uuid>`); `(*Store).Open(ctx, s *auth.Session, id string) (io.ReadCloser, meta FileMeta, err error)` — file of another workspace → `ErrNotFound`.
  - `print.Render(ctx, e *runtime.Engine, s *auth.Session, appID int, name string, params map[string]string) ([]byte, error)` — runs `DataSQL` (binds from params + session) in a workspace tx; template is Go `html/template` with data `{Rows []map[string]any; Row map[string]any (first row); Params map[string]string; Today string}` and funcs `lakh` (en-IN grouping, 2 decimals), `bsdate` (AD date → BS `YYYY-MM-DD`; Go table-driven conversion valid for BS 2000–2100), `image` (file id → `/api/w/{ws}/files/{id}` URL). Output = full HTML document with `@page { size: <PageSize> }` and `window.print()` on load.
  - Routes: `POST /api/w/{ws}/files` (multipart `file`) → `{id}`; `GET /api/w/{ws}/files/{id}`; `GET /api/w/{ws}/app/{app}/print/{name}?…` → `text/html`.
- [ ] **Step 1: Write failing tests** — files: save then open returns same bytes; session of workspace B opening A's file → `ErrNotFound`; 21 MB → error. print: template `{{.Row.name}} {{lakh .Row.amount}} {{bsdate .Row.d}}` with row (`<b>x</b>`, 1234567.5, 2024-04-13) → contains `&lt;b&gt;x&lt;/b&gt; 12,34,567.50 2081-01-01`.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: file storage and print templates`.

---

### Task 12: Web app scaffold — API client, login, shell, page renderer, static/breadcrumb regions

**Files:**
- Create: `web/package.json`, `web/vite.config.ts`, `web/index.html`, `web/src/main.tsx`, `web/src/api/client.ts`, `web/src/api/types.ts`, `web/src/shell/{Login.tsx,AppShell.tsx,Nav.tsx}`, `web/src/render/{PageView.tsx,RegionHost.tsx,registry.ts,template.ts}`, `web/src/regions/{StaticRegion.tsx,BreadcrumbRegion.tsx}`, `internal/httpapi/web.go`
- Test: `web/src/render/template.test.ts`, `web/src/render/PageView.test.tsx`

**Interfaces:**
- Consumes: Go JSON shapes from Tasks 7–10 (mirror exactly in `types.ts`: `ClientPage`, `ClientRegion`, `ClientItem`, `ClientButton`, `ClientDA`, `RegionData`, `SubmitResult`, `LOVResult`, `Nav`, `NavEntry`).
- Produces:
  - `api.ts`: `apiGet<T>(path)`, `apiPost<T>(path, body)` (both add `X-APX-Request: 1` — JSON GETs need it too, final-review I3 — `credentials: 'include'`, throws `ApiError{status, message, ref}`), plus typed wrappers `getPage(ws, app, page, params)`, `getRegionData(...)`, `submitPage(...)`, `runProcess(...)`, `getLov(...)`, `uploadFile(ws, file)`.
  - Routes (react-router): `/w/:ws/login`, `/w/:ws/app/:app/page/:page` (query = item params); 401 → redirect to login with `next`.
  - `PageStore` (React context in `PageView.tsx`): `values: Record<string,string>`, `setValue(name, v)`, `hidden/disabled` sets, `refreshRegion(id)` (TanStack Query invalidation key `['region', ws, app, page, id]`), `submit(button)`. Later tasks consume it via `usePage()`.
  - `registry.ts`: `registerRegion(type, Component)`, `registerItem(type, Component)`; unknown type renders a visible "Unsupported region/item type: X" box.
  - `template.ts`: `substitute(tpl: string, values: Record<string,string>, row?: Record<string,unknown>, escape = true): string` — replaces `&NAME.` and `#COL#` (case-insensitive), HTML-escaping values when `escape`.
  - Layout: 12-column Mantine `Grid`; region `col_span`; regions with `parent_static_id` render inside the parent.
  - Go `web.go`: serves embedded `web/dist` (via `//go:embed all:dist` in `web/embed.go`, package `web`, exporting `Dist embed.FS`; commit `web/dist/.gitkeep` and gitignore the rest of `dist` so `go build` works before the first npm build) for non-`/api` paths with SPA fallback to `index.html`. Vite dev server proxies `/api` to `:8080`.
- [ ] **Step 1: Write failing tests** — `template.test.ts`: `substitute('Hi &P1_NAME.', {P1_NAME:'<b>'})` → `'Hi &lt;b&gt;'`; `escape=false` → raw; `#ID#` from row. `PageView.test.tsx` (mock fetch): renders title, static region text, breadcrumb crumbs; unknown region type shows "Unsupported region type".
- [ ] **Step 2: Run** `npm --prefix web test` → FAIL.
- [ ] **Step 3: Implement** scaffold (`npm create vite` React-TS template, then add deps from Tech Stack).
- [ ] **Step 4: Run** tests → PASS; `npm --prefix web run build` succeeds; `go build ./cmd/apx` embeds it.
- [ ] **Step 5: Commit** `feat: web scaffold, login, shell, page renderer`.

---

### Task 13: Formatting, item components, form region

**Files:**
- Create: `web/src/format/{number.ts,nepali.ts,format.ts}`, `web/src/items/*.tsx` (one per type), `web/src/regions/FormRegion.tsx`
- Test: `web/src/format/number.test.ts`, `web/src/format/nepali.test.ts`, `web/src/items/items.test.tsx`

**Interfaces:**
- Produces:
  - `formatLakh(n: number|string|null, decimals = 2): string` (`Intl.NumberFormat('en-IN')`); `parseNumber(s: string): number|null` (strips grouping commas).
  - `adToBs(iso: string): string` and `bsToAd(bs: string): string` (`YYYY-MM-DD`, via `nepali-date-converter`); `formatValue(value: unknown, format: string): string` for column/item formats: `''`, `number`, `number:N`, `money` (= `number:2`), `date`, `date_bs`, `datetime`, `badge`; `image` handled by renderer.
  - Item components (registered in `registry.ts`): `hidden, text, number, date, select, popup_lov, radio, checkbox, checkbox_group, multi_select, switch, textarea, display_only, password, file, display_image`. All read/write `usePage().values[name]` as strings (checkbox: `'Y'|'N'`; multi: colon-separated like APEX `a:b`; date: `YYYY-MM-DD` or ISO datetime). `date` with `calendar: bs|both` shows a BS picker (month grid built from `nepali-date-converter`) and stores AD. `number` displays lakh grouping on blur, stores plain number string. `select`/`radio`/`checkbox_group` use static `lov` from the page or call `getLov` (re-fetch when any `parent_items` value changes, clearing own value). `popup_lov`: searchable modal list via `getLov` with paging. `file`: uploads via `uploadFile`, stores returned id. `display_image`: `<img src=/api/w/{ws}/files/{id}>`.
  - Deferred to phase 5: `rich_text`, `signature`.
  - `FormRegion`: lays out its items (items whose `region_static_id` equals the region) in a 2-column grid (`settings.columns` overrides); field errors from `SubmitResult.errors` shown under items.
- [ ] **Step 1: Write failing tests** — `formatLakh(1234567.5)` → `'12,34,567.50'`; `formatLakh(null)` → `''`; `adToBs('2024-04-13')` → `'2081-01-01'`; `bsToAd('2081-01-01')` → `'2024-04-13'`; `items.test.tsx`: number item typing `1234567` then blur shows `12,34,567.00` and store holds `'1234567'`; select with `parent_items` re-requests LOV after parent change; checkbox stores `'Y'`.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: formatting, item components, form region`.

---

### Task 14: Report, grid (with saved views), chart regions

**Files:**
- Create: `web/src/regions/{ReportRegion.tsx,GridRegion.tsx,ChartRegion.tsx,CellRenderer.tsx}`, `internal/httpapi/handlers_views.go`
- Test: `web/src/regions/grid.test.tsx`, `internal/httpapi/views_test.go`

**Interfaces:**
- Consumes: `getRegionData`, `formatValue`, `substitute`.
- Produces:
  - `CellRenderer`: `html_expr` via `substitute(expr, values, row, escape)` (raw HTML only when `escape === false`); `link` → in-app navigation with `#COL#`/`&ITEM.` substitution in `items` (target page with `mode=modal` opens as modal — Task 15); `image` format → thumbnail.
  - `ReportRegion`: read-only table, server paging (page size from settings).
  - `GridRegion`: TanStack Table with server-side sort (click header), per-column filter row (text → `contains`, number/date → `gte`/`lte`), column show/hide menu, CSV export of current filter (fetches pages of 1000 and builds CSV client-side), saved views dropdown.
  - Saved views API: `GET /api/w/{ws}/app/{app}/page/{page}/region/{region}/views` → `[{name, config}]`; `PUT …/views/{name}` body `config` (`{sort, filters, hidden_columns}`); `DELETE …/views/{name}`. Scoped to the session user (`apx.saved_view`).
  - `ChartRegion`: ECharts from region data; `chart_type`, `label_column`, `value_columns` (one series per value column); numbers formatted with `formatLakh` in tooltips.
- [ ] **Step 1: Write failing tests** — Go: saved view PUT then GET returns it; user B does not see user A's views. Web (mock fetch): clicking a header sends `sort:[{column:'name',desc:false}]`; typing in the filter sends `contains`; `html_expr: '<b>#NAME#</b>'` with `escape:true` renders literal `<b>`; link column navigates to `/w/demo/app/100/page/3?P3_ID=7`.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: report, grid with saved views, chart regions`.

---

### Task 15: Buttons, submit flow, modal pages, dynamic actions

**Files:**
- Create: `web/src/render/{Buttons.tsx,ModalHost.tsx,submit.ts}`, `web/src/da/engine.ts`
- Test: `web/src/da/engine.test.ts`, `web/src/render/modal.test.tsx`

**Interfaces:**
- Produces:
  - `submit.ts`: `submitPage(button)` posts all current values; applies `SubmitResult`: set `items`, show `messages` (notifications), show `errors`/`page_errors`, then `redirect` (navigate, or open modal if target page is modal), `close_dialog` (close current modal and fire `dialog_closed` on the opener with returned `items`), `refresh` regions.
  - `ModalHost`: renders a modal page (`mode: modal`) inside a Mantine Modal with its own `PageStore`; stack supported (modal from modal). Opening = navigation with a `modal` flag in history state so the opener page stays mounted.
  - DA engine: `bindDynamicActions(page: ClientPage, store: PageStore): () => void` — events `load` (after render), `change` (item value change), `click` (button), `dialog_closed` (on page or a region). `client_condition` types `item_equals {item, value}`, `item_not_null {item}`, `js {expression}` (evaluated with `new Function('values', 'return (' + expr + ')')`). Actions: `show`, `hide`, `enable`, `disable` (`settings.items` / `settings.regions` / `settings.buttons`), `set_value` (`settings.source: static|js|process`, `value`, `process`, `items_to_submit`), `clear`, `refresh` (`settings.regions`), `submit` (`settings.button`), `server_process` (`settings.process`, `items_to_submit`; result items applied), `open_modal` (`settings.target: Nav`), `confirm` (`settings.message`; false → stop remaining actions), `notify` (`settings.message`, `settings.color`), `js` (`settings.code`, called with `(values, api)` where `api = {setValue, refresh, submit}`). Actions run in seq order, awaited.
- [ ] **Step 1: Write failing tests** — DA: change on `P4_TYPE` with condition `item_equals P4_TYPE=RING` shows `P4_SIZE` (true branch) else hides it (false branch); `confirm` returning false stops a following `submit`; `server_process` posts only `items_to_submit` and applies returned items. Modal: submit result `close_dialog:true` closes modal and opener's `dialog_closed` DA refreshes region `orders`.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: submit flow, modal pages, dynamic actions`.

---

### Task 16: JSON-schema form region and print links

**Files:**
- Create: `web/src/regions/JsonFormRegion.tsx`, `internal/runtime/jsonform.go`
- Modify: `internal/httpapi/handlers_page.go` (schema route), `web/src/render/Buttons.tsx` (print target)
- Test: `internal/runtime/jsonform_test.go`, `web/src/regions/jsonform.test.tsx`

**Interfaces:**
- Produces:
  - `(*Engine).JSONFormSchema(ctx, s, appID, pageNo int, regionID string, items map[string]string) (schema, uiSchema json.RawMessage, err error)` — runs region `settings.schema_sql` (returns columns `schema`, `ui_schema` jsonb) in a workspace tx with binds; region must be visible. Route `POST …/page/{page}/region/{region}/schema`.
  - `JsonFormRegion`: `@rjsf/mantine` form; initial data = `JSON.parse(values[settings.item] || '{}')`; on change writes `JSON.stringify(data)` to `settings.item` (so normal form_dml saves it into a `jsonb` column); schema validation errors block page submit (register a pre-submit validator in `PageStore`).
  - Buttons/links with `target.url` starting `print:` (`print:<template>?P5_ID=&P5_ID.`) open `/api/w/{ws}/app/{app}/print/<template>?…` in a new tab.
- [ ] **Step 1: Write failing tests** — Go: schema returned for visible region; `schema_sql` absent from `ClientPage` JSON. Web: editing a field updates the bound item's JSON string; required field missing blocks submit.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat: JSON-schema form region and print links`.

---

### Task 17: Demo workspace, sample app, `apx dev` hot reload

**Files:**
- Create: `demo/schema.sql`, `demo/seed.sql`, `demo/demo_test.go`, `demo/app/app.yaml`, `demo/app/pages/p00001-home.yaml`, `p00002-orders.yaml`, `p00003-order-detail.yaml`, `p00004-order-form.yaml`, `p00005-update-status.yaml`, `scripts/demo-setup.ps1`, `internal/httpapi/handlers_dev.go`
- Modify: `cmd/apx/main.go` (`apx dev`), `web/src/main.tsx` (dev reload listener)
- Test: `demo/demo_test.go` (package `demo_test`)

**Interfaces:**
- `ws_demo` schema: `customer(id serial pk, name, phone, city)`, `jewelry_type(id, name)`, `craftsman(id, name, active bool)`, `order_status(id, name, seq)`, `orders(id serial pk, customer_id, jewelry_type_id, status_id, order_date date, delivery_date date, estimate_price numeric(14,2), gold_karat int, photo_file_id uuid, stone_data jsonb, remarks text)`, `order_status_log(id, order_id, status_id, craftsman_id, gold_wt_issued numeric(10,3), note, changed_by text default apx_api.app_user(), changed_at timestamptz default now())`, `json_schema(id, name, schema jsonb, ui_schema jsonb)`, view `v_order_list`, function `order_set_status(p_order_id int, p_status_id int, p_craftsman_id int, p_gold_wt numeric, p_note text) returns void` (raises `'Gold weight must be positive'` when `p_gold_wt <= 0`). Seed: 50 customers, 200 orders (`generate_series`), stone schema with fields `stone_type` (enum Diamond/Ruby/Emerald), `carat` (number, required), `pcs` (integer).
- App 100 "Demo ERP" (exit criteria of spec §7 phase 1):
  - P1 Home: chart (orders by status, bar) + static welcome with `&APP_USER.`.
  - P2 Orders: grid over `v_order_list`, status select filter item, link to P3, button "New order" → P4 modal; `dialog_closed` DA refreshes grid.
  - P3 Order Detail: summary report (estimate price column `auth_key: CostPrice_View`, format `money`; order date also `date_bs`), photo `display_image`, child report of `order_status_log`, buttons Edit → P4, Update status → P5 (`auth_key: Order_UpdateStatus`), Print job card (`print:job_card?P3_ID=&P3_ID.`).
  - P4 Order Form (modal): form region on `orders`; items customer (`popup_lov`), type (`select`), order/delivery date (`date`, `calendar: both`), estimate price (`number`), karat (`radio` 14/18/22/24), photo (`file`), remarks; validations: required customer, delivery date ≥ order date (`sql_error`); form_fetch + form_dml; close_dialog.
  - P5 Update Status (modal): status select, craftsman select (LOV active craftsmen), gold weight number, note, JSON form on `P5_STONE_DATA` (schema id 1); process `sql`: `select order_set_status(:P5_ID::int, :P5_STATUS::int, :P5_CRAFTSMAN::int, :P5_GOLD_WT::numeric, :P5_NOTE)` + `update orders set stone_data = :P5_STONE_DATA::jsonb where id = :P5_ID::int`; close_dialog.
  - Print template `job_card` (A5): order, customer, type, BS + AD dates, lakh price, photo, stone rows.
  - Nav: Home, Orders. Permissions: `Order_View` (app), `Order_Edit` (P4), `Order_UpdateStatus` (P5), `CostPrice_View`. Users (via script): `admin` (all), `viewer` (`Order_View` only).
- `scripts/demo-setup.ps1`: `apx migrate; apx workspace create demo; psql -f demo/schema.sql -f demo/seed.sql (as admin, SET ROLE ws_demo); apx import demo demo/app; apx user add …; apx group grant …`.
- `apx dev <ws> <dir>`: runs `serve` with `APX_DEV=1`, watches `<dir>` with fsnotify (debounce 300 ms) → `yamlio.ImportDir` → cache invalidated by NOTIFY → `GET /api/dev/events` (SSE, dev only) sends `reload`; web listens in dev and reloads the current page data. Import errors are printed and sent as SSE `error` events (no reload).
- [ ] **Step 1: Write failing test** `TestDemoApp`: provisions a fresh test workspace from `demo/schema.sql` + `seed.sql` (schema name substituted), imports `demo/app`; as `admin`: render P2 → grid data returns 25 rows / total 200; render P3 for order 1 includes `estimate_price`; as `viewer`: P3 lacks `estimate_price` column and P5 → 403; submit P5 with gold weight `0` → `PageErrors == ["Gold weight must be positive"]`; with `1.5` → new `order_status_log` row and `stone_data` updated; print `job_card` contains BS date.
- [ ] **Step 2: Run** `go test ./demo/ -run TestDemoApp` → FAIL.
- [ ] **Step 3: Implement** schema, seed, YAML, script, dev mode.
- [ ] **Step 4: Run** → PASS; run `scripts/demo-setup.ps1` against the local Postgres and `apx dev demo demo/app`; editing a page title in YAML updates the open browser within ~1 s.
- [ ] **Step 5: Commit** `feat: demo ERP sample app and dev hot reload`.

---

### Task 18: End-to-end smoke tests and README

**Files:**
- Create: `e2e/package.json`, `e2e/playwright.config.ts`, `e2e/demo.spec.ts`, `README.md`

**Interfaces:**
- Consumes: running `apx serve` with demo workspace (config `webServer` starts `go run ./cmd/apx serve`; assumes `scripts/demo-setup.ps1` ran against `APX_ADMIN_DSN`).
- [ ] **Step 1: Write the E2E tests** (`demo.spec.ts`), one per exit criterion:
  - login as `admin` → Orders grid shows 25 rows; filter by status narrows rows; sort by customer.
  - New order modal: missing customer shows field error; fill (popup LOV search, BS date pick, price `150000` shows `1,50,000.00`, photo upload) → save closes modal → grid refreshed with new row.
  - Order detail: photo visible; Update status modal with JSON stone form (carat required) → save → status log row appears.
  - Print job card opens a page containing the BS date.
  - login as `viewer` → no "Update status" button, no estimate price column.
- [ ] **Step 2: Run** `npx --prefix e2e playwright test --trace off` → all PASS (fix any defects in owning task code, with a regression test there).
- [ ] **Step 3: Write `README.md`**: prerequisites (Go 1.26, Node 22, Postgres 17), env vars, `scripts/demo-setup.ps1`, `apx dev`, test commands (`go test ./...`, `npm --prefix web test`, e2e), YAML authoring reference (link to the Task 3 settings key list in `internal/meta/types.go` doc comments).
- [ ] **Step 4: Run** full suite: `go test ./...`, `npm --prefix web test`, e2e → PASS.
- [ ] **Step 5: Commit** `test: end-to-end demo smoke tests; docs: README`.
