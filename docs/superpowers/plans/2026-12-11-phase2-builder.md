# Phase 2 — Builder (Developer Mode) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An APEX-style Page Designer that edits the YAML files of the app served by `apx dev`, itself running as an APX app in a reserved `builder` workspace, with live preview.

**Architecture:** A new Go package `internal/appdir` owns the app directory: it serialises watcher re-imports and builder saves, imports into the DB *before* writing files, and skips re-imports whose content it already imported. A new package `internal/builder` exposes a JSON API under `/api/w/builder/builder/` (mounted only by `apx dev`), backed by `yamlio` and `appdir`. The builder UI is an embedded APX app (YAML) whose pages use lazily loaded `builder_*` React region types. Items gain `col_span` / `new_row`.

**Tech Stack:** existing (Go 1.26, pgx v5, yaml.v3, fsnotify, React 18, Mantine 8, TanStack Query, Vitest, Playwright) plus `@dnd-kit/core` + `@dnd-kit/sortable` (drag and drop) and `@uiw/react-codemirror` + `@codemirror/lang-sql` + `@codemirror/lang-yaml` (code editors). Builder-only web code is code-split (dynamic `import()`).

**Spec:** `docs/superpowers/specs/2026-12-11-phase2-builder-design.md` (all of it), amending `docs/superpowers/specs/2026-12-09-postgres-apex-design.md` §5.6. Phase-1 plan for conventions: `docs/superpowers/plans/2026-12-09-phase1-core-engine.md`.

## Global Constraints

- Everything in the phase-1 plan's Global Constraints still holds (roles, per-workspace pools, CSRF header `X-APX-Request: 1`, error mapping, cookie flags).
- Builder workspace name `builder`; builder app id `999999`; permission key `Builder`. Constants: `yamlio.BuilderWorkspace = "builder"`, `yamlio.BuilderAppID = 999999`, `builder.PermissionKey = "Builder"`.
- Builder routes exist only under `apx dev` (`httpapi.Deps.Builder != nil`). `apx serve` never imports the builder app and never mounts builder routes.
- Every builder route requires: a session of workspace `builder`, permission `Builder`, and header `X-APX-Request: 1` (GETs included).
- Builder region types are named `builder_*`. `yamlio` rejects any `builder_*` region, and app id `999999`, outside workspace `builder`.
- Session cookie `apx_session` gets `Path=/api/w/<ws>/` (was `/`).
- Item `col_span`: integer 0–12 (0 = default); item `new_row`: boolean. Default item width = `max(1, floor(12 / columns))`, `columns` = region `settings.columns` (default 2).
- Builder file writes: canonical export encoding (`yamlio` encoder, indent 2), temp file + rename; import into DB first, write files only if import succeeded.
- Base-version check: SHA-256 hex of the file's bytes on disk. Mismatch → HTTP 409. Invalid metadata or failed import → HTTP 422. Bad request shape/path → 400.
- References are never rewritten. Renumber/delete touch only the page's own file (and the renamed file).
- Raw-file paths accepted by the builder: exactly `app.yaml` or `pages/<name>.yaml` where `<name>` has no `/`, `\`, or `..`.
- SQL validation never executes the statement (Parse/Describe only), runs as the target workspace role, read-only.

## Review Focus

1. **Raw file path escape:** `GET/PUT file?path=` with `../app.yaml`, `pages/../../x.yaml`, `C:\x.yaml`, `/etc/x.yaml`, `pages\x.yaml` must be 400 and touch nothing. → test in Task 6 (`TestFilePathRejected`).
2. **Atomic invalid save:** saving a page that fails validation or DB import (duplicate region `static_id`, unknown field, `col_span: 13`) must return 422 with the message, leave the file byte-identical and the DB app unchanged. → test in Task 6 (`TestSaveInvalidWritesNothing`).
3. **SQL validate must not run SQL:** validating `delete from t` / `update t set …` leaves rows intact; it runs as the target workspace role, so `select * from apx.app_user` fails. → test in Task 7 (`TestValidateDoesNotExecute`, `TestValidateRunsAsWorkspace`).
4. **Builder auth on every route:** no cookie → 401; a `demo` session → 401; a `builder` session without `Builder` → 403; missing CSRF header on a GET → 403; under `apx serve` (no `Builder` dep) → 404. → test in Task 5 (`TestBuilderRoutesGuarded`).
5. **Builder state survives dev reload:** a save triggers SSE `reload` for the target app; the open designer (builder app) must not re-fetch its page and lose unsaved state; only the target app's queries are invalidated. → test in Task 9 (`devReload invalidates only the event's app`).

---

## File Structure

```
internal/db/migrations/0006_item_layout.sql   item col_span, new_row
internal/meta/types.go, load.go               Item.ColSpan, Item.NewRow
internal/runtime/page.go                      ClientItem col_span/new_row
internal/yamlio/yamlio.go                     ReadFS/Loaded, ImportApp, Validate, Encode*, builder rules
internal/yamlio/fsread.go                     fs.FS reading (split out of yamlio.go)
internal/appdir/appdir.go                     Dir: Reimport, Update, Hash (lock + digest)
internal/builder/api.go                       API struct, Mount, guard-independent handlers, JSON helpers
internal/builder/pages.go                     app/page/lov/nav/file/delete/references handlers
internal/builder/refs.go                      References(app, no)
internal/builder/schema.go                    tables, columns, sql/validate
internal/builder/wizard.go                    Generate (create-page templates)
internal/builder/app/                         embedded builder APX app (app.yaml, pages/*.yaml) + embed.go
internal/httpapi/server.go, handlers_auth.go  Deps.Builder, builder guard, cookie path
cmd/apx/dev.go                                appdir wiring, builder workspace bootstrap
web/src/render/itemLayout.ts                  layoutItems (shared by renderer + canvas)
web/src/render/ItemHost.tsx                   RegionItems uses layoutItems
web/src/devReload.ts                          per-app invalidation
web/src/regions/index.ts                      lazy builder_* registrations
web/src/builder/                              api.ts, types.ts, state/, props/, designer/, editors/, wizard/
e2e/builder.spec.ts                           builder smoke + exit-criterion script
```

---

### Task 1: Item width and new row (engine)

**Files:**
- Create: `internal/db/migrations/0006_item_layout.sql`, `web/src/render/itemLayout.ts`, `web/src/render/itemLayout.test.ts`
- Modify: `internal/meta/types.go` (Item), `internal/meta/load.go:136-139`, `internal/yamlio/yamlio.go` (`validate`, item insert in `writeApp`), `internal/runtime/page.go:61-73,468-470`, `web/src/api/types.ts:54-66`, `web/src/render/ItemHost.tsx:31-45`
- Test: `internal/yamlio/yamlio_test.go`, `internal/runtime/page_test.go` (or the existing page render test file), `web/src/render/itemLayout.test.ts`

**Interfaces:**
- Produces: `meta.Item.ColSpan int` (`json:"col_span" yaml:"col_span,omitempty" db:"col_span"`), `meta.Item.NewRow bool` (`json:"new_row" yaml:"new_row,omitempty" db:"new_row"`); `ClientItem.col_span?: number`, `ClientItem.new_row?: boolean` (Go: `omitempty`).
- Produces: `layoutItems<T extends { col_span?: number; new_row?: boolean }>(items: T[], columns: number): { item: T; span: number }[][]` — rows of items, in input order.

- [ ] **Step 1: Write failing tests**

Go (`yamlio_test.go`): `TestItemLayoutRoundTrip` — import a temp app whose item has `col_span: 4, new_row: true`, `ExportDir`, re-read: both fields equal; an item without them exports without the keys. `TestItemColSpanRange` — `col_span: 13` → `ReadDir` error containing `col_span`.

Go (runtime page render test): rendered `ClientItem` for that item has `ColSpan == 4 && NewRow`.

TS (`itemLayout.test.ts`):
```ts
const it = (s?: number, nr?: boolean) => ({ col_span: s, new_row: nr })
test('default span from columns', () => {
  expect(layoutItems([it(), it(), it()], 2).map(r => r.map(c => c.span))).toEqual([[6, 6], [6]])
  expect(layoutItems([it()], 5)[0][0].span).toBe(2)
})
test('explicit span wraps when it does not fit', () => {
  expect(layoutItems([it(8), it(6), it(4)], 2).map(r => r.map(c => c.span))).toEqual([[8], [6, 4]])
})
test('new_row forces a break', () => {
  expect(layoutItems([it(3), it(3, true)], 2).length).toBe(2)
})
test('first item new_row does not create an empty row', () => {
  expect(layoutItems([it(3, true)], 2)).toHaveLength(1)
})
```

- [ ] **Step 2: Run, verify fail**

Run: `go test ./internal/yamlio/ ./internal/runtime/ -run 'ItemLayout|ItemColSpan|ClientItem'` and `cd web && npx vitest run src/render/itemLayout.test.ts`
Expected: FAIL (unknown field `col_span`; `layoutItems` not found).

- [ ] **Step 3: Implement**

Migration `0006_item_layout.sql`: `alter table apx.item add column col_span int not null default 0 check (col_span between 0 and 12), add column new_row boolean not null default false;`. Add both to `Item`, the `load.go` select, the `writeApp` item insert, `ClientItem` + its construction, TS `ClientItem`. `validate`: item `ColSpan` outside 0–12 → `page %d: item %s: col_span must be 0-12`. `layoutItems` per the Global Constraints rule. `RegionItems`: render each row as a Mantine `<Grid>` with `<Grid.Col span={{ base: 12, sm: span }}>`.

- [ ] **Step 4: Run, verify pass; run whole suites**

Run: `go test ./...` and `cd web && npm test`
Expected: PASS (existing demo/page tests unchanged).

- [ ] **Step 5: Commit** — `feat: item col_span and new_row layout`

---

### Task 2: Per-workspace session cookie

**Files:**
- Modify: `internal/httpapi/handlers_auth.go:42-57`
- Test: `internal/httpapi/auth_test.go`

**Interfaces:**
- Produces: `func cookiePath(ws string) string` → `"/api/w/" + ws + "/"`.

- [ ] **Step 1: Failing test** `TestCookiePerWorkspace`: create two workspaces with users; log into both with one `cookiejar.Jar`-backed `http.Client` against `e.srv.URL`; then `GET /api/w/<ws1>/me` and `/api/w/<ws2>/me` (CSRF header) are both 200 with the right username. Also assert the login `Set-Cookie` path equals `/api/w/<ws>/`, and logout clears with the same path.
- [ ] **Step 2: Run** `go test ./internal/httpapi/ -run CookiePerWorkspace` — FAIL (second login overwrites first).
- [ ] **Step 3: Implement** — use `cookiePath(r.PathValue("ws"))` in login and logout `SetCookie`.
- [ ] **Step 4: Run** `go test ./internal/httpapi/` — PASS.
- [ ] **Step 5: Commit** — `fix: scope session cookie to its workspace`

---

### Task 3: yamlio — read from fs.FS, import in-memory apps, encode, builder rules

**Files:**
- Create: `internal/yamlio/fsread.go`
- Modify: `internal/yamlio/yamlio.go`
- Test: `internal/yamlio/yamlio_test.go`

**Interfaces:**
- Produces:
  - `type Loaded struct { App *meta.App; PageFiles map[int]string }` — `PageFiles[no]` = slash path relative to the app dir, e.g. `"pages/p00007-craftsmen form.yaml"`.
  - `func ReadFS(fsys fs.FS) (*Loaded, error)` — same parsing, normalize and validate as today; `ReadDir(dir)` becomes `ReadFS(os.DirFS(dir))` returning `.App`.
  - `func Normalize(app *meta.App)`, `func Validate(app *meta.App) error` (exported renames; behaviour unchanged plus Task 1 rule).
  - `func ImportApp(ctx context.Context, admin *pgxpool.Pool, workspace string, app *meta.App) error` — normalize, validate, builder rules, then today's transaction (workspace lookup, ownership check, `writeApp`). `ImportDir` = `ReadDir` + `ImportApp`.
  - `func EncodePage(p *meta.Page) ([]byte, error)`, `func EncodeApp(app *meta.App) ([]byte, error)` — `writeYAML`'s encoder into bytes; `writeYAML` uses them.
  - `func PageFileName(p *meta.Page) string` → `fmt.Sprintf("pages/p%05d-%s.yaml", p.No, or(p.Alias, "page"))` (ExportDir uses it).
  - `const BuilderWorkspace = "builder"`, `const BuilderAppID = 999999`.

- [ ] **Step 1: Failing tests**
  - `TestReadFSPageFiles`: `fstest.MapFS` with `app.yaml` and `pages/p00007-craftsmen form.yaml` (alias `craftsman-form`) → `PageFiles[7] == "pages/p00007-craftsmen form.yaml"`.
  - `TestImportAppBuilderRules`: `ImportApp` into a normal test workspace with app id 999999 → error containing `reserved`; with a region of type `builder_page_list` → error containing `builder_`; the same app into a workspace named `builder` (create it with `workspace.Create`) → nil.
  - `TestEncodePageMatchesExport`: `EncodePage(p)` bytes equal the file `ExportDir` writes for that page.
- [ ] **Step 2: Run** `go test ./internal/yamlio/` — FAIL (undefined).
- [ ] **Step 3: Implement** per Interfaces; builder rules go in `ImportApp` (they depend on workspace), not in `Validate`.
- [ ] **Step 4: Run** `go test ./...` — PASS.
- [ ] **Step 5: Commit** — `refactor: yamlio ReadFS, ImportApp, encoders; reserve builder app`

---

### Task 4: appdir — serialised, content-deduplicated import and write

**Files:**
- Create: `internal/appdir/appdir.go`, `internal/appdir/appdir_test.go`
- Modify: `cmd/apx/dev.go` (replace inline `reimport` with `Dir.Reimport`), `cmd/apx/dev_test.go` if it covers reimport

**Interfaces:**
- Consumes: `yamlio.ReadFS`, `yamlio.ImportApp`, `yamlio.Loaded` (Task 3).
- Produces:
  ```go
  type Dir struct {
      Path, Workspace string
      Admin    *pgxpool.Pool
      OnImport func(appID int)   // cache invalidate + SSE "reload"
      OnError  func(err error)   // SSE "error"
      // unexported: mu sync.Mutex; last [32]byte (digest of last imported content)
  }
  type FileChange struct { Path string; Data []byte } // Path relative, slash-separated; Data nil = delete
  func (d *Dir) Reimport(ctx context.Context) error
  func (d *Dir) Update(ctx context.Context, fn func(l *yamlio.Loaded) ([]FileChange, *meta.App, error)) error
  func (d *Dir) Hash(rel string) (string, error)   // SHA-256 hex of the file now on disk; ("", nil) if absent
  ```
- Digest = SHA-256 over sorted (`relpath`, NUL, bytes, NUL) of `app.yaml` and `pages/*.yaml`.
- `Reimport`: lock; digest; equal to `last` → return nil (no OnImport); else ReadFS + ImportApp; success → `last = digest`, `OnImport`; failure → `OnError`, return err.
- `Update`: lock; ReadFS; call `fn`; `fn` returns the new app to import and the file changes; ImportApp(newApp) — on error return it, write nothing; then apply changes (each write: temp file in same dir + `os.Rename`; deletes after writes); recompute digest into `last`; `OnImport`.

- [ ] **Step 1: Failing tests** (test DB + `t.TempDir()` copy of `internal/runtime/testdata/app`):
  - `TestReimportSkipsUnchanged`: two `Reimport` calls → `OnImport` called once.
  - `TestUpdateImportsThenWrites`: `Update` changing page 1 title → DB `apx.page` title updated, file on disk has the new title, a following `Reimport` does not call `OnImport`.
  - `TestUpdateImportFailureWritesNothing`: `fn` returns an app with two regions sharing a `static_id` → error; file bytes unchanged; DB title unchanged.
  - `TestUpdateSerialised`: 10 concurrent `Update`s each appending a distinct region → final file has all 10 (no lost update).
- [ ] **Step 2: Run** `go test ./internal/appdir/` — FAIL.
- [ ] **Step 3: Implement** per Interfaces; wire `cmd/apx/dev.go` to build a `Dir` and call `Reimport` from the watcher.
- [ ] **Step 4: Run** `go test ./internal/appdir/ ./cmd/apx/` — PASS.
- [ ] **Step 5: Commit** — `feat: appdir serialises imports and builder writes`

---

### Task 5: Builder workspace bootstrap, embedded app, route mount and guard

**Files:**
- Create: `internal/builder/api.go`, `internal/builder/app/embed.go`, `internal/builder/app/app.yaml`, `internal/builder/app/pages/p00001-home.yaml` … `p00006-yaml.yaml`, `internal/builder/api_test.go`, `internal/builder/env_test.go` (package `builder_test`: test DB, temp copy of an app dir imported into a target workspace, `Bootstrap`, an `httptest.Server` over `httpapi.New` with `Deps.Builder`, helpers `login(ws, user, pw)` and `do(method, path, body, cookie)` like `internal/httpapi/auth_test.go`; Tasks 6–8 reuse it)
- Modify: `internal/httpapi/server.go` (Deps.Builder, mount), `cmd/apx/dev.go` (bootstrap), `README.md` (builder section: start `apx dev`, create a developer with `apx user add builder <name> developers` + `apx group grant builder developers Builder`, open `/w/builder/login`)

**Interfaces:**
- Consumes: `appdir.Dir` (Task 4), `yamlio.ReadFS/ImportApp/BuilderWorkspace/BuilderAppID` (Task 3).
- Produces:
  - `builderapp.FS embed.FS` (package `apx/internal/builder/app`), rooted so `fs.Sub(FS, ".")` has `app.yaml` and `pages/`.
  - `func builder.New(dir *appdir.Dir, gateway *pgxpool.Pool, ws *wstx.Pools) *builder.API`
  - `func (a *API) Mount(mux *http.ServeMux, guard func(h func(http.ResponseWriter, *http.Request, *auth.Session)) http.HandlerFunc)` — registers every route of Tasks 6–8 as `"<METHOD> /api/w/{ws}/builder/<path>"`.
  - `const builder.PermissionKey = "Builder"`
  - `func Bootstrap(ctx context.Context, admin *pgxpool.Pool, secret string) error` in `internal/builder` — create workspace `builder` if absent (`workspace.Create`), `ImportApp(ctx, admin, "builder", app from builderapp.FS)`.
  - `httpapi.Deps.Builder *builder.API`; guard (in httpapi): require `X-APX-Request: 1`, `withSession`, `sess.Workspace == yamlio.BuilderWorkspace` (else 401), `auth.Allowed(sess.Permissions, builder.PermissionKey)` (else 403).
- Builder app (app id 999999, alias `builder`, name `APX Builder`, every page `auth_key: Builder`):
  - p1 `home` — region `builder_page_list` (static id `pages`).
  - p2 `designer` — hidden item `P2_PAGE`; region `builder_page_designer` (`designer`).
  - p3 `lovs` — region `builder_lov_editor`.
  - p4 `nav` — region `builder_nav_editor`.
  - p5 `create-page` (modal) — region `builder_create_page`.
  - p6 `yaml` (modal) — hidden item `P6_PATH`; region `builder_yaml_editor`.
  - nav: Pages (p1), LOVs (p3), Navigation (p4).
- `GET /api/w/{ws}/builder/ping` → `{"ok":true}` (exists for the guard test; later tasks add the rest).

- [ ] **Step 1: Failing test** `TestBuilderRoutesGuarded`: env with `Deps.Builder` set (temp app dir), `Bootstrap`, builder user with `Builder`, builder user without, and a normal workspace user. Expect on `GET /api/w/builder/builder/ping`: no cookie 401; normal-workspace cookie 401; builder-without-key 403; with key but no CSRF header 403; with key 200. Env without `Deps.Builder` → 404. `TestBootstrapIdempotent`: `Bootstrap` twice → nil, one `builder` workspace, app 999999 has 6 pages.
- [ ] **Step 2: Run** `go test ./internal/builder/ -run 'Guarded|Bootstrap'` — FAIL.
- [ ] **Step 3: Implement**; in `dev()`: after admin pool, `builder.Bootstrap`, build `appdir.Dir`, `builder.New`, pass via `Deps.Builder`. `serve` with no devSetup leaves it nil.
- [ ] **Step 4: Run** `go test ./...` — PASS.
- [ ] **Step 5: Commit** — `feat: builder workspace, embedded builder app, guarded builder routes`

---

### Task 6: Builder API — app, pages, LOVs, nav, raw files, references

**Files:**
- Create: `internal/builder/pages.go`, `internal/builder/refs.go`, `internal/builder/pages_test.go`, `internal/builder/refs_test.go`

**Interfaces:**
- Consumes: `appdir.Dir.Update/Hash`, `yamlio.Loaded/EncodePage/EncodeApp/PageFileName` (Tasks 3–4).
- Produces (all JSON; errors are `{"error": "..."}` plus listed extras):

| Route | Request | Response |
|---|---|---|
| `GET app` | – | `{app_id, alias, name, workspace, schema, home_page, app_hash, pages:[{no, alias, title, mode, file, hash}], lovs, nav, auth_keys}` — `auth_keys`: sorted distinct non-empty `auth_key` values (leading `!` stripped) across the app, for the permission-key picker |
| `GET page/{no}` | – | `{page: meta.Page, file, hash}`; 404 if absent |
| `PUT page/{no}` | `{page: meta.Page, base_hash}` | `{file, hash}`; 409 `{error, current_hash}`; 422; renumber to an existing no → 422 |
| `DELETE page/{no}?base_hash=&confirm=1` | – | `{ok}`; without `confirm=1` and references exist → 409 `{error, references}` |
| `GET page/{no}/references` | – | `{references:[{file, where, detail}]}` |
| `PUT app/lovs` | `{lovs: map[string]meta.LOV, base_hash}` | `{hash}` / 409 / 422 |
| `PUT app/nav` | `{nav: []meta.NavEntry, base_hash}` | `{hash}` / 409 / 422 |
| `GET file?path=` | – | `{path, content, hash}` |
| `PUT file` | `{path, content, base_hash}` | `{hash}` / 409 / 422 / 400 |

  - `func References(app *meta.App, no int) []Reference` with `type Reference struct { File, Where, Detail string }` — scans other pages' `parent_page`, region column `link.page`, button `target.page`, DA action `settings.target.page`, process `clear_state` `settings.pages`, nav `target.page`, and any SQL/text field (region source, process `settings.sql`, validation/computation expression, LOV sql, print template `data_sql`) containing `:P<no>_` (case-insensitive).
- Page JSON is decoded with `DisallowUnknownFields` (400 on unknown field). `PUT page` with `page.no != {no}` = renumber; with alias change = rename: write `PageFileName(newPage)`, delete old file. Otherwise keep the existing file name from `PageFiles`.

- [ ] **Step 1: Failing tests** (temp copy of `demo/app` or `internal/runtime/testdata/app`, test DB, builder session):
  - `TestPageRoundTrip`: GET page 1 → PUT it back with a changed title and its hash → 200; GET again shows the title; file on disk is `EncodePage` output.
  - `TestSaveConflict`: GET page, then modify the file on disk, PUT with old hash → 409 with `current_hash` equal to `Hash`.
  - `TestSaveInvalidWritesNothing` (Review Focus 2): duplicate region static id; `col_span: 13`; unknown field `colour` → 422, 422, 400; file bytes and DB title unchanged.
  - `TestRenumberAndRename`: PUT page 4 as no 9 alias `x` → `pages/p00009-x.yaml` exists, old file gone, no other file's bytes changed; PUT to an existing no → 422.
  - `TestHandNamedFileKept`: page from `pages/p00007-craftsmen form.yaml`, title change → same file name.
  - `TestDeleteNeedsConfirm`: delete a page that nav points to without confirm → 409 with references; with confirm → 200, file gone, DB page gone.
  - `TestFilePathRejected` (Review Focus 1): each bad path from the Review Focus → 400; no file outside the dir created.
  - `TestRawFileSave`: PUT `app.yaml` with an added LOV → GET app lists it.
  - `TestReferences` (refs_test.go, no DB): a hand-built `meta.App` with one reference of each kind → each found once with a non-empty `Where`.
- [ ] **Step 2: Run** `go test ./internal/builder/` — FAIL.
- [ ] **Step 3: Implement** per Interfaces; every mutation goes through `Dir.Update`; base-hash check inside the `Update` callback (under the lock).
- [ ] **Step 4: Run** `go test ./internal/builder/` — PASS.
- [ ] **Step 5: Commit** — `feat: builder API for pages, LOVs, nav, raw files, references`

---

### Task 7: Builder API — schema pickers and SQL validation

**Files:**
- Create: `internal/builder/schema.go`, `internal/builder/schema_test.go`

**Interfaces:**
- Consumes: `wstx.Pools.InTx`, `sqlbind.Prepare`; target schema = `apx.workspace.schema_name` for `Dir.Workspace` (gateway pool).
- Produces:

| Route | Response |
|---|---|
| `GET schema/tables` | `{tables:[{name, kind: "table"\|"view"}]}` sorted by name |
| `GET schema/columns?table=` | `{columns:[{name, type, nullable, pk, fk_table, fk_column}]}` in ordinal order; unknown table → 404 |
| `POST sql/validate` `{sql}` | `{ok:true, columns:[{name, type}], binds:[...]}` or `{ok:false, error, position}` (200 either way) |

- Also produces `func (a *API) columns(ctx context.Context, user, table string) ([]Column, error)` (used by Task 8) and, in `schema.go`, `type Column struct { Name, Type string; Nullable, PK bool; FKTable, FKColumn string }` with JSON tags `name, type, nullable, pk, fk_table, fk_column`).
- All three run in `InTx` with `wstx.ReqCtx{Schema: target, User: sess.Username}` and `set transaction read only` first. Validation: `sqlbind.Prepare` then `tx.Conn().Prepare(ctx, "", sql)` for field names and OIDs (type names via `pgtype.Map`); `position` from `*pgconn.PgError.Position`. The spec's `kind` parameter is dropped (my call: Parse/Describe covers queries, DML and `call`; anonymous `do` blocks are reported as not validatable: `{ok:false, error:"DO blocks cannot be validated"}`).

- [ ] **Step 1: Failing tests** (target workspace with `create table t(id int primary key, ref int references t2(id), name text)` etc.):
  - `TestTablesAndColumns`: tables list includes `t`, `t2`; columns of `t` report `id` pk, `ref` fk → `t2.id`.
  - `TestValidateOK`: `select id, name from t where id = :P1_ID` → ok, columns `id int4`, `name text`, binds `["P1_ID"]`.
  - `TestValidateError`: `select nope from t` → ok false, error contains `nope`, position > 0.
  - `TestValidateDoesNotExecute` (Review Focus 3): insert a row; validate `delete from t` and `update t set name = 'x'` → ok true; row count and name unchanged.
  - `TestValidateRunsAsWorkspace`: `select * from apx.app_user` → ok false (permission denied).
- [ ] **Step 2: Run** `go test ./internal/builder/ -run 'Tables|Validate'` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** — `feat: builder schema pickers and SQL validation`

---

### Task 8: Create-page wizard (Go)

**Files:**
- Create: `internal/builder/wizard.go`, `internal/builder/wizard_test.go`, `internal/builder/testdata/wizard/*.yaml` (golden)
- Modify: `internal/builder/pages.go` (route `POST page`)

**Interfaces:**
- Consumes: Task 7 `a.columns(ctx, sess.Username, table)` and `Column`, `Dir.Update`.
- Produces:
  ```go
  type WizardRequest struct {
      Template   string `json:"template"` // blank | report | grid | form | list_form
      No         int    `json:"no"`; Alias, Title string; Mode string `json:"mode"` // normal|modal
      Table      string `json:"table"`
      FormNo     int    `json:"form_no"`; FormAlias string `json:"form_alias"` // list_form only
      CreateLOVs bool   `json:"create_lovs"`
  }
  // Column: from Task 7 (schema.go)
  func Generate(req WizardRequest, cols []Column, app *meta.App) (pages []*meta.Page, lovs map[string]*meta.LOV, err error)
  ```
  `POST page` body `WizardRequest` → `{pages:[no...]}`; page no already used → 422.
- Rules (patterns: `demo/app/pages/p00002-orders.yaml` list, `p00004-order-form.yaml` form):
  - report/grid: region `source_type: table`, `source: <table>`, one region column per column.
  - form: form region `{table, pk_column}`; PK → `hidden`; others by type: text/varchar → `text`; int*/numeric → `number` (numeric: `decimals: 2`); date → `date`; timestamp/timestamptz → `date` `with_time: true`; boolean → `select` with static LOV `yes_no_bool` (`Yes`/`t`, `No`/`f`); FK → `popup_lov` with LOV `<fk_table>` (`select <first text column> d, <fk_column> r from <fk_table> order by 1`) created only if `CreateLOVs` and absent. Item names `P<no>_<COLUMN>`; `required` = not nullable. Buttons CREATE/SAVE with `item_null`/`item_not_null` conditions on the PK item; processes `form_fetch`, `form_dml`, and `close_dialog` when modal.
  - list_form: report page + modal form page; PK column link `{page: form_no, items: {P<form_no>_<PK>: "#<pk>#"}}`; button CREATE `action: redirect` `target: {page: form_no, clear_cache: true}`; DA `dialog_closed` (selector page) → `refresh` the list region.
- [ ] **Step 1: Failing tests**: `TestGenerateGolden` (per template, columns fixture with pk, fk, numeric, date, timestamptz, boolean, text) — encoded pages equal golden files (`-update` flag rewrites them); `TestWizardPagesImport` — `ImportApp` of app + generated pages succeeds; `TestWizardRoute` — `POST page` list_form creates both files and returns both numbers; existing no → 422.
- [ ] **Step 2: Run** `go test ./internal/builder/ -run 'Generate|Wizard'` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** — `feat: builder create-page wizard`

---

### Task 9: Web — builder foundation (API client, types, lazy regions, page list, per-app reload)

**Files:**
- Create: `web/src/builder/types.ts`, `web/src/builder/api.ts`, `web/src/builder/PageListRegion.tsx`, `web/src/builder/lazy.tsx`, tests `web/src/builder/api.test.ts`, `web/src/builder/PageListRegion.test.tsx`
- Modify: `web/src/regions/index.ts`, `web/src/devReload.ts`, `web/src/devReload.test.ts`, `web/package.json` (add deps listed in Tech Stack)

**Interfaces:**
- Produces:
  - `types.ts`: TS mirrors of `meta.Page`, `Region`, `RegionColumn`, `Item` (incl. `col_span`, `new_row`), `Button`, `Process`, `Validation`, `Computation`, `DynamicAction`, `DAAction`, `Condition`, `Nav`, `LOV`, `NavEntry` (field names = Go JSON tags), and the Task 6–8 response types `BuilderApp`, `PageDoc {page, file, hash}`, `Reference`, `TableInfo`, `ColumnInfo`, `SqlCheck`, `WizardRequest`.
  - `api.ts`: `builderApi = { app(), page(no), savePage(no, page, baseHash), deletePage(no, baseHash, confirm), references(no), saveLovs(lovs, baseHash), saveNav(nav, baseHash), file(path), saveFile(path, content, baseHash), tables(), columns(table), validateSql(sql), createPage(req) }`, all on `/api/w/builder/builder/…` via `apiGet/apiPut/apiPost/apiDelete`. A 409 rejects with `ApiError` whose `status === 409`.
  - `lazyRegion(load: () => Promise<{ default: ComponentType<RegionProps> }>): ComponentType<RegionProps>` — `React.lazy` + `<Suspense fallback={<Loader/>}>`.
  - Registrations: `builder_page_list`, `builder_page_designer`, `builder_lov_editor`, `builder_nav_editor`, `builder_create_page`, `builder_yaml_editor` — each `lazyRegion(() => import(...))` (components from Tasks 9–14; register only those that exist as each task lands).
  - `PageListRegion`: table of pages (no, alias, title, mode, file) with Open (navigate to builder page 2 with `P2_PAGE`), Delete (shows references, confirm), and "Create page" (open modal page 5); links "Edit YAML" (modal page 6 with `P6_PATH`).
  - `devReload`: on `reload` with data `<appId>`, invalidate only `['page', *, appId, …]` and `['nav', *, appId]` queries (match on the app segment of the existing keys).
- [ ] **Step 1: Failing tests**: `devReload invalidates only the event's app` (Review Focus 5) — queries for app `999999` untouched when event data is `100`, app `100` queries invalidated; `builderApi.savePage sends base_hash and maps 409`; `PageListRegion lists pages and asks before deleting a referenced page` (mock `builderApi`).
- [ ] **Step 2: Run** `cd web && npx vitest run src/builder src/devReload.test.ts` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `cd web && npm test && npm run build` — PASS; build output has a separate chunk for builder code (check `dist/assets` lists more than one JS chunk).
- [ ] **Step 5: Commit** — `feat(web): builder API client, lazy builder regions, page list`

---

### Task 10: Web — designer state (pure reducer)

**Files:**
- Create: `web/src/builder/state/designer.ts`, `web/src/builder/state/designer.test.ts`

**Interfaces:**
- Consumes: `types.ts` (Task 9).
- Produces:
  ```ts
  type Kind = 'page' | 'region' | 'item' | 'button' | 'process' | 'validation' | 'computation' | 'da'
  interface Sel { kind: Kind; id: string }   // id: static_id, or item name; '' for page
  interface DesignerState { page: Page; hash: string; selected: Sel | null; past: Page[]; future: Page[]; dirty: boolean }
  type DesignerAction =
    | { type: 'loaded'; page: Page; hash: string }
    | { type: 'saved'; hash: string }
    | { type: 'select'; sel: Sel | null }
    | { type: 'add'; kind: Exclude<Kind, 'page'>; componentType: string; regionId?: string; index?: number }
    | { type: 'move'; kind: 'region' | 'item' | 'button'; id: string; regionId: string; index: number }
    | { type: 'update'; sel: Sel; patch: Record<string, unknown> }   // keys of the component; settings merged via patch.settings
    | { type: 'remove'; sel: Sel }
    | { type: 'undo' } | { type: 'redo' }
  function designerReducer(s: DesignerState, a: DesignerAction): DesignerState
  function initialDesigner(page: Page, hash: string): DesignerState
  ```
- Rules: every edit pushes the previous page on `past` (cap 100), clears `future`, sets `dirty`. `move` sets `region_static_id` (items/buttons) or `parent_static_id` (regions; `''` = top level) and renumbers siblings' `seq` to 10, 20, …. `add` names: items `P<no>_ITEM<n>`, regions `region<n>`, buttons `BUTTON<n>`, others `<kind><n>` (smallest unused n) and selects the new component. `remove` of a region also removes its child regions and the items/buttons placed in them. `update` of an item `name` or region `static_id` also updates references inside the page (item `region_static_id`, child `parent_static_id`, validation/computation `item_name`).
- [ ] **Step 1: Failing tests**: one test per rule above (add+select, move across regions renumbers seq, remove cascades, rename cascades, undo/redo restores, `loaded` clears history and dirty, `saved` keeps history and clears dirty).
- [ ] **Step 2: Run** `cd web && npx vitest run src/builder/state` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** — `feat(web): page designer state reducer`

---

### Task 11: Web — property schemas, property panel, pickers, SQL editor

**Files:**
- Create: `web/src/builder/props/schema.ts`, `web/src/builder/props/regions.ts`, `items.ts`, `components.ts` (buttons, processes, validations, computations, DAs), `web/src/builder/props/PropertyPanel.tsx`, `web/src/builder/props/pickers.tsx`, `web/src/builder/editors/SqlEditor.tsx`, tests `props/schema.test.ts`, `props/PropertyPanel.test.tsx`, `editors/SqlEditor.test.tsx`

**Interfaces:**
- Consumes: `designerReducer` actions (Task 10), `builderApi.tables/columns/validateSql/app` (Task 9).
- Produces:
  ```ts
  type FieldKind = 'text' | 'textarea' | 'number' | 'bool' | 'select' | 'span' | 'sql' | 'table' | 'column'
    | 'lov' | 'item' | 'items' | 'page' | 'authkey' | 'condition' | 'nav' | 'json'
  interface Field { key: string; label: string; kind: FieldKind; inSettings?: boolean; options?: string[] }
  interface KindSchema { common: Field[]; byType: Record<string, Field[]> }
  const propertySchemas: Record<Kind, KindSchema>
  function PropertyPanel(props: { state: DesignerState; dispatch: Dispatch<DesignerAction>; app: BuilderApp }): JSX.Element
  function SqlEditor(props: { value: string; onChange(v: string): void }): JSX.Element  // CodeMirror SQL + "Validate" showing columns/binds or error at position
  ```
- `span` field = select 1–12 plus "default"; item common fields include `col_span` (span) and `new_row` (bool); region common fields include `col_span` and `settings.columns`.
- Type lists: region and item types = the keys registered in `web/src/render/registry.ts` (excluding `builder_*`); process, validation, computation, DA event and DA action types and their settings keys = the `internal/meta/types.go` package comment plus the `switch` statements in `internal/runtime` (submit/process/validation/computation) and `web/src/da/engine.ts`.
- Settings keys not in a schema are kept and shown read-only under "Other settings" (edit them in YAML).
- [ ] **Step 1: Failing tests**: `every registered region and item type has a schema`; `PropertyPanel edits col_span and new_row of an item` (dispatches `update` with `{col_span: 4}` / `{new_row: true}`); `unknown settings keys are preserved on update`; `SqlEditor shows columns on valid SQL and the error on invalid` (mock `validateSql`).
- [ ] **Step 2: Run** `cd web && npx vitest run src/builder/props src/builder/editors` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** — `feat(web): property schemas, property panel, SQL editor`

---

### Task 12: Web — Page Designer region (tree, canvas, palette, save, preview)

**Files:**
- Create: `web/src/builder/designer/PageDesigner.tsx`, `Tree.tsx`, `Canvas.tsx`, `Palette.tsx`, `Preview.tsx`, `SaveBar.tsx`, tests `designer/PageDesigner.test.tsx`, `designer/Canvas.test.tsx`
- Modify: `web/src/regions/index.ts` (register `builder_page_designer`)

**Interfaces:**
- Consumes: Tasks 9–11; `layoutItems` (Task 1); `usePage().values.P2_PAGE` for the page number.
- Produces: `PageDesigner: ComponentType<RegionProps>` (default export for `lazyRegion`).
- Layout: three panes (tree | canvas | properties), toolbar `Save` (Ctrl+S), `Undo`, `Redo`, `YAML` (opens page 6 with this page's file), `Preview` toggle; preview pane is an iframe `src=/w/<app.workspace>/app/<app.app_id>/page/<no>` that reloads (`iframe.contentWindow.location.reload()`) after a successful save.
- Canvas: regions as boxes in a 12-column CSS grid by `col_span`; nested regions inside parents; items inside their region rendered with `layoutItems(items, columns)`; buttons in a strip at the region's bottom. dnd-kit: palette → canvas creates (`add`), drag within/between regions moves (`move`). Processes, validations, computations, DAs appear only in the tree.
- Save: `builderApi.savePage(no, state.page, state.hash)` → `saved`; 409 → modal "This page changed on disk" with `Reload` (refetch → `loaded`); 422/400 → error panel listing the message (select the component when the message names an item or static id present in the page). `beforeunload` warning while `dirty`.
- [ ] **Step 1: Failing tests**: `Canvas places items in rows by col_span and new_row` (asserts grid-column spans in the DOM); `PageDesigner loads, edits a label, saves with base hash, and clears dirty`; `PageDesigner shows reload dialog on 409`; `PageDesigner shows import error on 422`. (Drag and drop itself is covered by E2E in Task 15; unit tests dispatch actions.)
- [ ] **Step 2: Run** `cd web && npx vitest run src/builder/designer` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `cd web && npm test && npm run build` — PASS.
- [ ] **Step 5: Commit** — `feat(web): page designer with canvas, tree, save and live preview`

---

### Task 13: Web — LOV, navigation and raw YAML editors

**Files:**
- Create: `web/src/builder/editors/LovEditor.tsx`, `NavEditor.tsx`, `YamlEditor.tsx`, tests for each
- Modify: `web/src/regions/index.ts`

**Interfaces:**
- Consumes: `builderApi.app/saveLovs/saveNav/file/saveFile`, `SqlEditor` (Task 11).
- Produces: default-export region components for `builder_lov_editor`, `builder_nav_editor`, `builder_yaml_editor` (`P6_PATH` from `usePage().values`).
- LOV editor: list + edit form (name, type static|sql, static rows table, SQL via `SqlEditor`). Nav editor: ordered list (label, icon, target page picker or URL, parent, auth key), drag to reorder (renumbers `seq`). YAML editor: CodeMirror YAML, Save with base hash, 409/422 handling as in the designer, closes the modal on success.
- [ ] **Step 1: Failing tests**: `LovEditor adds a static LOV and saves with app_hash`; `NavEditor reorders and saves seq 10,20,…`; `YamlEditor saves and shows 422 message`.
- [ ] **Step 2: Run** `cd web && npx vitest run src/builder/editors` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** — `feat(web): LOV, navigation and YAML editors`

---

### Task 14: Web — create-page wizard

**Files:**
- Create: `web/src/builder/wizard/CreatePage.tsx`, `CreatePage.test.tsx`
- Modify: `web/src/regions/index.ts`

**Interfaces:**
- Consumes: `builderApi.app/tables/createPage` (Tasks 8–9).
- Produces: default-export region for `builder_create_page`.
- Steps: template (blank, report, grid, form, list + modal form) → table (for non-blank) → numbers/alias/title/mode (next free numbers suggested from `app.pages`; list_form asks for both) → Create. On success close the modal and navigate the builder to page 2 with `P2_PAGE` = first created page; on 422 show the message.
- [ ] **Step 1: Failing test**: `CreatePage suggests the next free page numbers and posts a list_form request` (mock api; asserts request body).
- [ ] **Step 2: Run** `cd web && npx vitest run src/builder/wizard` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `cd web && npm test && npm run build` — PASS.
- [ ] **Step 5: Commit** — `feat(web): create-page wizard`

---

### Task 15: End-to-end builder tests and docs

**Files:**
- Create: `e2e/builder.spec.ts`
- Modify: `playwright.config.ts` (if the server command must pass a temp copy of `demo/app`), `README.md`, `docs/superpowers/specs/2026-12-09-postgres-apex-design.md` (§5.6: one-line pointer to the amendment in the phase-2 spec)

**Interfaces:**
- Consumes: everything above; runs `apx dev demo <temp copy of demo/app>` on the test Postgres as `e2e/demo.spec.ts` does (port 5433 per the local setup), with a builder user created in global setup.

- [ ] **Step 1: Write tests**
  - `builder login is separate from the app login`: log into `/w/builder/login` and, in the preview iframe, into `demo`; both stay logged in after reload.
  - `drag an item into a region, save, see it in the preview`: open the designer for the order form page, drag a Text item from the palette into region `order`, set label `Note`, col span 12, new row on; Save; the iframe shows a `Note` field; the YAML file on disk contains `col_span: 12` and `new_row: true`.
  - `exit criterion: CRUD module in the builder`: create table `e2e_supplier(id serial primary key, name text not null, country_id int references e2e_country(id))` + `e2e_country` in global setup; wizard list_form on `e2e_supplier` with LOVs; add a nav entry; in the preview create a supplier through the modal (pick country via popup LOV), see it in the list, edit it.
  - `hand edit while designer is open gives a conflict`: open the designer, change the page file on disk, save → reload dialog.
- [ ] **Step 2: Run** `npx playwright test e2e/builder.spec.ts` — PASS (fix forward in the owning task's files if not).
- [ ] **Step 3: Run everything** `go test ./... && (cd web && npm test && npm run build) && npx playwright test` — PASS.
- [ ] **Step 4: Commit** — `test: builder end-to-end; docs: builder usage`
