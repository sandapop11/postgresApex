# Static Files, Custom CSS and JavaScript Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** App and workspace static files (CSS, JS, images, fonts) stored in Postgres, served publicly with long caching, loaded globally (app attributes) or per page, referenced through `#APP_FILES#` / `#WORKSPACE_FILES#`, and managed from the builder.

**Architecture:** A new Go package `internal/staticfile` owns file validation, the folder format, DB replace/load, version hashing, token resolution and the public HTTP handler. `yamlio` imports/exports an app's `static/` folder in the same transaction as the app; workspace files have their own import/export and dev watcher. The client gets resolved URLs from the server and a small asset loader (`web/src/render/assets.ts`, `pageScripts.ts`) injects `<link>`/`<style>`/`<script>` in a fixed order. Builder gets a Static files page, an Application attributes page and code/file-list fields on pages.

**Tech Stack:** Go 1.22+ (`net/http` patterns, pgx v5), PostgreSQL 17, React + Mantine + TanStack Query, CodeMirror 6 (`@uiw/react-codemirror`), Vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-14-static-files-design.md`

## Global Constraints

- Max file size **20 MB** (`20 * 1024 * 1024` bytes), checked at import, builder upload and in the DB check constraint.
- Path: 1–200 chars; segments `[A-Za-z0-9._-]+`; no `.`/`..` segment; no leading `/`; no backslash; case-sensitive.
- Extension allowlist → MIME: `css` text/css · `js`,`mjs` text/javascript · `json`,`map` application/json · `png` image/png · `jpg`,`jpeg` image/jpeg · `gif` image/gif · `webp` image/webp · `avif` image/avif · `ico` image/x-icon · `svg` image/svg+xml · `woff` font/woff · `woff2` font/woff2 · `ttf` font/ttf · `otf` font/otf · `txt` text/plain · `pdf` application/pdf. Text types served with `; charset=utf-8`.
- URLs: app `/static/w/{ws}/app/{app}/v{ver}/{path}`, workspace `/static/w/{ws}/files/v{ver}/{path}`; `{ver}` = first 10 hex of SHA-256 over the scope's files sorted by path, each contributing `path + "\x00" + hex(sha256) + "\n"`.
- `#APP_FILES#` / `#WORKSPACE_FILES#` resolve to the base URL **with** trailing slash; matching is case-insensitive.
- File-list entries (`css_files`, `js_files`) must be `#APP_FILES#<path>`, `#WORKSPACE_FILES#<path>` (uppercase tokens) or `https://…`; anything else fails import. A token entry naming a file that doesn't exist in its scope fails import.
- Static files are served **without a session**; only developers write them (builder in dev mode, `apx import`/`apx files import`). Never reuse `apx.file` / `internal/files`.
- Load order: app `css_files` → app `css` → app `js_files` (sequential) → app `js` → page `css_files` → page `css` → page `js_files` → page `js` (once per document) → page `js_onload` (every show) → `load` dynamic actions.
- A failing file or throwing code is `console.error`ed (and shown as a notification in dev) and never blocks rendering.
- Go tests run against the 5433 test cluster: `APX_TEST_ADMIN_DSN=postgres://postgres@localhost:5433/postgres`.

## Review Focus

1. Editor temp/hidden files in `static/` (`.foo.css.swp`, `~$logo.png`, `logo.png~`, `.DS_Store`) during `apx dev` — expected: skipped silently, not an import error (Task 1 test `TestReadDirSkipsHiddenAndTemp`).
2. A file name with a space or non-ASCII char (`My Logo.png`) — expected: import fails naming the file and the rule, never a panic or partial import (Task 1 test `TestReadDirRejectsBadName`).
3. A modal page and its opener both list the same CSS file — closing the modal must not remove the opener's stylesheet (Task 6 test `stylesheet stays while another owner holds it`).
4. Page `js_onload` throws — `load` dynamic actions still bind and fire (Task 7 test `throwing onload still binds DAs`).
5. Builder upload of exactly 20 MB succeeds and 20 MB + 1 byte gets 413 with a readable message (Task 9 test `TestStaticUploadSizeLimit`).

---

### Task 1: `staticfile` core — validation, folder read/write, version, tokens

**Files:**
- Create: `internal/staticfile/staticfile.go`, `internal/staticfile/folder.go`, `internal/staticfile/tokens.go`
- Test: `internal/staticfile/staticfile_test.go`, `internal/staticfile/folder_test.go`, `internal/staticfile/tokens_test.go`

**Interfaces:**
- Produces:
  - `const MaxSize = 20 << 20`
  - `type File struct { Path, Mime string; Data []byte; SHA256 [32]byte }`
  - `type Meta struct { Path, Mime string; Size int64; SHA256 [32]byte }` and `func (f File) Meta() Meta`
  - `func CheckPath(p string) error`
  - `func MimeFor(p string) (string, error)`
  - `func New(path string, data []byte) (File, error)` — CheckPath + MimeFor + size cap + hash
  - `func ReadDir(fsys fs.FS, root string) ([]File, error)` — recursive; root missing → `nil, nil`; sorted by Path; skips names starting with `.` or `~` or ending with `~`
  - `func WriteDir(dir string, files []File) error` — makes `dir` hold exactly `files` (writes changed, removes others, removes empty subdirs)
  - `func Version(files []Meta) string`
  - `const AppToken = "#APP_FILES#"`, `const WorkspaceToken = "#WORKSPACE_FILES#"`
  - `type Bases struct { App, Workspace string }` with `func (b Bases) Resolve(s string) string` (case-insensitive token replace) and `func (b Bases) URLs(list []string) []string`
  - `func AppBase(ws string, appID int, ver string) string`, `func WorkspaceBase(ws, ver string) string`
  - `type Ref struct { Scope string /* "app"|"workspace"|"external" */; Path, URL string }` and `func ParseRef(entry string) (Ref, error)`

- [ ] **Step 1: Write the failing tests**

```go
func TestCheckPath(t *testing.T) {
	for _, ok := range []string{"app.css", "img/logo.png", "a-b_c.1/x.js"} {
		if err := CheckPath(ok); err != nil { t.Errorf("%q: %v", ok, err) }
	}
	for _, bad := range []string{"", "/a.css", "a/../b.css", "./a.css", `a\b.css`, "a b.css", "ü.css", strings.Repeat("a", 197) + ".css"} {
		if CheckPath(bad) == nil { t.Errorf("%q accepted", bad) }
	}
}
func TestMimeFor(t *testing.T) // "x.CSS" → "text/css" (extension case-insensitive), "x.svg" → "image/svg+xml", "x.html" → error, "x" → error
func TestNewSizeCap(t *testing.T) // New("a.js", make([]byte, MaxSize)) ok; MaxSize+1 → error containing "20 MB"
func TestReadDirSkipsHiddenAndTemp(t *testing.T) // fstest.MapFS{"static/a.css", "static/.a.css.swp", "static/~$b.png", "static/c.png~", "static/.DS_Store"} → only "a.css"
func TestReadDirRejectsBadName(t *testing.T) // "static/My Logo.png" → error contains "My Logo.png"
func TestReadDirMissingRoot(t *testing.T) // → nil, nil
func TestWriteDirReplaces(t *testing.T) // pre-existing old.css and sub/old.png removed, sub/ removed, new files byte-identical
func TestVersion(t *testing.T) {
	a := []Meta{{Path: "a.css", SHA256: sha256.Sum256([]byte("x"))}}
	if Version(a) != Version(a) || len(Version(a)) != 10 { t.Fatal("unstable/len") }
	if Version(nil) == Version(a) { t.Fatal("empty equals non-empty") }
	b := []Meta{{Path: "a.css", SHA256: sha256.Sum256([]byte("y"))}}
	if Version(a) == Version(b) { t.Fatal("content change kept version") }
}
func TestResolve(t *testing.T) {
	b := Bases{App: "/static/w/demo/app/100/vabc/", Workspace: "/static/w/demo/files/vdef/"}
	got := b.Resolve("url(#app_files#bg.png) #WORKSPACE_FILES#x.css")
	want := "url(/static/w/demo/app/100/vabc/bg.png) /static/w/demo/files/vdef/x.css"
	if got != want { t.Fatalf("%q", got) }
}
func TestParseRef(t *testing.T) // "#APP_FILES#img/a.png"→{app,"img/a.png"}; "#WORKSPACE_FILES#b.css"→{workspace,"b.css"}; "https://cdn.x/y.js"→{external,URL}; "http://x/y.js", "app.css", "#APP_FILES#../a.css" → error
```

- [ ] **Step 2: Run tests, verify they fail**

Run: `go test ./internal/staticfile/...`
Expected: FAIL (package does not compile).

- [ ] **Step 3: Implement** the interfaces above. `Version` algorithm: sort a copy by Path, hash lines `path\x00hex(sha)\n`, return `hex[:10]`. `AppBase` → `fmt.Sprintf("/static/w/%s/app/%d/v%s/", url.PathEscape(ws), appID, ver)`.

- [ ] **Step 4: Run tests, verify pass**

Run: `go test ./internal/staticfile/...` → PASS

- [ ] **Step 5: Commit** `feat(staticfile): file validation, folder format, version and tokens`

---

### Task 2: Schema and metadata fields for app/page CSS/JS

**Files:**
- Create: `internal/db/migrations/0007_static_files.sql`
- Modify: `internal/meta/types.go` (App, Page), `internal/meta/load.go` (app + page selects), `internal/yamlio/yamlio.go` (`writeApp`, `Validate`), `internal/runtime/page.go:18-31,439-449` (ClientPage)
- Test: `internal/yamlio/yamlio_test.go`, `internal/db/migrate_test.go`

**Interfaces:**
- Consumes: `staticfile.ParseRef`
- Produces:
  - Table `apx.static_file` exactly as spec §5 plus trigger `static_file_notify` → `pg_notify('apx_static_changed', workspace_id::text)` via new function `apx.notify_static_changed()`; `grant select on apx.static_file to apx_gateway`.
  - Columns: `apx.app.css text not null default ''`, `apx.app.js text not null default ''`, `apx.app.css_files jsonb not null default '[]'`, `apx.app.js_files jsonb not null default '[]'`, `apx.page.css_files jsonb not null default '[]'`, `apx.page.js_files jsonb not null default '[]'`, `apx.page.js_onload text not null default ''`.
  - `meta.App` new fields `CSS, JS string` (`yaml:"css,omitempty"`, `yaml:"js,omitempty"`), `CSSFiles, JSFiles []string` (`css_files`, `js_files`, omitempty). `meta.Page` new `CSSFiles, JSFiles []string`, `JSOnload string` (`js_onload`). JSON tags same names.
  - `yamlio.Validate` rejects bad file-list entries via `ParseRef`, error `app.yaml: css_files[1]: …` / `page 3: js_files[0]: …`.

- [ ] **Step 1: Write failing tests**
  - `TestStaticFieldsRoundTrip` in yamlio_test: app with all four app fields and a page with `css_files`, `js_files`, `css`, `js`, `js_onload` → ImportApp → ExportDir → ReadDir equal (`reflect.DeepEqual` on those fields).
  - `TestFileListEntryValidated`: `css_files: ["app.css"]` → ImportApp error contains `css_files[0]`.
  - Migration test: `apx.static_file` rejects `size = 20*1024*1024+1` (check violation) and duplicate `(workspace, null app, path)` (unique violation).

- [ ] **Step 2: Run** `go test ./internal/yamlio/ ./internal/db/` → FAIL.
- [ ] **Step 3: Implement** migration, fields, load/insert of new columns, validation. ClientPage gets `CSSFiles, JSFiles []string`, `JSOnload string` (json `css_files`, `js_files`, `js_onload`, omitempty) copied raw for now (Task 5 resolves them).
- [ ] **Step 4: Run** the same command → PASS; then `go test ./...` → PASS.
- [ ] **Step 5: Commit** `feat(meta): app and page css/js file lists and js_onload`

---

### Task 3: DB store and import/export of static files

**Files:**
- Create: `internal/staticfile/store.go`
- Modify: `internal/yamlio/yamlio.go` (`ImportDir`, `ImportApp`, new `ImportAppFiles`, `ExportDir`), `cmd/apx/main.go` (usage + `files import|export`)
- Test: `internal/staticfile/store_test.go`, `internal/yamlio/yamlio_test.go`

**Interfaces:**
- Consumes: Task 1 `File`, `Meta`, `ReadDir`, `WriteDir`, `ParseRef`; Task 2 table.
- Produces:
  - `func Replace(ctx context.Context, tx pgx.Tx, wsID int64, appID int, files []File) error` — `appID == 0` is workspace scope; deletes paths not in `files`; inserts/updates only rows whose sha256 differs (select existing `(path, sha256)` first, never send unchanged bytes).
  - `func Metas(ctx context.Context, q meta.Querier, wsID int64, appID int) ([]Meta, error)` (sorted by path)
  - `func Load(ctx context.Context, q meta.Querier, wsID int64, appID int) ([]File, error)`
  - `func ImportWorkspace(ctx context.Context, admin *pgxpool.Pool, workspace string, files []File) error` — one tx, then re-checks every app of the workspace's `#WORKSPACE_FILES#` list refs (fail = rollback, error names app + entry).
  - `func ExportWorkspace(ctx context.Context, q meta.Querier, workspace, dir string) error`
  - `yamlio.ImportAppFiles(ctx, admin, workspace string, app *meta.App, files []staticfile.File) error` — ImportApp + `Replace` of the app's files in the same tx.
  - `yamlio.ImportApp` (unchanged signature) leaves files untouched. Both validate token list refs against the scope's paths inside the tx, after any Replace; error `page 2: css_files[0]: #APP_FILES#x.css: no such app file`.
  - `ImportDir` reads `staticfile.ReadDir(os.DirFS(dir), "static")` and calls `ImportAppFiles`. `ExportDir` also writes `dir/static` via `WriteDir`.
  - CLI: `apx files import <workspace> <dir>` and `apx files export <workspace> <dir>` (dir is the folder holding the files directly, no `static/` level).

- [ ] **Step 1: Write failing tests**
  - `TestReplaceSkipsUnchanged` (store_test): Replace {a.css, b.png}; record `updated_at`; Replace {a.css same bytes, b.png changed} → a.css `updated_at` unchanged, b.png changed; Replace {} → zero rows.
  - `TestScopesIsolated`: workspace file `x.css` and app file `x.css` coexist; `Metas(ws, 0)` and `Metas(ws, 100)` each return one.
  - `TestImportDirStatic` (yamlio): app dir with `static/img/logo.png` and `static/app.css`, app.yaml `css_files: ["#APP_FILES#app.css"]` → `ImportDir` ok; `ExportDir` to a fresh dir → `static/` byte-identical.
  - `TestMissingFileRefFails`: `js_files: ["#APP_FILES#nope.js"]` → error contains `no such app file`; DB unchanged (previous version still there).
  - `TestWorkspaceFileRefChecked`: app refs `#WORKSPACE_FILES#brand.css`; `ImportWorkspace` with `brand.css` ok; `ImportWorkspace` with empty set → error naming app id and `brand.css`.
- [ ] **Step 2: Run** `go test ./internal/staticfile/ ./internal/yamlio/` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** same → PASS; `go test ./...` → PASS.
- [ ] **Step 5: Commit** `feat(staticfile): store, app/workspace import and export`

---

### Task 4: Public static file server

**Files:**
- Create: `internal/staticfile/server.go`
- Modify: `internal/httpapi/server.go` (`Deps.Static *staticfile.Server`, routes), `cmd/apx/main.go:270-300` (construct, `go static.Listen(ctx)` beside `cache.Listen`)
- Test: `internal/staticfile/server_test.go`, `internal/httpapi/static_test.go`

**Interfaces:**
- Consumes: Task 3 `Metas`; Task 1 `Version`, `AppBase`, `WorkspaceBase`, `Bases`.
- Produces:
  - `func NewServer(gateway *pgxpool.Pool) *Server`
  - `func (s *Server) ServeApp(w http.ResponseWriter, r *http.Request)` for `GET /static/w/{ws}/app/{app}/{ver}/{path...}`
  - `func (s *Server) ServeWorkspace(w http.ResponseWriter, r *http.Request)` for `GET /static/w/{ws}/files/{ver}/{path...}`
  - `func (s *Server) Bases(ctx context.Context, workspace string, appID int) (Bases, error)`
  - `func (s *Server) Listen(ctx context.Context) error` — `LISTEN apx_static_changed`, payload workspace id → `Invalidate`
  - `func (s *Server) Invalidate(wsID int64)`
  - Cache: per-scope `[]Meta` + version; content LRU for files ≤ 1 MB, total ≤ 64 MB; larger files read from DB per request (`select content … where id = $1`).

- [ ] **Step 1: Write failing tests** (httpapi `static_test.go`, real DB, no login):
  - `TestStaticServeCurrentVersion`: GET with the current `v{ver}` → 200, body equal, `Content-Type: text/css; charset=utf-8`, `Cache-Control: public, max-age=31536000, immutable`, `X-Content-Type-Options: nosniff`, `ETag` = `"`+hex sha+`"`, no `Content-Disposition`.
  - `TestStaticServeStaleVersion`: `v0000000000` → 200, `Cache-Control: no-cache`.
  - `TestStaticIfNoneMatch` → 304.
  - `TestStaticCrossWorkspace404`: app 100 belongs to `demo`; GET `/static/w/other/app/100/...` → 404; workspace file of `demo` under `/static/w/other/files/...` → 404.
  - `TestStaticMissingAnd404Path`: unknown path → 404; `..` in path → 404 (never 500).
  - `TestStaticInvalidatedOnImport`: GET, re-import changed bytes, poll `Bases` until version changes (≤ 2 s), new content served.
- [ ] **Step 2: Run** `go test ./internal/httpapi/ -run Static` → FAIL.
- [ ] **Step 3: Implement**; register routes only when `Deps.Static != nil`; outside `csrf` concerns (GET).
- [ ] **Step 4: Run** → PASS; `go test ./...` → PASS.
- [ ] **Step 5: Commit** `feat(httpapi): serve static files publicly with versioned URLs`

---

### Task 5: Resolved assets in runtime payloads and print

**Files:**
- Modify: `internal/httpapi/handlers_page.go` (post-process ClientPage), `internal/httpapi/handlers_auth.go` (new `handleAppAssets`), `internal/httpapi/server.go` (route), `internal/runtime/page.go` (ClientPage `Files`), `internal/print/print.go` (funcs), `internal/httpapi/handlers_print.go` (pass bases)
- Test: `internal/httpapi/page_test.go`, `internal/print/print_test.go`

**Interfaces:**
- Consumes: Task 4 `Server.Bases`; Task 1 `Bases.Resolve/URLs`.
- Produces:
  - `GET /api/w/{ws}/app/{app}/assets` (session + app auth key, like nav) → `AppAssets{ CSSFiles, JSFiles []string; CSS, JS string; Files FileBases }` JSON `{css_files, js_files, css, js, files:{app, workspace}}`; lists resolved to URLs, inline css/js token-resolved.
  - `runtime.ClientPage.Files FileBases` (`json:"files"`), `type FileBases struct{ App string `json:"app"`; Workspace string `json:"workspace"` }`; page `css_files`/`js_files` resolved to URLs, `css`/`js`/`js_onload` token-resolved, by handlePage before writing.
  - Print template funcs `appFile(path string) string`, `wsFile(path string) string` (`print.Render` gains a `staticfile.Bases` argument).

- [ ] **Step 1: Write failing tests**
  - `TestAppAssetsResolved`: app with `css_files: ["#APP_FILES#app.css", "https://cdn.example/x.css"]`, `css: "body{background:url(#APP_FILES#bg.png)}"` → response URLs start with `/static/w/demo/app/100/v` and the https entry unchanged; css contains the resolved URL; user lacking app auth key → 403.
  - `TestPageFilesResolved`: page payload `files.app`/`files.workspace` set; `js_onload` token resolved.
  - `TestPrintAppFile`: template `<img src="{{appFile "logo.png"}}">` renders the app base + `logo.png`.
- [ ] **Step 2: Run** `go test ./internal/httpapi/ ./internal/print/` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(runtime): resolved app/page asset URLs and print file funcs`

---

### Task 6: Client asset loader

**Files:**
- Create: `web/src/render/assets.ts`
- Modify: `web/src/api/types.ts` (`ClientPage.files`, `css_files`, `js_files`, `js_onload`; `AppAssets`, `FileBases`), `web/src/api/client.ts` (`getAppAssets`), `web/src/render/template.ts` (reserved tokens)
- Test: `web/src/render/assets.test.ts`, `web/src/render/template.test.ts`

**Interfaces:**
- Produces:
  - `export function getAppAssets(ws: string, app: string | number): Promise<AppAssets>`
  - `export function addStylesheet(href: string, owner: string): () => void` — ref-counted per href: the `<link>` is removed only when its last owner releases
  - `export function addStyle(css: string, owner: string): () => void`
  - `export function loadScript(src: string): Promise<void>` — once per src per document (memoised promise); rejects on `error`
  - `export function runGlobalScript(code: string, key: string): boolean` — inline `<script>` once per key; returns false if already run
  - `export async function loadAppAssets(a: AppAssets): Promise<void>` — order per Global Constraints; failures reported, never thrown
  - `export function setFileBases(f: FileBases): void`, `export function fileBases(): FileBases`
  - `export function setAssetErrorHandler(fn: (msg: string) => void): void`, `export function reportAssetError(what: string, err: unknown): void`
  - `export function assetSignature(a: AppAssets): string` (stable JSON of the four fields)
  - `substitute()` replaces `#APP_FILES#` / `#WORKSPACE_FILES#` (any case) with `fileBases()` values before `#COLUMN#` lookup, unescaped.

- [ ] **Step 1: Write failing tests** (jsdom; fake script load by dispatching `load`/`error` on the inserted element)
  - `loads app assets in order`: assert DOM order link(css_files[0]), style, then scripts appended one at a time (second not inserted before first `load`), then inline script.
  - `script failure does not reject` → `loadAppAssets` resolves; error handler called with the URL.
  - `loadScript is once per src`: two calls → one `<script>`.
  - `stylesheet stays while another owner holds it`: owner A and B add same href; release A → link present; release B → gone.
  - `runGlobalScript runs once per key`.
  - template: `substitute('<img src="#app_files#a.png">', {})` with bases set → `<img src="/static/.../a.png">`.
- [ ] **Step 2: Run** `npm --prefix web test -- assets template` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(web): static asset loader and file tokens in templates`

---

### Task 7: Wire assets into the shell, pages and dev reload

**Files:**
- Create: `web/src/render/pageScripts.ts`, `web/src/shell/AppAssetsGate.tsx`
- Modify: `web/src/shell/AppShell.tsx:49` (wrap `<Outlet />`), `web/src/render/PageView.tsx:139` (styles + scripts before DAs), `web/src/da/engine.ts` (export `jsApi`), `web/src/devReload.ts` (invalidate `assets` too), `web/src/main.tsx` (asset error handler → notification when dev)
- Test: `web/src/render/pageScripts.test.ts`, `web/src/shell/shell.test.tsx`, `web/src/render/PageView.test.tsx`

**Interfaces:**
- Consumes: Task 6 loader functions; `bindDynamicActions(page, actions)`.
- Produces:
  - `export function jsApi(store: PageActions, depth: number): { setValue; refresh; submit }` (engine.ts; the `case 'js'` uses it)
  - `export function applyPageStyles(page: ClientPage, owner: string): () => void`
  - `export function startPage(page: ClientPage, actions: PageActions, bind?: typeof bindDynamicActions): () => void` — awaits page `js_files`, `runGlobalScript(page.js, key)` with key `${app_id}:${page_no}`, runs `js_onload` via `new Function('values','api', code)`, then binds DAs; cleanup cancels a not-yet-bound start and unbinds
  - `export function setReload(fn: () => void): void` (test hook; default `() => window.location.reload()`)
  - `AppAssetsGate({ ws, app, children })`: query `['assets', ws, app]`; first success → `setFileBases`, `await loadAppAssets`, render children (loader until then; on query error render children anyway and report); if a different app's assets were already loaded in this document → `reload()`; refetch with a different `assetSignature` → `reload()`.
  - Page declarations change detection: `startPage` remembers `js` per key; a different `js` for an already-run key → `reload()`.
- Behaviour: `PageStoreProvider` uses `useLayoutEffect(() => applyPageStyles(page, instance), [page, instance])` and replaces the DA effect with `useEffect(() => startPage(page, actions), [page, actions])`. Modal pages get the same via `PageHost`.

- [ ] **Step 1: Write failing tests**
  - `onload runs before load DAs and on every show` (pageScripts): spy bind; record order `['onload','bind']`; second `startPage` of same page → onload twice, declarations once.
  - `throwing onload still binds DAs`: `js_onload: "throw new Error('x')"` → bind called, error handler called with `page 3`.
  - `changed declarations reload`: start page with `js: 'var a=1'`, then same key `js: 'var a=2'` → reload spy called.
  - shell: `switching app reloads` — render gate for app 100 then 101 → reload spy; `children wait for app js` — child not rendered until the fake app script `load` fires.
  - PageView: page `css: '.x{}'` adds a `<style>` while mounted, removed on unmount.
- [ ] **Step 2: Run** `npm --prefix web test` → FAIL on the new tests.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `npm --prefix web test` → all PASS; `npm --prefix web run build` (tsc) → no errors.
- [ ] **Step 5: Commit** `feat(web): load app and page assets; reload on app switch and asset change`

---

### Task 8: Dev watcher and folder-backed updates

**Files:**
- Modify: `internal/appdir/appdir.go` (digest, Reimport, new `UpdateStatic`, new `FilesDir`), `cmd/apx/dev.go` (watch `static/` recursively; `--workspace-files <dir>`), `cmd/apx/main.go` (usage line)
- Test: `internal/appdir/appdir_test.go`, `cmd/apx/dev_test.go`

**Interfaces:**
- Consumes: Task 1 `ReadDir`, `New`; Task 3 `yamlio.ImportAppFiles`, `staticfile.ImportWorkspace`.
- Produces:
  - `Dir.Reimport` imports YAML + `static/` with `ImportAppFiles`; `digest` covers `static/**` (path + bytes); `Dir.Update` stays YAML-only (does not read `static/`).
  - `func (d *Dir) UpdateStatic(ctx context.Context, changes []FileChange) error` — `FileChange.Path` relative to `static/`; builds the new set from disk + changes, validates with `staticfile.New`, imports (`ImportAppFiles` with the current YAML app), then writes/deletes on disk; import failure writes nothing.
  - `type FilesDir struct { Path, Workspace string; Admin *pgxpool.Pool; OnImport func(); OnError func(error) }` with `Reimport(ctx) error` and `Update(ctx, changes []FileChange) error` (same import-then-write rule).
  - `apx dev <workspace> <dir> [--workspace-files <dir>]`; workspace import publishes `reload` with empty data (client invalidates all).
  - Watcher: events under `static/` (any depth, incl. new subdirs) and under the workspace dir trigger debounced reimport; skipped names per Task 1 don't trigger.

- [ ] **Step 1: Write failing tests**
  - `TestUpdateStaticWritesAfterImport`: UpdateStatic add `img/a.png` → file on disk + row in DB; UpdateStatic deleting a file referenced by `css_files` → error, file still on disk, DB unchanged.
  - `TestReimportSkipsUnchangedStatic`: digest unchanged → no import (OnImport count).
  - `TestFilesDirUpdate`: add/delete workspace file → DB follows.
  - `TestWatchStaticSubdir` (dev_test): create `static/new/x.css` after start → one reimport call.
- [ ] **Step 2: Run** `go test ./internal/appdir/ ./cmd/apx/` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** → PASS; `go test ./...` → PASS.
- [ ] **Step 5: Commit** `feat(dev): hot reload app and workspace static files`

---

### Task 9: Builder API for static files and app attributes

**Files:**
- Create: `internal/builder/static.go`
- Modify: `internal/builder/api.go` (`New(dir, files *appdir.FilesDir, gateway, ws)`, routes), `internal/builder/pages.go` (`getApp` adds attribute fields; `putAssets`), `internal/builder/refs.go` (file references), `cmd/apx/dev.go` (pass FilesDir or nil)
- Test: `internal/builder/static_test.go`

**Interfaces:**
- Consumes: Task 8 `UpdateStatic`, `FilesDir.Update`; Task 1 `ReadDir`, `Version`, `AppBase`, `WorkspaceBase`.
- Produces (all under `/api/w/{ws}/builder/`, builder guard):
  - `GET static?scope=app|workspace` → `{ configured: bool, base: string, files: [{path, mime, size, sha256}] }` (`configured` false and empty list for workspace when no FilesDir; `base` = versioned base URL of the target workspace/app)
  - `PUT static/{scope}/{path...}` raw body, `http.MaxBytesReader(MaxSize+1)` → `{ok:true}`; 413 `file is larger than 20 MB`; 400 for bad path/type; 409 when workspace scope not configured
  - `DELETE static/{scope}/{path...}` → 409 `{references:[…]}` when a file list references it; otherwise deletes (text mentions don't block)
  - `GET static/{scope}/references?path=` → `{ references: [{ where: string /* "app.yaml css_files" | "page 3 js" | "print template job_card" */, kind: "list"|"text" }] }` — searches lists, app/page css/js/js_onload, region settings/templates, column html_expr, print templates for `#APP_FILES#path` / `#WORKSPACE_FILES#path` (case-insensitive)
  - `PUT app/assets` `{css_files, js_files, css, js, base_hash}` via `saveApp`; `GET app` adds `assets: {css_files, js_files, css, js}`

- [ ] **Step 1: Write failing tests**
  - `TestStaticUploadSizeLimit`: PUT exactly `20<<20` bytes `big.png` → 200; `20<<20 + 1` → 413 with message.
  - `TestStaticUploadListDelete`: PUT `img/logo.png` → GET list contains it, file on disk under `static/img/`; DELETE → gone.
  - `TestStaticDeleteReferenced409`: app `css_files` refs `app.css` → DELETE 409 with `references[0].kind == "list"`; file still present.
  - `TestStaticRejectsBadType`: PUT `x.html` → 400.
  - `TestWorkspaceScopeUnconfigured`: no FilesDir → GET `configured:false`; PUT → 409.
  - `TestPutAppAssets`: save lists + css → app.yaml on disk contains them; stale `base_hash` → 409 (existing conflict behaviour).
- [ ] **Step 2: Run** `go test ./internal/builder/` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(builder): static file and app attribute API`

---

### Task 10: Builder UI — Static files, Application attributes, page code fields

**Files:**
- Create: `web/src/builder/editors/StaticFilesEditor.tsx`, `web/src/builder/editors/AppAttributesEditor.tsx`, `web/src/builder/props/CodeField.tsx`, `web/src/builder/props/FileListField.tsx`, `internal/builder/app/pages/p00007-static-files.yaml`, `internal/builder/app/pages/p00008-app-attributes.yaml`
- Modify: `internal/builder/app/app.yaml` (nav: Static files seq 40 → page 7, Application seq 50 → page 8, `auth_key: Builder`), `web/src/regions/index.ts` (register `builder_static_files`, `builder_app_attributes`), `web/src/builder/api.ts`, `web/src/builder/types.ts`, `web/src/builder/props/fields.ts` (kinds `js`, `css`, `filelist`), `web/src/builder/props/components.ts` (`pageCommon`), `web/src/builder/props/PropertyPanel.tsx` (render new kinds), `web/package.json` (`@codemirror/lang-javascript`, `@codemirror/lang-css`)
- Test: `web/src/builder/editors/StaticFilesEditor.test.tsx`, `web/src/builder/editors/AppAttributesEditor.test.tsx`, `web/src/builder/props/PropertyPanel.test.tsx`

**Interfaces:**
- Consumes: Task 9 endpoints.
- Produces:
  - `builderApi.staticFiles(scope)`, `uploadStatic(scope, path, file: Blob)`, `deleteStatic(scope, path)`, `staticReferences(scope, path)`, `saveAssets(assets, baseHash)`
  - `CodeField({ value, onChange, language: 'js' | 'css' })`
  - `FileListField({ value: string[], onChange })` — ordered list, add from a picker listing both scopes (inserting `#APP_FILES#…` / `#WORKSPACE_FILES#…`) or a typed `https://` URL, move up/down, remove
  - `pageCommon` replaces `js`/`css` textareas with: `css_files` (filelist, "CSS files"), `js_files` (filelist, "JavaScript files"), `css` (css, "Inline CSS"), `js` (js, "JavaScript: function and global variable declarations"), `js_onload` (js, "JavaScript: execute when page loads")
  - Static files page: tabs *App files* / *Workspace files*; table path/type/size; upload (multi, drag-drop, optional folder prefix), replace, delete (shows references; list references block, text references need confirm), download, copy reference, image thumbnail; Workspace tab shows "Start apx dev with --workspace-files <dir> to manage workspace files" when `configured` is false; banner text "Static files are public. Never put secrets or customer data in them."

- [ ] **Step 1: Write failing tests**
  - StaticFilesEditor: lists files from mocked API; upload calls `uploadStatic('app', 'img/logo.png', file)` when folder prefix `img`; delete of a list-referenced file shows the reference and no delete call; workspace tab unconfigured message.
  - AppAttributesEditor: edit css + add `#APP_FILES#app.css` via picker → `saveAssets` called with both and the base hash.
  - PropertyPanel: page selection shows the five new fields; `js_onload` edit updates the page draft.
- [ ] **Step 2: Run** `npm --prefix web test -- builder` → FAIL.
- [ ] **Step 3: Implement** (`npm --prefix web install @codemirror/lang-javascript @codemirror/lang-css`).
- [ ] **Step 4: Run** `npm --prefix web test` → PASS; `npm --prefix web run build` → OK.
- [ ] **Step 5: Commit** `feat(builder): static files and application attributes pages, code fields`

---

### Task 11: End-to-end, demo usage and docs

**Files:**
- Modify: `e2e/builder.spec.ts`, `demo/app/app.yaml` (+ `demo/app/static/app.css`, a small `demo/app/static/img/logo.png`), `demo/app/pages/p00001-home.yaml` (static region showing `#APP_FILES#img/logo.png`), `README.md` (sections: static files & tokens; `apx files import|export`; `apx dev --workspace-files`; trust model line "All workspace developers on one APX server must trust each other; host separate clients on separate servers."; Git LFS recommendation for large media)
- Test: `e2e/builder.spec.ts`, `demo/demo_test.go`

**Interfaces:**
- Consumes: everything above.

- [ ] **Step 1: Write failing tests**
  - e2e `static files and app css`: in the builder upload `brand.css` (`.apx-brand-test{color: rgb(1, 2, 3)}`) and a PNG, add `#APP_FILES#brand.css` in Application attributes, add a static region with `<img src="#APP_FILES#logo.png"><span class="apx-brand-test">x</span>` → preview shows image loaded (`naturalWidth > 0`) and span color `rgb(1, 2, 3)`.
  - e2e `page css leaves with the page`: page CSS `body{outline: 3px solid rgb(9, 9, 9)}` on page A; navigate to page B → outline gone.
  - `demo_test.go`: demo dir imports with its `static/` and the home page payload's static region resolves `#APP_FILES#`.
- [ ] **Step 2: Run** `go test ./demo/` and `npx --prefix e2e playwright test -c e2e/playwright.builder.config.ts --trace off` → new tests FAIL.
- [ ] **Step 3: Implement** demo files and README.
- [ ] **Step 4: Run** `go test ./...`, `npm --prefix web test`, both Playwright configs → PASS.
- [ ] **Step 5: Commit** `test(e2e): static files, app css and page css lifecycle; docs`
