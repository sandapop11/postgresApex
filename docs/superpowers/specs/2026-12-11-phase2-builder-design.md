# Phase 2 — Builder (Developer Mode) Design

Date: 2026-12-11. Extends [2026-12-09-postgres-apex-design.md](2026-12-09-postgres-apex-design.md) §7 phase 2, and amends its §5.6.

## 1. Intent

A web UI, in the spirit of Oracle APEX's Page Designer, for building APX apps by clicking instead of hand-writing YAML: pick a page, drag components (regions, items, buttons) onto it, set their properties, save, and see the real page update.

**Who:** developers and semi-developers who can write SQL. Not end users, not customizers (simple mode is phase 3).

**Why:** YAML authoring works and is not painful, but a visual builder makes building faster and lowers the entry bar for semi-developers, as APEX does.

**Success (from the main spec):** a new CRUD module (list page + modal form + lookup) built entirely in the builder in under an hour.

## 2. Decisions taken in conversation

| Decision | Choice |
|---|---|
| Users | Developers / semi-developers with SQL knowledge |
| Interaction | APEX-style: component tree, drag-and-drop layout, property panel |
| Where edits go | **YAML files only.** The builder writes the app's YAML files; the existing dev pipeline imports them. The builder never writes app metadata to the database directly. |
| Preview | Live preview of the real page, refreshed after each save |
| Built on | **The engine (Approach A):** the builder is itself an APX app |
| Login | Separate builder username and password |

### Amendment to main spec §5.6

§5.6 said the database is the source of truth and the builder writes the database, with YAML as export. **Replaced by:** for development, the YAML files in git are the source of truth for app metadata. The builder edits those files. The database holds the imported runtime copy (as today with `apx dev`). Moving between environments stays `git` + `apx import`. `apx export` remains for recovering YAML from a database.

Consequence: the builder is a **dev-time tool**. It runs only under `apx dev`, where the app directory is on disk. `apx serve` (production) never exposes it.

## 3. Goals, non-goals, anti-goals

**Goals**
- Create, edit, delete, renumber pages of the app served by `apx dev`.
- Edit page components: regions, items, buttons, processes, validations, computations, dynamic actions (+ actions), region columns.
- Edit app-level: LOVs and navigation entries.
- Drag-and-drop layout using the existing model (`seq`, region `col_span`, region `parent_static_id`, item `region_static_id`) plus two new item fields, `col_span` and `new_row` (§6.9).
- Property panel with type-aware fields for every region, item, process, validation and DA action type the engine supports.
- SQL editor with syntax highlighting and "validate" against the target workspace schema.
- Pickers: tables, columns of a table, LOVs, items of the page, pages of the app, permission keys already in use.
- "Create page" wizard: blank page, report/grid on a table, form on a table, and **list + modal form pair** on a table.
- Live preview of the page being edited.
- Raw YAML editor per file as an escape hatch for anything the property panel does not cover (app items, print templates, unusual settings).

**Non-goals (this phase)**
- Simple mode / customization patches (phase 3).
- Managing users, groups and permission grants (stays in the CLI; these live in the database, not YAML). The builder only sets `auth_key` fields.
- Several apps per `apx dev` session; the builder edits the one app `apx dev` serves.
- Real-time co-editing of one page by several people.
- Schema design (create table / alter table). Developers do DDL in SQL as today.
- Running in production (`apx serve`).

**Anti-goals (would be failure even if it works)**
- Builder saves that silently lose or corrupt hand-edited YAML (other than the accepted formatting change, §6.4).
- A saved file the importer then rejects, leaving files and database out of step.
- Builder-only region types usable by ordinary apps, or a builder API reachable without builder login.
- A builder session able to read or change another workspace's data.

## 4. Constraints from the existing system

- Runtime metadata comes from `apx.*` tables, loaded by `yamlio.ImportDir`, which **replaces the whole app** (deletes and reinserts pages, LOVs, nav, app items, print templates) in one transaction.
- `apx dev <ws> <dir>` watches `dir` and `dir/pages`, debounces 300 ms, re-imports, invalidates the cache and sends SSE `reload` (or `error`) on `/api/dev/events`.
- Workspace SQL runs only as the workspace's own role and cannot read `apx.*` (main spec §5.1 amendment). So builder screens cannot be plain SQL regions over metadata; a Go builder API is required.
- One session cookie today, `Path=/`, shared across workspaces. A browser can hold only one APX login at a time.
- Region types are registered in `web/src/render/registry.ts` (`registerRegion`).
- Only regions have `col_span`. Items in a region are laid out by `region.settings.columns` (default 2) in an equal-width grid (`web/src/render/ItemHost.tsx`); items have no width of their own.
- Pages refer to each other by number (`parent_page`, column `link`, button `target`, nav `target`, `clear_state.pages`) and by item name (`P<n>_` names, `:P<n>_X` binds in SQL). Nothing checks these references at import.
- `sqlbind.Prepare(ctx, tx, schema, src)` already probes SQL with `:ITEM` binds against a schema.
- `yamlio.ReadDir` / `validate` / `writeYAML` already read, check and write the YAML layout.

## 5. Approaches considered

| | Approach | Trade-offs | Outcome |
|---|---|---|---|
| **A** | Builder is an APX app on the engine, in its own workspace; heavy UI as builder-only React region types calling a Go builder API | Reuses shell, nav, modals, permissions, login; dogfoods the engine. Needs a "builder-only" region guard and per-workspace cookies. | **Chosen** by the author |
| B | Separate hand-written React SPA at `/builder` | Fastest to a polished drag-drop UX; but a second login system and not built on the engine. | Rejected |
| C | Builder pages as plain SQL regions over metadata | Least custom code, but region SQL cannot reach YAML files or `apx.*`, and no drag-drop. | Ruled out by §4 |

## 6. Design

### 6.1 Overview

```
Browser
 ├─ /w/builder/app/1/...      builder app (APX pages; builder_* region types)
 │     └─ calls /api/w/builder/builder/*   (Go builder API, builder session)
 └─ iframe /w/<ws>/app/<id>/page/<n>       live preview (target app, its own session)

apx dev <ws> <dir>
 ├─ serves both apps
 ├─ builder API: read dir → edit model → validate → import (tx) → write file
 └─ watcher: imports hand edits; skips files the builder just wrote
```

### 6.2 Builder workspace, login, permission

- A reserved workspace named `builder`. On start, `apx dev` creates it if missing and imports the builder app, which ships embedded in the binary (`go:embed`), on every start.
- Developer accounts are ordinary users of the `builder` workspace: `apx user add builder <name> developers`, then `apx group grant builder developers Builder`. This gives the separate username and password.
- Every builder page and every builder API route requires permission key `Builder`.
- `apx serve` does not import the builder app and does not register builder routes. A `builder` workspace in a production database is inert.
- **Builder app id (my call):** app ids are a global primary key, so the builder app uses a reserved id (`999999`) that ordinary apps must not use; `apx import` rejects it outside the `builder` workspace.

**Page file names (my call):** `ReadDir` does not record which file each page came from (e.g. `p00007-craftsmen form.yaml` holds alias `craftsman-form`). The builder API tracks the source file per page and keeps the existing file name unless the page number or alias changes, in which case it writes the canonical `pNNNNN-<alias>.yaml` name and removes the old file.

### 6.3 Per-workspace session cookies

To hold a builder login and a target-app login (for the preview) at once, the session cookie is scoped per workspace: name stays the same, `Path=/api/w/<ws>/`. All authenticated endpoints already live under `/api/w/{ws}/`. Login and logout set and clear the cookie with that path. This is a small change to `handlers_auth.go`, with a test that two workspaces' sessions coexist in one cookie jar.

(Page routes like `/w/<ws>/...` are client-side, so they need no cookie.)

### 6.4 YAML write path (the core)

The builder API keeps no state of its own. Each save:

1. Read the app directory with `yamlio.ReadDir` into the in-memory `meta.App`.
2. Check the **base version**: the client sends the SHA-256 of the file content it loaded. If the file on disk differs (a hand edit or another builder user), return `409 Conflict` with the current content; the UI shows "changed on disk, reload". This protects hand edits and concurrent users.
3. Apply the change: replace one page (whole-page JSON from the client), or the LOV/nav set, or delete/renumber a page.
4. `normalize` + `validate` as the importer does.
5. **Import into the database in a transaction** (same code path as `ImportDir`, given the in-memory app). If it fails, return the error and write nothing. Files and database never disagree.
6. Write the changed file(s) with the same encoder as `apx export` (`writeYAML`). Page renumber or alias change renames the file. Write via temp file + rename.
7. Record the written file hashes so the watcher skips its own event for those files, invalidate the cache, publish SSE `reload`.

**Formatting (accepted by the author):** a saved file is rewritten in canonical export layout. Comments in that file are lost, and flow-style `{...}` lines become block style on first save. Files the builder does not touch are left alone.

Hand edits keep working exactly as today: the watcher imports any change it did not make itself.

### 6.5 Builder API (Go, `internal/builder`)

All under `/api/w/builder/builder/`, all require a `builder` workspace session with `Builder`. Mutations require the existing CSRF protection.

| Method + path | Purpose |
|---|---|
| `GET app` | App summary: id, alias, name, target workspace, page list (no, alias, title, mode), LOVs, nav, file hashes |
| `GET page/{no}` | Full page as JSON (`meta.Page`, including SQL; builder users are trusted developers) + file hash |
| `PUT page/{no}` | Save whole page (body: page JSON + base hash) → §6.4 |
| `POST page` | Create page from wizard input (§6.8) |
| `DELETE page/{no}` | Delete page file (base hash required); refused with the reference list (below) unless the request confirms |
| `GET page/{no}/references` | Every place in the app that points at this page: other pages' `parent_page`, links, button targets, `clear_state`, nav entries, and SQL text containing `:P<no>_` |
| `PUT app/lovs`, `PUT app/nav` | Save LOVs / nav entries into `app.yaml` (base hash) |
| `GET file?path=` / `PUT file` | Raw YAML read/save for escape hatch; same import-before-write rule |
| `GET schema/tables` | Tables and views in the target workspace schema |
| `GET schema/columns?table=` | Columns with type, nullability, primary key, FK target |
| `POST sql/validate` | Body: SQL text + kind (`query`, `plsql`, `expression`) → OK + column names/types, bind names; or the Postgres error with position |

Schema and SQL calls run **as the target workspace role** via `wstx`, read-only, rolled back: they can see only the target workspace. SQL validation uses `sqlbind.Prepare`; it never executes the statement.

The API is pure Go over `yamlio` and `meta`; the UI depends only on these JSON shapes.

**References are never rewritten (decided by the author).** Renumbering or deleting a page changes only that page's own file. Before either, the UI shows the reference list and asks for confirmation; delete is refused without it. Renumbering keeps item names as they are (`P4_*` stays `P4_*` on page 5). Fixing references is left to the developer.

### 6.6 Builder app pages (YAML, embedded)

| Page | Content |
|---|---|
| 1 Home | `builder_page_list` region: pages of the target app, create/delete/open; links to LOVs and nav |
| 2 Page Designer | `builder_page_designer` region (full screen) |
| 3 LOVs | `builder_lov_editor` region |
| 4 Navigation | `builder_nav_editor` region |
| 5 Create page (modal) | `builder_create_page` wizard region |
| 6 YAML (modal) | `builder_yaml_editor` region |

Builder-only region types (`builder_*`) are guarded twice: the importer rejects any `builder_*` region outside the `builder` workspace, and the web registry registers them only in the builder bundle path, which is code-split and loaded only for the builder workspace.

### 6.7 Page Designer

```
┌ Tree ────────────┐┌ Layout canvas ───────────────────────┐┌ Properties ────────┐
│ P4 Order         ││ ┌ order (form) ───────────── 12 ──┐ ││ Item: P4_KARAT     │
│ ▾ Regions        ││ │ P4_CUSTOMER 6 │ P4_TYPE 6       │ ││ Type     radio   ▾ │
│   ▾ order (form) ││ │ P4_ORDER_DATE 6│ P4_DELIVERY 6  │ ││ Label    Gold karat│
│      P4_CUSTOMER ││ │ P4_KARAT 6  ◀                   │ ││ LOV      karat   ▾ │
│      P4_KARAT  ◀ ││ └─────────────────────────────────┘ ││ Col span 6         │
│ ▸ Buttons        ││                                      ││ Source   column  ▾ │
│ ▸ Processes, DAs ││ Palette: Region·Text·Number·Date·…   ││ Column   gold_karat│
└──────────────────┘└──────────────────────────────────────┘└────────────────────┘
 [Save Ctrl+S] [Undo] [Redo] [YAML] [Preview ▸]   ── preview pane (iframe) toggles at right/bottom
```

- **Tree:** every component of the page, grouped (regions with nested items/child regions, buttons, processes by point, validations, computations, DAs). Select = show in properties. Drag within tree to reorder.
- **Canvas:** schematic, not the real render. Regions as boxes on a 12-column grid, items inside their region laid out by the same row rules as the runtime (§6.9), showing name and span. Drag from palette to create; drag to move between regions or reorder. Region and item width and item "new row" are set in the property panel (col span 1–12, new row yes/no). Non-visual components (processes, validations, DAs) live only in the tree.
- **Properties:** form built from a **property schema per component type** (TypeScript, `web/src/builder/props/`): common fields (static id/name, label, seq, condition, auth_key) + type-specific `settings` fields, with pickers where the value is a table, column, LOV, item, page or permission key. SQL fields open the SQL editor. Unknown settings keys are preserved untouched.
- **Editing model:** the page JSON is held client-side; edits are local, with undo/redo. **Save** sends the whole page (§6.4). Unsaved changes warn on leave.
- **Errors:** save/import errors show in a panel and point at the component where the message names one.
- **Preview:** iframe of `/w/<target ws>/app/<app>/page/<n>` in a resizable pane. It reloads on the SSE `reload` the save produces. The developer logs into the target app inside the iframe once (with any app user); §6.3 keeps that login separate from the builder's. Modal pages preview as standalone pages.

Drag and drop uses a maintained React library (e.g. dnd-kit); SQL editor uses CodeMirror 6 with SQL mode. Both are builder-bundle only.

### 6.8 Create-page wizard

Inputs: page number (next free suggested), alias, title, mode (normal/modal), and template:

- **Blank.**
- **Report / grid on table:** choose table → region with `source_type: table`, region columns from table columns.
- **Form on table:** choose table → form region, one item per column (type chosen from column type, FK columns → `popup_lov` with an LOV created on request), hidden PK item, `form_fetch` + `form_dml` + CREATE/SAVE buttons with conditions, `close_dialog` when modal. Mirrors `p00004-order-form.yaml`.
- **List + modal form:** both of the above, the list linking each row and a Create button to the modal, and a `dialog_closed` DA refreshing the list.

Generated output is ordinary page YAML that the developer then refines in the designer. Generation logic lives in Go (`internal/builder/wizard.go`) so it is testable without a browser.

### 6.9 Engine change: item width and new row (decided by the author)

Items get two new fields, in `meta.Item`, `apx.item` (migration), YAML import/export and the client page JSON:

- `col_span` — 1 to 12; 0 or absent = default.
- `new_row` — boolean; true starts the item on a new row.

Rendering (my call on the rules): items of a region always sit in a 12-column grid. An item's width is its `col_span`, or if unset `12 / settings.columns` (so `columns: 2` gives 6, as today, and existing pages render unchanged). An item goes on the current row if `new_row` is false and it fits; otherwise it starts a new row. On small screens every item is full width, as today. `validate` rejects `col_span` outside 0–12.

Checked at the final review: for `columns` 1, 2, 3, 4, 6 and 12 items have the same widths and the same 16px (Mantine `md`) gaps between columns and between rows as the phase-1 `SimpleGrid` (both give a span of `12 / columns` the width `(W + 16) / columns - 16`; `e2e/demo.spec.ts` "form item rows keep the same gap as the columns" measures the two-column order form). Each row is its own 12-column grid, so the rows sit in a `Stack` with gap `md`; without it the grids' negative margins collapsed and the row gap was 8px. Column counts that do not divide 12 (5, 7–11) now differ: the default width is `floor(12 / columns)`, so a full row leaves the right edge empty (for example `columns: 5` gives five items of span 2, filling 10 of 12), where the old grid stretched them across the whole width. Set `col_span` on the items to fill the row.

The designer's property panel offers col span 1–12 and a "New row" switch; the canvas uses the same row rules so it matches the preview.

### 6.10 Testing

- Go: builder API tests over a temp app directory + test DB (save round-trip, conflict 409, import failure writes nothing, watcher skips own writes, rename on alias change, schema/SQL calls see only the target workspace, routes refuse non-builder sessions and missing `Builder` key, `builder_*` rejected outside builder workspace, routes absent under `apx serve`). Wizard output imports cleanly and matches golden YAML.
- Cookies: two workspace sessions coexist.
- Item layout: existing demo pages render as before; `col_span`/`new_row` round-trip through import/export; row-wrapping rules (Vitest on the layout function shared by renderer and canvas).
- References: `references` finds each reference kind; delete without confirmation is refused; renumber touches only one file.
- Web (Vitest): property schemas cover every registered type; designer reducer (move, resize, reorder, undo); save conflict handling.
- E2E (Playwright, against `apx dev` on the test DB): log into builder, run list + modal form wizard on a demo table, add an item by drag, save, see it in the preview; and the exit-criterion script (CRUD module with lookup) as a smoke test.

## 7. Left to the builder (implementer)

- Exact JSON shapes of the builder API beyond the table in §6.5.
- Library choices within the stated kinds (drag-drop, code editor).
- Canvas visuals and keyboard shortcuts beyond Save/Undo/Redo.
- How property schemas are organized in files; how column types map to item types in the wizard (sensible defaults).
- Task breakdown and order.
