# Static files, custom CSS and JavaScript — design

Date: 2026-12-14 · Status: approved by the author

## 1. Intent

Give solution builders the APEX "static application files / workspace files" capability:

- Upload CSS, JavaScript, images and fonts into a **file library**, at **app** scope or **workspace** scope.
- Load library files (and inline CSS/JS) **globally** (application attributes, every page) or **per page**.
- Reference library images anywhere HTML is authored (static regions, HTML expressions, print templates, CSS `url()`).

Why: client apps (RB is the reference: Store, Call Center, Photo Album, Customer InFlow) need their own branding, styling and shared JS helpers without changing the framework. RB's four apps share one brand, hence the workspace scope. This is also the base the later **theme builder** will stand on (logo, fonts and CSS served from the library, also on the login page).

This is piece 1 of 4 agreed with the author: CSS/JS/files → theme builder → global variables (app items) → sign-in options. The other three are out of scope here.

## 2. What exists today

- `apx.page.js` / `apx.page.css` columns exist, round-trip through YAML, and are editable as plain textareas in the page designer (`web/src/builder/props/components.ts` `pageCommon`). **The renderer never applies them.**
- No app-level CSS/JS, no static files.
- `apx.file` + `internal/files` is the **end-user upload store** (order photos). It is deliberately hostile to execution: UUID ids, session-required, `Content-Security-Policy: sandbox`, non-image types forced to `attachment`, `no-store`. It must stay that way and is **not** reused here.
- Templates: `web/src/render/template.ts` `substitute()` handles `&ITEM.` and `#COLUMN#`, HTML-escaped by default. Print templates are Go `html/template` with an `image` func (`internal/print/print.go`).
- Authoring: YAML app dir (`app.yaml`, `pages/*.yaml`) → `apx import` / `apx dev` hot reload → DB is runtime source of truth; builder writes files into the app dir and re-imports (`internal/appdir`). The builder is only mounted in dev mode.

## 3. Goals, non-goals, anti-goals

**Goals**
- App files and workspace files, up to **20 MB per file**.
- App attributes: `css_files`, `js_files`, inline `css`, inline `js`. Page: same four.
- Tokens `#APP_FILES#` and `#WORKSPACE_FILES#` resolve to the scope's base URL.
- Files live in git next to the YAML and round-trip through `apx import` / `apx export`; hot reload in `apx dev`.
- Browser caches files long-term; an edit is visible on next load.
- Builder UI to upload / replace / delete / preview files and to edit app and page CSS/JS with a code editor.

**Non-goals**
- Theme builder, global variables, sign-in options (later pieces).
- Bundling, minifying, transpiling, ES-module `import` graphs, source maps generation.
- Per-file authorization. Static files are public (see §6.3).
- End-user uploads into the library.

**Anti-goals (failure even if it works)**
- An end user (non-developer) can get a file into the library, i.e. run their own code in the app.
- Weakening `apx.file` serving rules.
- Tokens or file content reaching SQL.
- A broken custom script or stylesheet blanks the app.

## 4. Approaches

| | Approach | Trade-offs | Decision |
|---|---|---|---|
| **A** | Bytes in Postgres (`apx.static_file`); imported from the YAML dir's `static/` folder like pages; gateway serves from DB with an in-memory cache | DB grows (fine with a 20 MB cap). DB stays the single runtime source of truth, like metadata; deploy = import; works with several servers; export restores files | **Chosen by the author** |
| B | Serve `static/` straight from disk | Simplest, but production has no app dir; every deploy must copy files beside the binary and export can't restore them. Breaks the model | Rejected |
| C | Reuse `apx.file` store | Mixes trusted developer code with end-user uploads (security), files on local disk out of reach of export | Rejected |

## 5. Data model

Migration `0007_static_files.sql`:

```sql
create table apx.static_file (
    id           bigserial primary key,
    workspace_id bigint not null references apx.workspace(id) on delete cascade,
    app_id       int references apx.app(id) on delete cascade,   -- null = workspace scope
    path         text not null,          -- relative, slash-separated, e.g. 'img/logo.png'
    mime         text not null,
    size         bigint not null check (size <= 20 * 1024 * 1024),
    sha256       bytea not null,
    content      bytea not null,
    updated_at   timestamptz not null default now()
);
create unique index static_file_scope_path on apx.static_file (workspace_id, coalesce(app_id, 0), path);
```

- `apx_gateway`: `select` only. Writes happen only through import (admin pool), as for all metadata.
- NOTIFY on change (same mechanism as metadata triggers) so caches drop the scope.
- New columns: `apx.app.css`, `apx.app.js` (text, default `''`), `apx.app.css_files`, `apx.app.js_files`, `apx.page.css_files`, `apx.page.js_files` (`jsonb` array of strings, default `'[]'`).

**Path rules:** 1–200 chars; segments match `[A-Za-z0-9._-]+`, no segment `.` / `..`, no leading `/`, no backslash; case-sensitive. Invalid paths fail import with the file named.

**Type allowlist by extension** (anything else rejected at import / upload):
`css` text/css · `js`, `mjs` text/javascript · `json`, `map` application/json · `png jpg jpeg gif webp avif ico svg` images · `woff woff2 ttf otf` fonts · `txt` text/plain · `pdf` application/pdf. SVG is allowed: library files are developer-trusted at the same level as JS.

## 6. Runtime

### 6.1 URLs and tokens

- App scope: `/static/w/{ws}/app/{app}/v{ver}/{path...}`
- Workspace scope: `/static/w/{ws}/files/v{ver}/{path...}`
- `{ver}` = first 10 hex chars of SHA-256 over the scope's sorted `(path, sha256)` list. Any file change in the scope gives a new version for the whole scope (APEX does the same). Computed at import, cached with metadata.
- `#APP_FILES#` → `/static/w/{ws}/app/{app}/v{ver}/` ; `#WORKSPACE_FILES#` → `/static/w/{ws}/files/v{ver}/`. Trailing slash included, so authors write `#APP_FILES#img/logo.png`.
- The page/app JSON delivered to the client carries both base URLs, so the client resolves tokens without extra calls.

### 6.2 Serving

- Handler outside `/api`, no session, no CSRF (GET only).
- Lookup by workspace name + scope + path. Workspace isolation: the path's workspace and app must match the row; an app id belonging to another workspace is 404.
- Version in URL = current → `Cache-Control: public, max-age=31536000, immutable`. Version stale (deploy in progress, old tab) → serve current content with `Cache-Control: no-cache` (no 404s during deploys).
- Headers: stored `Content-Type` (`; charset=utf-8` for text types), `X-Content-Type-Options: nosniff`, `ETag` = file sha256; honour `If-None-Match` → 304. No `Content-Disposition` (inline).
- Memory cache: files ≤ 1 MB cached in an LRU (total ~64 MB); larger files streamed from the DB. Cache keyed by `(workspace, scope, path, sha256)`; dropped on NOTIFY.

### 6.3 Security

- Only developers write to the library: through the builder (dev mode, builder login + permission) or through `apx import` on the server. No runtime upload endpoint touches `apx.static_file`.
- **Static files are public** (no login) so the login page and the later theme can use them. Rule for authors, shown in the builder: *never put secrets or customer data in static files.*
- External `https://` URLs are allowed in `css_files` / `js_files` (CDN libraries) — **my call**; `http://` and other schemes are rejected at import.
- Tokens are never substituted into SQL.
- **Deployment trust model (decided by the author): one owner per server.** All workspaces share one origin, so any developer JS (library files, SVG, and the existing DA "execute JavaScript") can act in any other workspace the user is logged into in that browser. That is acceptable because every workspace on a server belongs to the same owner. The README states it: *all workspace developers on one APX server must trust each other; host separate clients on separate servers.* Per-workspace origins are out of scope.

### 6.4 Client loading (`web/src`)

A new asset loader module:

- **App level, once per app session** (when the shell for an app mounts): in order `css_files` as `<link rel=stylesheet>`, app inline `css` as `<style>`, then `js_files` as classic `<script>` tags loaded **sequentially** (each awaits `onload`), then app inline `js` executed as a classic inline `<script>` so top-level declarations become globals (APEX "function and global variable declaration"). The first page renders after app JS finished or failed.
- **Page level, every time a page (or modal page) is shown:** `css_files` links + inline `css` `<style>` added; removed when the page / modal unmounts. `js_files` loaded once per URL per document (scripts can't be unloaded; a second visit doesn't reload them).
- **Page inline JS is two fields, like APEX** (my call — each DA "execute JavaScript" is its own `new Function`, so helpers must be global to be visible to DAs):
  - `js` — *function and global variable declarations*: run once per document as a classic inline `<script>` the first time the page shows (top-level `function` / `var` become globals usable by DAs; not re-run on later shows, so `let`/`const` don't throw).
  - `js_onload` — *execute when page loads*: runs **every time the page shows**, after regions and items are mounted and **before** `load` dynamic actions, via `new Function('values', 'api', code)` with the same `values` / `api` as DA "execute JavaScript" (`web/src/da/engine.ts`).
  - New column `apx.page.js_onload text not null default ''`; YAML key `js_onload`.
- **Switching apps is a full document reload** (my call): moving from app A to app B (workspace home links, nav targets into another app) uses a real navigation, so A's globals and styles never leak into B. In `apx dev`, a change to any app- or page-level JS/CSS (inline or file) triggers a full window reload instead of the query refetch; other changes keep the current refetch.
- Order overall: app files → app inline → page files → page inline (page styles override app styles).
- Tokens are substituted (unescaped, as URLs) in app and page **inline** CSS and JS before use. Inside library CSS files, plain relative URLs work because the file's own URL is the base (`url(img/bg.png)`).
- Failure handling: a file that fails to load or code that throws → `console.error` with the file/page named; in dev mode also a non-blocking notification. Rendering continues.

### 6.5 Templates

- `substitute()` treats `#APP_FILES#` and `#WORKSPACE_FILES#` (case-insensitive) as reserved before `#COLUMN#` lookup; their values are base URLs and are not escaped beyond normal attribute safety (they contain only URL-safe chars). A column named `APP_FILES` is shadowed — acceptable.
- Print templates (Go): new funcs `appFile "img/logo.png"` and `wsFile "brand/logo.png"` return the full URL.

## 7. Authoring, import / export

Folder layout:

```
demo/app/app.yaml
demo/app/pages/*.yaml
demo/app/static/...            ← app files (path relative to static/)
demo/workspace/static/...      ← workspace files (separate folder)
```

YAML (app.yaml and each page file):

```yaml
css_files:
  - "#WORKSPACE_FILES#brand.css"
  - "#APP_FILES#app.css"
js_files:
  - "#APP_FILES#helpers.js"
css: |
  .order-card { border-left: 4px solid var(--brand); }
js: |
  function fmtPhone(p) { return p.replace(/(\d{3})(\d{3})(\d+)/, '$1-$2-$3') }
```

- File reference entries must be `#APP_FILES#…`, `#WORKSPACE_FILES#…` or `https://…`. A token reference to a path that doesn't exist in the scope fails import (catch typos early).
- `apx import <ws> <dir>` also imports `dir/static/` as the app's files: **full replace** of the app's set (files missing from the folder are deleted), unchanged files (same sha256) not rewritten.
- `apx export <ws> <appID> <dir>` writes `dir/static/`.
- New: `apx files import <ws> <dir>` / `apx files export <ws> <dir>` for workspace files (full replace, same rules).
- `apx dev <ws> <dir> [--workspace-files <dir>]`: watcher also watches `dir/static/` recursively and, if given, the workspace folder; the appdir digest includes static files so builder writes aren't re-imported twice.
- Note for git: 20 MB binaries bloat history; recommend Git LFS for large media (README note, not enforced).

## 8. Builder

- **Static files page** (new builder page + builder-only region type): two tabs, *App files* / *Workspace files*. Table: path, type, size, updated. Actions: upload (multi-file, drag-drop, optional folder prefix), replace, delete, download, copy reference (`#APP_FILES#path`), image preview. Upload limit 20 MB. Delete warns with the list of app/page references to that file (like page references). The *Workspace files* tab is read-only with an explanation when `apx dev` was started without `--workspace-files`.
- Builder API (dev only, builder guard): `GET builder/static?scope=app|workspace`, `PUT builder/static/{scope}/{path...}` (raw body, `MaxBytesReader` 20 MB), `DELETE builder/static/{scope}/{path...}`, `GET builder/static/{scope}/references?path=`. Writes go into the folder through `appdir` (`FileChange`), then re-import — same path as YAML saves.
- **Application attributes page** (new builder page): `css_files`, `js_files` (ordered list with picker from both scopes + free `https://` entry), `css`, `js` code editors. Saves `app.yaml` via the existing app-doc hash/conflict mechanism (`editors/appDoc.ts`).
- **Page properties:** add `css_files`, `js_files` (same list field); replace the `js` / `css` textareas with CodeMirror (`@codemirror/lang-javascript`, `@codemirror/lang-css`, new deps).

## 9. Testing

- Go: path validation and allowlist; size cap; import full-replace and unchanged-skip; export round-trip (byte-identical); version changes when any file changes; serving headers (immutable vs no-cache, ETag/304, nosniff, content type); cross-workspace / cross-app 404; reference-to-missing-file import error; `https` vs `http` external URLs; print `appFile` / `wsFile`.
- Web: loader order (app before page, files before inline), sequential script loading, page CSS removed on unmount (incl. modal close), page JS runs before `load` DAs and on every show, script files loaded once, failure doesn't block render, token substitution in templates and inline code.
- E2E: upload a logo and a CSS file in the builder, add to app attributes, see style + image applied on a page; per-page CSS gone after navigating away.

## 10. Calls made (author may correct)

- Static files public, no login (needed for login page/theme).
- Scope-wide version in URL instead of per-file hash.
- External `https://` URLs allowed in file lists.
- Page JS split into `js` (global declarations, once per document) and `js_onload` (every show, before `load` DAs); app inline JS runs once as global script.
- Switching apps = full document reload; in dev, JS/CSS changes = full window reload.
- Static files stay out of `appdir.Update`'s per-save directory re-read (hash them separately); workspace files get their own watcher/import path and their own invalidation, not the single-app `appdir.Dir`.
- Missing token reference fails import.
- Workspace files folder passed explicitly to `apx dev` / `apx files`.

## 11. Left to the builder

Cache sizes, exact builder table layout and icons, CodeMirror setup details, NOTIFY channel naming, migration of existing (empty) data, test fixture layout.
