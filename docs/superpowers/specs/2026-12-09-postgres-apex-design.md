# Postgres APEX-style Application Framework — Design

Date: 2026-12-09
Status: Draft for review
Working name: **apx** (framework schema `apx`; product name TBD)

## 1. Intent

Build an Oracle APEX–style, metadata-driven application platform on PostgreSQL. Applications (pages, regions, items, LOVs, validations, processes, dynamic actions, permissions) are rows in a framework schema. A single runtime reads that metadata and renders working screens. Business logic lives in SQL and PL/pgSQL inside the client's workspace schema.

**Why:** fast delivery once the framework exists. A new ERP module, dashboard, or form should be mostly metadata plus SQL, not hand-written frontend/backend code. ERP, dashboards, and data-entry forms are the target workload.

**Who:**

| Role | Who | Works how |
|---|---|---|
| Framework builder | The author | Go, TypeScript, SQL. Builds the engine once. |
| Solution builder | The author / their team | Builds client ERPs on the engine: metadata + SQL + PL/pgSQL. Developer mode. |
| Customizer | Low-technical person (client admin, junior consultant) | Safe, guided changes only. Simple mode. |
| End user | Client staff | Uses the generated apps. |

**Scope of this design: the framework only.** No client application is built here. RB (jewelry manufacturer + showroom, currently on Oracle APEX: Store app 100, Call Center 101, Photo Album 111, Customer InFlow 107) is the **requirements reference**: the framework must be able to express an app like RB's without custom code. The RB migration inventory at `sandapop11/rb-apex: docs/migration/inventory/` (page specs, component counts, findings) is the checklist. Building RB's app, migrating its data, and porting its PL/SQL are separate future projects that will use this framework.

To prove each phase, the framework ships a small **sample app** ("demo ERP") in its own demo workspace with synthetic data. It is modeled on RB's common patterns (order list, master-detail view, modal data-entry form, status update with a JSON-schema sub-form, lookup admin, dashboard), but generic and not RB's schema.

## 2. Goals, non-goals, anti-goals

**Goals**
- APEX mental model: workspace → schema; apps → pages → regions → items; SQL with `:ITEM` bind variables; declarative processes, validations, dynamic actions, authorization.
- Solution builder can write region SQL nearly as they would in APEX (after Oracle → Postgres syntax), with `:P23_ORDER_ID`-style binds.
- One Postgres database hosts the framework and all client workspaces.
- Customizer can add fields, change a field's type safely, and show more data, without breaking data and without losing changes on upgrade.
- A base app (any ERP built on the framework) can be upgraded under a client's customizations.
- Covers every requirement in RB's inventory generically (component types, Nepali dates, lakh format, JSON-schema forms, print, files, jobs, permission keys, multiple apps per workspace).
- Safe by default: SQL never leaves the server, binds only, per-workspace Postgres role isolation, server-enforced permissions.

**Non-goals (for now)**
- Multi-database or sharded hosting; thousands of tenants.
- Drag-and-drop pixel-perfect page designer. Layout is a grid of regions.
- Offline/mobile-native apps (a responsive web UI and PWA install are enough).
- Compatibility with APEX export files or Oracle SQL. We port by hand, using the inventory.
- A public marketplace or third-party plugin ecosystem.
- Building RB's app, migrating RB data from Oracle, or porting RB's PL/SQL (future projects on top of this framework).

**Anti-goals (would make this a failure even if it works)**
- Customizer can corrupt or lose production data with one click (e.g. an unchecked type change).
- Client customizations get overwritten or block the upgrade of the base app.
- Framework so generic that real ERP pages (like RB's) need custom code anyway, so nothing is faster than writing React by hand.
- One client's SQL can read another client's data.
- Building the visual builder before the runtime proves itself on realistic ERP pages.

## 3. Constraints

- **Stack (decided):** Go gateway + React/TypeScript frontend + logic and metadata in PostgreSQL. The author is strong in TypeScript and prefers Go's quick compile and safety for the server; Rust was rejected for compile time.
- **Database (decided):** one Postgres database. Framework schema holds metadata, framework tables, functions, procedures. Each client = one workspace = its own schema (APEX parsing-schema model).
- **Deployment (my call):** the same build runs either as one central server hosting many workspaces or as a separate install per client (e.g. on a client's office network). Nothing in the framework assumes one or the other; config chooses storage, TLS, and connector endpoints.
- **Requirements from the RB reference that must be first-class framework features**, not one-offs:
  - Nepali (Bikram Sambat) date display and picker; dates stored as normal AD `date`/`timestamptz`.
  - Indian/lakh number formatting (`en-IN`).
  - JSON-schema-driven forms editing `jsonb` columns (`STONE_DATA`, `METAL_DATA`; 7 regions in RB, including top pages P23 and P26).
  - Printable templates: price tags, job cards, finance summaries (today HTML built in PL/SQL).
  - File/image storage (KYC documents, product photos, signatures) outside the database server filesystem.
  - Scheduled jobs (sales pull every 2 min from SQL Server, gold price pulls, daily SMS, daily reports).
  - Permission-key authorization (RB's 29 schemes are almost all "user has permission KEY").
  - Several apps sharing one workspace's tables (Store, Call Center, Photo Album, Customer InFlow).
  - Custom login rules (legacy password hash migration, network restriction, session values at login).
- Target data scale per workspace: up to a few million rows (RB is ~830k rows, ~200 MB). Correctness and dev speed matter more than raw performance.

## 4. Approaches considered

| | Approach | Trade-off | Decision |
|---|---|---|---|
| **A** | **Go gateway + React/TS renderer; metadata and logic in Postgres; pages delivered as JSON** | Two languages; author learns Go (gateway is thin, so cost is small). Safe, single binary, strong for background jobs; frontend stays in the author's strongest language. | **Chosen** |
| B | Same architecture, Node (Fastify) gateway | One language, shared types; weaker runtime safety, heavier dependency upkeep. | Rejected — author preferred Go's safety; gateway is thin so swapping later is cheap since the contract is JSON. |
| C | Classic APEX: PL/pgSQL generates HTML, htmx on the client | Least frontend code; weak for interactive grids, dashboards, builder UI; HTML in PL/pgSQL is painful (RB already suffers from this). | Rejected |
| — | Fork NocoBase / Appsmith / Budibase | Fast start, but none follow workspace-per-schema + logic-in-database; fighting their model would cost more than it saves. | Rejected |

## 5. Architecture

```
 Browser (React/TS renderer + builder)
        │  JSON over HTTPS (page metadata, region data, process calls)
        ▼
 Go gateway (single binary, serves the React build too)
   - auth & sessions        - metadata cache (LISTEN/NOTIFY invalidation)
   - bind translation       - file storage adapter (S3/MinIO or disk)
   - job scheduler          - print/PDF rendering    - connectors (later)
        │  pgx pool as apx_gateway (framework only) + one pool per workspace
        │  logging in as ws_<x> (all workspace SQL; see §5.1)
        ▼
 PostgreSQL 17 — one database
   apx        framework metadata, users/sessions, engine functions (owner: apx_owner)
   apx_api    functions workspaces may call (like APEX_UTIL / APEX_STRING)
   ws_rb      example client workspace: tables, views, PL/pgSQL (owner/role: ws_rb)
   ws_<next>  next client ...
```

### 5.1 Database layout and roles

> **Amended 2026-12-10 (phase-1 final review, finding C1).** The original design had `apx_gateway` hold membership in every workspace role and run workspace SQL after `SET LOCAL ROLE ws_<x>`. Postgres checks `SET ROLE` against the *session* user, so workspace SQL could `set_config('role', 'ws_other', true)` or `RESET ROLE` back to `apx_gateway` (reading every workspace and `apx.app_user`), and session-level settings or temp tables it created survived on the pooled connection. The connection model below replaces it.

- `apx_owner` owns `apx` and `apx_api`. Not used at runtime except via `SECURITY DEFINER` functions.
- `apx_gateway` is the gateway's login role for framework work only (metadata, users, sessions, session state, files). It is a member of **no** workspace role and **never executes workspace SQL**. On `apx.app_user` it may update only `password_hash`, `legacy_hash` and `last_login`.
- Each workspace has a **LOGIN** role `ws_<name>` that owns schema `ws_<name>` and is a member of no other role. Workspace roles have **no** access to `apx` tables; they may execute `apx_api` functions. Its password is derived, never stored: `hex(HMAC-SHA256(key = APX_WORKSPACE_SECRET, msg = "ws:" + name))` (`APX_WORKSPACE_SECRET` falls back to `APX_GATEWAY_PASSWORD`). Provisioning sets it as a SCRAM-SHA-256 verifier (the plaintext never appears in a statement); `apx migrate` re-syncs every workspace role (LOGIN, password, no `apx_gateway` membership) — rotating the secret requires that re-sync.
- Workspace SQL runs on a **per-workspace connection pool** whose session user is `ws_<name>`: created lazily from `APX_DSN` with user/password replaced, small (`APX_WORKSPACE_POOL_SIZE`, default 4), closed when idle. Because the session user is the workspace role, `SET ROLE` / `SET SESSION AUTHORIZATION` to any other role fails (`42501`). Pools use pgx `QueryExecModeExec` with no statement cache (workspace tables change shape; several workspaces share SQL texts).
- Every connection is reset with `DISCARD ALL` when it goes back to its pool, so session-level settings, prepared statements, advisory locks or temp tables made by workspace SQL never reach the next request. In addition `PUBLIC` has no `TEMPORARY` privilege on the database.
- Per request, inside one transaction on the workspace's pool (no `SET ROLE`):
  ```sql
  BEGIN;
  SET LOCAL search_path = ws_rb, apx_api;
  SELECT set_config('apx.user', 'sandeep', true),
         set_config('apx.app_id', '100', true),
         set_config('apx.session_id', '...', true);
  SET LOCAL statement_timeout = '30s';
  -- region query / process / validation
  COMMIT;
  ```
  The gateway also verifies `session_user = 'ws_rb'` before running anything.
- Operators should restrict `ws_*` roles in `pg_hba.conf` to the apx database and the gateway host.
- `apx_api.v('APP_USER')`, `apx_api.v('P23_ORDER_ID')`-style accessors read session context, mirroring APEX's `v()`.
- **Session state (my call):** like APEX, item values persist server-side per session in `apx.session_state(session_id, app, item, value)`. Request item values are written there on submit/AJAX; `v()` reads request values first, then stored session state. This keeps the APEX mental model (cross-page item reads such as RB's P77 reading `:P31_LOT_NO`, and `v()` in PL/pgSQL) at small cost. Pages can still clear their own state (APEX "clear cache").
- A workspace may contain several apps sharing its tables (RB: Store, Call Center, Photo Album, Customer InFlow).

### 5.2 Metadata model (schema `apx`)

Core tables (names indicative):

- `workspace`, `workspace_schema`
- `app` (id, workspace, alias, name, version, home page, auth settings, theme options)
- `page` (app, page_no, alias, title, mode normal|modal, parent page for breadcrumb, auth key, page-level JS/CSS)
- `region` (page, static_id, type, title, parent region, grid position, source SQL / table, settings jsonb, condition, auth key)
- `region_column` (region, column, heading, format, link target, hidden, auth key, escape)
- `item` (page, name e.g. `P23_ORDER_ID`, type, label, region, source (column/SQL/static), default, LOV, required, format, settings jsonb, auth key, condition)
- `button` (page, region, name, action submit|redirect|DA, target page + params, auth key, condition)
- `process` (page, sequence, point (on-load|on-submit|ajax), type, code SQL, items-to-return, condition (button/SQL), success/error messages)
- `validation` (page, item, type, expression, message, condition)
- `computation` (page, item, point, SQL/static)
- `dynamic_action` + `da_action` (event, selector, condition, true/false actions)
- `lov` (app, name, type static|sql, static values or SQL returning display/return)
- `permission`, `user_group`, `group_permission`, `app_user` (per workspace)
- `nav_menu` (app, tree of entries → page + auth key)
- `app_item`, `app_process` (after-login, before-header)
- `print_template` (app, name, data SQL, HTML template, page size)
- `job` (workspace, schedule cron, SQL to run, enabled, last run, log)
- `file` (workspace, storage key, mime, size, owner, created)
- `customization` (see §6)
- `schema_change` (see §6)

Every customizable metadata row has a **stable `static_id`** (string, unique within its parent), never relying on serial IDs, so upgrades and customizations can match rows across versions.

### 5.3 Runtime request flow

1. **Load page:** `GET /api/w/{ws}/app/{app}/page/{page}` → Go returns the *effective* page metadata (base + customizations, see §6) filtered by the user's permissions. **SQL text is never sent to the browser.**
2. **Region data:** `POST .../region/{static_id}/data` with item values, paging, sort, filters. Go wraps the region SQL as a subquery — `SELECT * FROM (<region sql>) q WHERE <filters> ORDER BY <sort> LIMIT/OFFSET` — translating `:ITEM` binds to `$n` parameters. Values come only from the request's item values, app items, or session context.
3. **Form fetch:** automatic row fetch by table + primary key metadata, or a custom SQL.
4. **Submit:** client posts item values + button name. Server runs, in one transaction: computations → validations → processes (in sequence, honoring conditions). Errors return item-level and page-level messages. Success returns item values to set, messages, and a navigation instruction (redirect, close dialog, refresh regions).
5. **AJAX process:** `POST .../process/{static_id}` — used by dynamic actions ("execute server SQL", "set value from SQL").

**Bind and substitution rules (security):**
- In SQL: only `:NAME` binds. No `&ITEM.` string substitution inside SQL, ever.
- In display templates (static content, HTML expressions, link text): `&ITEM.` / `#COLUMN#` substitution allowed, **HTML-escaped by default**; raw HTML must be an explicit per-column/per-region flag set in developer mode. (RB has 45 unescaped report columns today — an XSS exposure the new build must not copy.)

### 5.4 Component catalogue (React)

Region types, sized from RB usage:

| Region | RB count | Notes |
|---|---|---|
| Static content / template | 86 | Markdown/HTML template with escaped substitutions |
| Report (classic) | 83 | Paged read-only table, column formats, links, conditional columns |
| Breadcrumb | 55 | Auto from page parent chain |
| Form | 35 | Auto fetch/DML from table + PK |
| Chart | 29 | ECharts; bar/line/pie/area/KPI from SQL |
| Grid (interactive report + interactive grid unified) | 36 | Sort, filter, column show/hide, saved views per user, CSV/Excel export; `editable` flag for row DML |
| Faceted search | 14 | Facets from columns/LOVs driving a report/grid/cards region |
| JSON-schema form | 7 | Schema from a table row; edits a `jsonb` column |
| Cards | 1+ | Image + title + badges (showroom items) |
| List / menu, dynamic content, region selector | small | |

Item types: hidden, text, number (lakh format), date/datetime (AD with Nepali BS display + picker toggle), select (LOV), popup LOV (server-side search, paged), radio, checkbox, checkbox group, switch, multi-select, textarea, rich text, display only, password, image/file upload, display image, signature capture.

Dynamic action events: page load, change, click, dialog closed, region refreshed, custom. Actions: show/hide, enable/disable, set value (static/SQL/JS expression), clear, refresh region, submit page, execute server SQL (with items to submit/return), open modal, confirm, notify, set focus, **execute JavaScript** (developer-authored code stored in metadata; trusted, never editable in simple mode).

Modal pages: open with parameters, return values on close, parent refreshes named regions — RB has 73 modals and they are the main data-entry pattern.

### 5.5 Authentication and authorization

- Framework login per workspace: `app_user` with argon2id hashes, server-side sessions (table in `apx`, httpOnly secure cookie, idle + absolute timeout).
- **Login hook:** optional workspace SQL function called at login (receives user name, client IP, headers) for custom rules: accept/reject, set app items, stamp last access. Plus a **legacy-hash verifier hook** so imported users can log in once with an old hash and be rehashed to argon2id. (RB example: `SHA-256(user||password||U_KEY)` hash, LAN-only with named exceptions.)
- **Authorization = permission keys.** A user belongs to groups; groups grant permission keys (`Order_View`, `Order_Edit`, …). Any app/page/region/column/item/button/menu entry can require a key; negation supported (`!Customer_Mask`). Custom authorization via SQL function for the few exceptions.
- Enforcement is server-side: metadata sent to the browser is already filtered; data and process endpoints re-check region/page keys.
- SSO/OIDC: later.

### 5.6 Development workflow (phase 1 decision)

Metadata's source of truth at runtime is the database. Before the builder exists, apps are authored as **YAML files in git** (one file per page, plus app-level files), loaded with `apx import`, with **hot reload** in dev (file watcher → import → NOTIFY → cache refresh → browser reload). `apx export` writes the DB back to the same YAML layout, so the builder (phase 2) and hand-editing can coexist and apps stay diffable in git. Export/import is also how apps move between environments and how a base app version is published.

**Amended by phase 2:** for development the YAML files in git are the source of truth and the builder edits those files, not the database; see [the phase-2 builder spec, "Amendment to main spec §5.6"](2026-12-11-phase2-builder-design.md#amendment-to-main-spec-56).

### 5.7 Platform services

- **Files:** `apx.file` + storage adapter (S3-compatible such as MinIO, or local disk). Upload items store the file id. Images served through the gateway with permission checks.
- **Print/PDF:** `print_template` = data SQL + HTML template rendered in Go (`html/template`) → browser print view, or PDF via headless Chromium. Covers price tags, job cards, finance summaries.
- **Jobs:** cron-scheduled SQL run by the Go scheduler as the workspace role, with run log and failure alerting. Connector job types (pull from an external database such as SQL Server, or an HTTP API → upsert into workspace tables), covering feeds like RB's sales and gold-price pulls.
- **Audit:** `apx_api.enable_audit('table')` installs a generic row-change audit trigger into a workspace audit table; standard `created_by/at`, `updated_by/at` filled from session context.
- **Generic lookup editor:** one region type over any table with editable-grid DML (RB has 12 admin pages that are each exactly this).
- **Formatting:** number, currency, date, and Nepali date formats are column/item settings rendered in the UI, not SQL `TO_CHAR` calls.

## 6. Customization layer and simple mode

**Layering.** Base app metadata (e.g. "Jewelry ERP v1.3") is installed into a workspace and stays read-only to the customizer. Customizations are stored separately as patches:

```
apx.customization(workspace, app, target_type, target_static_id, op, payload jsonb, created_by, created_at, active)
  op: add | modify | hide
```

The runtime builds *effective metadata* = base + active patches, cached per app. Upgrading the base app replaces base rows and replays patches; a patch whose target no longer exists is flagged for review, not silently dropped.

**Simple mode (customizer) scope:**
1. **Add field** to an entity → `ALTER TABLE ws_x.<table> ADD COLUMN …` + item on the form + optional column in lists.
2. **Change field type** (e.g. date → text, text → number) → mandatory **dry-run preview**: count and list rows that would fail conversion; block or require explicit confirmation; run `ALTER COLUMN … TYPE … USING …` in a transaction.
3. **Show more data** → show hidden columns, add columns from the same table, or one level of lookup (Invoice → Customer name). Deeper joins are developer work.
4. Reorder/hide/relabel fields, change list filters/sort defaults.

**Base app packages (my call).** A base app version is a package: metadata (YAML) + ordered, versioned DDL/PL/pgSQL migration scripts for the workspace schema + a version number (semver). Installing or upgrading runs base migrations first, then replays customer `schema_change` records and metadata patches. If a base migration touches a column the customizer has changed (tracked in `schema_change`), the upgrade stops before applying anything and reports the conflict for a developer to resolve; it never silently overwrites.

Every schema change is recorded in `apx.schema_change` (who, when, DDL, reverse DDL where possible, preview result) so it can be audited, replayed on a fresh install/upgrade, and rolled back. Simple mode never exposes SQL, JavaScript, processes, or permissions.

Custom fields are **real Postgres columns** in the workspace schema (not a JSON blob), so reports and SQL stay normal.

## 7. Phases

Each phase ends with something usable. The architecture above is designed up front so early phases don't block later ones (notably: stable static ids and the customization layer are in the metadata model from phase 1).

| Phase | Delivers | Exit criteria |
|---|---|---|
| **1. Core engine + runtime** | DB layout + roles; metadata model (complete, incl. static ids and customization tables); Go gateway (auth, sessions, session state, permissions, page/region/process APIs, bind translation, metadata cache); React renderer for: static, report, breadcrumb, form, grid (read + filters + saved views), chart, JSON-schema form, modal pages; core item types incl. Nepali date + lakh number + file upload; LOVs; validations; computations; processes; core dynamic actions; local-disk file storage; basic print template; YAML import/export + hot reload; demo workspace + sample app | Sample app runs: **order list** (grid with filters), **master-detail view** (report + child regions + images), **modal add/edit form** (LOVs, validations, file upload, close-and-refresh), **status update modal** (JSON-schema sub-form + server process), **printable job card**; all defined only in YAML + SQL + PL/pgSQL; permission keys enforced on page/region/item/button; a second workspace cannot see the first's data |
| 2. Builder (developer mode) | Web UI to create/edit apps, pages, regions, items, LOVs, processes, DAs, permissions; itself built on the engine; SQL editor with validation | A new CRUD module (list + modal form + lookup) built entirely in the builder in under an hour |
| 3. Customization + simple mode | Patch layer, effective-metadata merge, base app packages with migrations, upgrade replay + conflict detection, add field / type change with preview / show more data | Customizer adds a field and changes a type in the sample app; a new base version upgrades and keeps both |
| 4. Dashboards | KPI cards, more chart types, dashboard filters, faceted search, cards region | Sample app has an order dashboard and a customer dashboard with filters |
| 5. ERP extras | Editable grid DML, generic lookup editor, full print templates + PDF, object storage (S3/MinIO), jobs + connectors (external SQL Server, HTTP), audit helper, approvals/workflow, signature capture | Sample app: price tag + job card PDF, a scheduled pull from an external SQL Server, lookup admin pages, an approval flow |

**Phase 1 includes small versions of file storage and print (my call)**, because ERP data-entry pages almost always need a photo upload and a printable document: a local-disk storage adapter and HTML print templates (browser print). Object storage, PDF, and the full print system stay in phase 5.

After phase 5, the framework covers every requirement in the RB inventory, and the RB app can be started as its own project.

## 8. Decided vs left to the builder

**Decided with the author**
- Go gateway + React/TS frontend + logic/metadata in Postgres (Approach A).
- One DB; framework schema + one schema per client workspace; APEX parsing-schema model.
- Customizer scope: add fields, change field type, show more data.
- Framework only. RB's inventory is the requirements reference; the RB app is a future project.

**My calls (flagged for review)**
- Sample "demo ERP" app with synthetic data proves each phase.
- Same build supports a central multi-workspace server and per-client installs.
- APEX-style server-side session state for item values.
- Base app packages = YAML metadata + versioned migrations; upgrade stops on conflict with customizer changes.
- Phase 1 includes local-disk file upload and basic HTML print.
- Framework schema name `apx` (avoids confusion with Go driver `jackc/pgx`).
- Pages as JSON + generic React renderer; SQL never sent to the client.
- `:ITEM` binds only in SQL; escaped substitution in templates.
- Interactive report and interactive grid unified into one grid component.
- Phase 1 authoring in YAML + hot reload; builder in phase 2.
- Custom fields as real columns; type changes always previewed.
- Stable string `static_id` on all metadata rows.
- PostgreSQL 17; ECharts for charts; react-jsonschema-form (or custom) for JSON-schema regions.

**Left to the builder**
- Go router and libraries (stdlib `net/http` vs chi), React component library and styling system, state management.
- Exact REST/JSON shapes, YAML file layout, metadata column names.
- Sample app's schema and synthetic data.
- PDF engine choice (headless Chromium vs alternative).
- Theme/visual design (a separate design pass, once the renderer exists).
