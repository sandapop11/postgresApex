# APX

APX is an APEX-style low-code runtime on PostgreSQL 17. Applications are
metadata (apps, pages, regions, items, buttons, processes, validations,
dynamic actions, LOVs, print templates) authored as YAML, imported into the
`apx` schema and rendered by a React single-page app. Each workspace is a
PostgreSQL schema with its own login role, so application SQL runs with that
workspace's privileges only.

- `cmd/apx` - the CLI and HTTP server (`apx serve`, `apx dev`, ...)
- `internal/` - Go packages (metadata, runtime, HTTP API, auth, files, print, YAML import/export)
- `web/` - React + TypeScript + Vite + Mantine front end, embedded into the binary from `web/dist`
- `demo/` - the demo ERP (a jewelry workshop): `schema.sql`, `seed.sql` and the app YAML in `demo/app`
- `scripts/demo-setup.ps1` - sets up (or resets) the demo workspace
- `e2e/` - Playwright end-to-end smoke tests against the demo

## Prerequisites

- Go 1.26
- Node.js 22 (npm)
- PostgreSQL 17, with `psql` on `PATH` (or set `PSQL`; the demo script also looks in
  `C:/Program Files/PostgreSQL/17/bin`)
- Windows PowerShell 5.1+ for `scripts/demo-setup.ps1`

## Configuration

All configuration comes from environment variables.

| Variable | Used by | Meaning |
| --- | --- | --- |
| `APX_ADMIN_DSN` | `migrate`, `workspace`, `import`, `export`, `user`, `group`, `dev` | Superuser DSN, e.g. `postgres://postgres@localhost:5432/apx` |
| `APX_DSN` | `serve`, `dev` | DSN of the gateway role, e.g. `postgres://apx_gateway:<password>@localhost:5432/apx`; its host/database/TLS settings are also used for the workspace pools |
| `APX_GATEWAY_PASSWORD` | `migrate` | Password set on role `apx_gateway` |
| `APX_WORKSPACE_SECRET` | `migrate`, `workspace create`, `serve` | Secret from which each workspace role's login password is derived (never stored). Falls back to `APX_GATEWAY_PASSWORD`. After changing it, run `apx migrate` again to re-sync the role passwords |
| `APX_WORKSPACE_POOL_SIZE` | `serve` | Maximum connections per workspace pool (default 4) |
| `APX_LISTEN` | `serve`, `dev` | Listen address (default `:8080`; `apx dev` defaults to `127.0.0.1:8080`, loopback only) |
| `APX_FILES_DIR` | `serve` | Directory for uploaded files (default `./data/files`) |
| `APX_DEV` | `serve` | `1` enables dev mode (set automatically by `apx dev`) |
| `APX_DEMO_ADMIN_PASSWORD`, `APX_DEMO_VIEWER_PASSWORD` | `demo-setup.ps1`, E2E | Passwords of the demo users `admin` and `viewer`. The setup script uses them only when it creates a user; the E2E tests log in with them |
| `APX_TEST_ADMIN_DSN` | `go test` | Superuser DSN of the Postgres cluster the Go tests create their throwaway databases in (see [Tests](#tests)) |
| `PSQL` | `demo-setup.ps1` | Path to `psql` |

Locally, keep these in `apx.local.env.ps1` in the repository root (it is
gitignored; never commit it or any password) and dot-source it in PowerShell:

```powershell
# apx.local.env.ps1
$env:APX_ADMIN_DSN            = 'postgres://postgres:<password>@localhost:5432/apx'
$env:APX_GATEWAY_PASSWORD     = '<gateway password>'
$env:APX_WORKSPACE_SECRET     = '<workspace secret>'
$env:APX_DSN                  = 'postgres://apx_gateway:<gateway password>@localhost:5432/apx'
$env:APX_LISTEN               = ':8080'
$env:APX_FILES_DIR            = './data/files'
$env:APX_DEMO_ADMIN_PASSWORD  = '<password for demo user admin>'
$env:APX_DEMO_VIEWER_PASSWORD = '<password for demo user viewer>'
```

```powershell
. .\apx.local.env.ps1
```

## Setup

Create the database (`createdb apx`), then build the web app and set up the
demo workspace:

```powershell
. .\apx.local.env.ps1
npm --prefix web ci
npm --prefix web run build          # output goes to web/dist, embedded by go build
.\scripts\demo-setup.ps1
```

`scripts/demo-setup.ps1` builds `apx.exe`, runs `apx migrate`, creates the
workspace `demo` if needed, loads `demo/schema.sql` and `demo/seed.sql` as the
workspace role (this drops and recreates the demo tables, so every run resets
the demo data), imports `demo/app` as app 100, grants the groups `admins` (all
demo permissions) and `viewers` (`Order_View`), and creates the users `admin`
and `viewer` with the `APX_DEMO_*` passwords (an existing user keeps its
password). Pass `-NoBuild` to reuse an existing `apx.exe`.

## Running

```powershell
. .\apx.local.env.ps1
.\apx.exe dev demo demo/app
```

`apx dev <workspace> <dir>` runs the server in dev mode and re-imports the
app YAML whenever a file in `<dir>` changes; open pages re-render from the new
metadata without a full reload (an import error is printed and shown in the
browser instead). If the watcher cannot start, `apx dev` exits with an error.
Open <http://localhost:8080/w/demo/login> and sign in as `admin` or `viewer`;
you land on the demo app's home page
(<http://localhost:8080/w/demo/app/100/page/1>). After login without a `next`
URL the SPA opens the home page of the workspace's only app, or the app list at
`/w/<workspace>` when there are several (or none); `/w/<workspace>/app/<id>`
opens that app's home page (`home_page` in `app.yaml`).

`apx serve` runs the server without the file watcher. For front-end work,
`npm --prefix web run dev` starts the Vite dev server, which proxies `/api` to
`http://localhost:8080`.

### The builder

`apx dev` also provisions the visual builder: a reserved workspace `builder`
with the APX Builder app (id 999999, embedded in the binary and re-imported on
every start). `apx serve` never does this; a `builder` workspace in a
production database is inert and has no builder routes. To use it, start
`apx dev`, then create a developer and grant the `Builder` permission:

```text
apx user add builder alice developers     (password read from stdin)
apx group grant builder developers Builder
```

Open <http://localhost:8080/w/builder/login> and sign in as that user. The
builder edits the app directory given to `apx dev`. Its session is separate
from your sessions in other workspaces.

The builder is a development tool only. Its session cookie is scoped by path,
which is not an isolation boundary inside one origin: any page served by the
same `apx dev` (including the designer's preview iframe, page `js`, and
`raw_html` static regions of the app being built) can call the builder API
with your builder session and so edit or delete the app's files. Only run
`apx dev` on apps whose code you trust, and keep it bound to localhost.

Other commands:

```text
apx migrate
apx workspace create <name>
apx import <workspace> <dir>                  (also imports <dir>/static/)
apx export <workspace> <appID> <dir>          (also writes <dir>/static/)
apx files import <workspace> <dir>            (workspace static files)
apx files export <workspace> <dir>            (dir must be new or empty)
apx user add <workspace> <username> [group ...]   (password read from stdin)
apx group grant <workspace> <group> <PERMISSION_KEY ...>
apx serve
apx dev <workspace> <dir> [--workspace-files <dir>]
```

## Tests

### Go

The Go tests create (and drop) their own `apx_test_*` databases through
`APX_TEST_ADMIN_DSN`. Point it at a separate, disposable Postgres 17 cluster,
not at the cluster holding your dev database. Locally that is the test cluster
on port 5433:

```bash
APX_TEST_ADMIN_DSN=postgres://postgres@localhost:5433/postgres go test ./...
```

```powershell
$env:APX_TEST_ADMIN_DSN = 'postgres://postgres@localhost:5433/postgres'; go test ./...
```

Without `APX_TEST_ADMIN_DSN` the tests default to
`postgres://postgres:postgres@localhost:5432/postgres`.

### Web

```bash
npm --prefix web test
```

### End to end

The Playwright smoke tests (`e2e/demo.spec.ts`) cover the phase-1 exit
criteria on the demo app: the orders grid (25 rows, status filter, sort), the
new-order modal (field error, popup LOV, BS date picker, lakh-formatted price,
photo upload), the order detail (photo, update-status modal with the JSON
stone form) and its status log, the printed job card with the BS date, and
the `viewer` user's restricted view.

```powershell
npm --prefix e2e ci
npx --prefix e2e playwright install chromium
. .\apx.local.env.ps1
.\scripts\demo-setup.ps1 -NoBuild               # optional: reset the demo data first
npx --prefix e2e playwright test --trace off
```

The tests need the demo set up and `APX_DEMO_ADMIN_PASSWORD` /
`APX_DEMO_VIEWER_PASSWORD` set; they fail fast without them. A server already
listening on `APX_LISTEN` is reused; otherwise Playwright builds the web app
and starts `go run ./cmd/apx serve` with the current environment. The tests
add orders, so they assert relative changes and can be re-run without a reset.

#### Builder

`e2e/builder.spec.ts` drives the builder in a real browser: separate builder
and app logins, dragging an item onto the order form and seeing it in the
preview (and an unsaved edit surviving the dev reload), the exit criterion (the
list + modal form wizard on a table with a lookup, a navigation entry, then
creating and editing a row in the preview), the hand-edit conflict dialog, the static files
and application pages (uploading `brand.css` and an image, loading the stylesheet
on every page, a static region showing the image) and a page's inline CSS
leaving with the page.
It has its own config and a throwaway environment on the test cluster, so it
needs no dev setup and never touches your dev database:

```powershell
npm --prefix e2e ci
npx --prefix e2e playwright install chromium
npx --prefix e2e playwright test -c e2e/playwright.builder.config.ts                    # builder + demo specs
npx --prefix e2e playwright test -c e2e/playwright.builder.config.ts --project builder  # builder only
```

Global setup (`e2e/builder.setup.ts`) builds the web app and `apx`, recreates
database `apx_e2e` on `postgres://postgres@localhost:5433` (the Go test
cluster; override with `APX_E2E_PG`, port 5432 is refused), migrates it,
creates workspace `demo` with the demo schema, seed data, users and groups plus
the tables `e2e_country` / `e2e_supplier`, copies `demo/app` to
`%TEMP%\apx-e2e-builder\app` and starts `apx dev demo` on that copy at
`127.0.0.1:8091`; once the builder workspace exists it adds the builder user.
All passwords and secrets are fixed test values in `e2e/builder-env.ts`
(`APX_GATEWAY_PASSWORD` / `APX_WORKSPACE_SECRET` match the Go tests). Psql
comes from `$PSQL` or the PostgreSQL 17 default path. Teardown, and a failed
setup, stop the server and drop `apx_e2e` with its roles `ws_demo` and
`ws_builder` (the Go builder tests create `ws_builder` too, so do not run both
at once, and the Go builder tests fail while it exists; setup refuses to start
when those roles exist without `apx_e2e`). `APX_E2E_KEEP=1` keeps them for debugging (the
next run drops them); `APX_E2E_SKIP_WEB_BUILD=1` reuses the current
`web/dist`. The repository's `demo/app` is never written.

## Authoring apps in YAML

An app is a directory: `app.yaml` (id, alias, name, `home_page`, `auth_key`,
`nav`, `lovs`, `print_templates`) and `pages/pNNNNN-<alias>.yaml`, one file
per page (regions, items, buttons, computations, validations, processes,
dynamic actions). `demo/app` is a complete example. Import it with
`apx import <workspace> <dir>` (or let `apx dev` do it on every change) and
export an app with `apx export`.

The YAML fields are the `yaml` tags of the structs in
[`internal/meta/types.go`](internal/meta/types.go). The `settings` keys of each
region, item and process type, print template fields and condition types are
listed in the package doc comment at the top of that file, together with the
dynamic action settings, `client_condition` shapes and region column fields.

Region data (report, grid, chart, json_form schema) follows the APEX refresh
model: it loads with the page and reloads only on a `refresh` dynamic action,
a `dialog_closed` refresh or a submit result's refresh (plus the region's own
paging, sorting and filtering). Changing an item does not requery a region by
itself; item values are read when the region fetches. To filter a region by an
item, add a `change` dynamic action on the item with
`{action: refresh, settings: {regions: [<region>]}}` (see
`demo/app/pages/p00002-orders.yaml`). A refresh returns paged regions to page 1.

A column's `html_expr` is shown as text by default. With `escape: false` the
template itself is HTML, but the substituted `#COL#` / `&ITEM.` values are
always HTML-escaped (like a static region with `raw_html: true`); a value is
never inserted as raw HTML.

Items and buttons sit in a region's body by default: items in its grid,
buttons in a strip below its content. Give one a `position` to place it in a
bar above (`top_left`, `top_center`, `top_right`, under the region title) or
below (`bottom_left`, `bottom_center`, `bottom_right`, after paging and
child regions) the region content, for example a search field and an Add
button above a report:

```yaml
items:
  - {name: P2_SEARCH, type: text, label: Search, region_static_id: orders, position: top_left}
buttons:
  - {static_id: ADD, label: Add order, region_static_id: orders, position: top_right, action: redirect, target: {page: 4}}
```

Several components in one slot show in `seq` order. In the builder's page
designer, select a region (or start dragging an item or button) to see its six
slot placeholders and drop onto one, or set Position in the property panel.

Print templates (`print_templates` in `app.yaml`) have `data_sql` (binds
`:ITEM` from the URL parameters and the session), `template_html` (Go
`html/template` with `.Rows`, `.Row`, `.Params`, `.Today` and the functions
`lakh`, `bsdate` and `image`), `page_size` and an optional `auth_key`. The
template's `auth_key` is checked in addition to the app's, like a page's, so a
template showing cost prices can be limited to users with that permission (the
server answers 403 otherwise). Link to a template from a button `target` or a
column `link` with `url: "print:<template>?P3_ID=&P3_ID."` (`&ITEM.` page
values, `#COLUMN#` row values); it opens in a new tab.

### Static files, CSS and JavaScript

An app can ship static files (images, fonts, stylesheets, scripts) and custom
CSS / JavaScript. App files live in `<appdir>/static/` (any sub-folders); files
shared by all apps of a workspace live in a separate folder of your choice.
`app.yaml` and every page file accept:

```yaml
css_files:
  - "#WORKSPACE_FILES#brand.css"
  - "#APP_FILES#app.css"
  - "https://cdn.example.com/lib.css"
js_files:
  - "#APP_FILES#helpers.js"
css: |
  .order-card { border-left: 4px solid var(--brand); }
js: |
  function fmtPhone(p) { return p.replace(/(\d{3})(\d{3})(\d+)/, '$1-$2-$3') }
js_onload: |          # pages only
  console.log('page shown', values)
```

- A `css_files` / `js_files` entry is `#APP_FILES#<path>`, `#WORKSPACE_FILES#<path>`
  (uppercase tokens) or an `https://` URL. Anything else fails the import, and so
  does a token entry that names a file which does not exist.
- Load order: app `css_files`, app `css`, app `js_files` (one after the other),
  app `js`, page `css_files`, page `css`, page `js_files`, page `js`, page
  `js_onload`, then the page's `load` dynamic actions. App code loads once per
  app session; page styles are removed when the page is left.
- `js` declares functions and global variables: it runs once per document, as a
  classic inline `<script>`, so dynamic actions can call them. `js_onload` runs every time
  the page is shown, after the regions are mounted, with `values` and `api` like
  the dynamic action "execute JavaScript". A failing file or throwing code is
  logged with `console.error` (and shown as a notification in `apx dev`); it
  never blocks the page.
- `#APP_FILES#` and `#WORKSPACE_FILES#` (case-insensitive) are replaced by the
  scope's base URL, with a trailing slash, in static regions, column
  `html_expr`, inline `css` / `js` and print templates, e.g.
  `<img src="#APP_FILES#img/logo.png">`. Print templates (Go) also have
  `{{appFile "img/logo.png"}}` and `{{wsFile "brand/logo.png"}}`.
- Files are served without a login at `/static/w/<ws>/app/<app>/v<version>/<path>`
  and `/static/w/<ws>/files/v<version>/<path>`, where `<version>` changes when
  the scope's files change, so they are cached for a year. A path is 1-200
  characters of `A-Za-z0-9._-` segments; a file is at most 20 MB; the
  extension must be one of css, js, mjs, json, map, png, jpg, jpeg, gif, webp,
  avif, ico, svg, woff, woff2, ttf, otf, txt, pdf. Editor temp files
  (`.foo.swp`, `~$x.png`, `x.png~`, `.DS_Store`) in `static/` are skipped.
- **Static files are public.** Never put secrets or customer data in them.
- **All workspace developers on one APX server must trust each other; host
  separate clients on separate servers.** All workspaces share one origin, so
  developer JavaScript (library files, SVGs, the "execute JavaScript" dynamic
  action) can act in any other workspace the user is logged into in the same
  browser.
- `apx import <workspace> <dir>` replaces the app's static files with
  `<dir>/static/` (missing files are deleted, unchanged files are not
  rewritten); `apx export` writes them back. Workspace files have their own
  commands, with the same rules:

  ```text
  apx files import <workspace> <dir>
  apx files export <workspace> <dir>
  ```

  `apx files import` refuses a `<dir>` that does not exist (it would delete
  every workspace file) and prints how many files were added, changed and
  deleted; `apx files export` writes only into a new or empty directory.

  `apx dev <workspace> <dir> [--workspace-files <dir>]` also watches
  `<dir>/static/` and, when given, the workspace folder, and re-imports on
  change; the builder's "Static files" page manages workspace files only when
  `--workspace-files` is given.
- In the builder, "Static files" uploads, replaces, downloads and deletes files
  (deleting one that a file list names is refused), "Application" edits the
  app-level lists and code, and the page properties have the same five fields
  ("CSS files", "JavaScript files", "Inline CSS", "JavaScript: function and
  global variable declarations", "JavaScript: execute when page loads").
- Large media (a file can be 20 MB) bloats git history; use Git LFS for them.
  `demo/app/static/` shows a stylesheet and a logo used by the home page.

### Theme

An app's look lives in `app.yaml` under `theme:`; every field is optional and
an app without one looks as before. The builder's **Theme** page edits it (and
the application `name`) with a live preview.

```yaml
name: Craft orders              # shown in the header and the browser tab
theme:
  primary_color: "#0b7285"      # hex, or a Mantine color name (blue, teal, grape, ...)
  color_scheme: light           # light | dark | auto (follows the device)
  radius: sm                    # xs | sm | md | lg | xl
  font_family: "Inter, sans-serif"
  header:
    logo: "#APP_FILES#img/logo.png"   # or an https:// URL
    hide_name: false
    background: "#0b7285"
    color: "#ffffff"
  nav:
    layout: side                # side | top (menu in the header, children as dropdowns) | none
    width: 240                  # side menu width, 160-400 px
    background: "#f1f3f5"
    color: "#212529"
    show_icons: true
  footer:
    text: "© {year} Craft Ltd"  # no text, no footer; {year} is the current year
    background: ""
    color: ""
```

Colors are hex (`#rgb` or `#rrggbb`). With `show_icons`, a nav entry's `icon`
is an image when it is a file token, a path or a URL (`#APP_FILES#img/home.svg`),
and otherwise CSS classes on an `<i>` element — e.g. `fa fa-home` with Font
Awesome loaded through the app's CSS files. On narrow screens a top menu folds
into the menu drawer. Anything the theme does not cover belongs in app CSS.
