# Theme builder — design

Status: author's calls (user said "drive yourself"), 2026-12-14.

## Intent

App builders change how an app looks to its users from one builder screen: colors,
navigation menu style and position, the application name and logo in the header,
and a footer — without writing CSS. Inline/app CSS (static-files feature) stays the
escape hatch for anything the theme does not cover.

## Today

- Header shows hard-coded "APX"; app `name` is never shown.
- Navigation is always a 240px left sidebar; `nav[].icon` is stored but never rendered.
- No footer. Every app uses Mantine's default theme; one root `MantineProvider`.
- The builder is itself an APX app (999999) and must keep its default look.

## Goals / non-goals

- Goals: per-app theme in `app.yaml`; builder "Theme" page with live preview;
  runtime shell honours it; application name editable there.
- Non-goals: workspace-wide themes, theme presets gallery, login-page branding
  (login is workspace-level; comes with sign-in options), per-page themes,
  dark-mode toggle for end users.
- Anti-goal: theme changes break the builder's own look, or need a page reload in dev.

## Approaches considered

1. **Theme block in app.yaml → Mantine theme + shell props (chosen).** Structured,
   validated, versioned with the app, editable as YAML or in the builder.
2. Generate a CSS file into static files. Reuses existing plumbing, but colors
   would not reach Mantine components (buttons, links use theme variables) and the
   builder could not edit it structurally.
3. Free-form "theme roller" over all Mantine CSS variables. Powerful, but large UI
   and easy to produce unreadable apps; CSS already covers that need.

## Model (`app.yaml`)

```yaml
name: Demo app            # already exists; shown in header and browser tab
theme:
  primary_color: "#0b7285"   # hex (#rgb/#rrggbb) or a Mantine color name (blue, teal, …)
  color_scheme: light        # light | dark | auto        (default light)
  radius: sm                 # xs | sm | md | lg | xl     (default sm)
  font_family: "Inter, sans-serif"
  header:
    logo: "#APP_FILES#img/logo.png"   # file token or https:// URL
    hide_name: false
    background: "#0b7285"
    color: "#ffffff"
  nav:
    layout: side             # side | top | none           (default side)
    width: 240               # side only, 160–400
    background: "#f1f3f5"
    color: ""
    show_icons: true
  footer:
    text: "© {year} Acme Ltd"  # empty = no footer; {year} = current year
    background: ""
    color: ""
```

All fields optional; an absent/empty theme renders exactly as today, except the
header shows the app name instead of "APX".

Stored as `apx.app.theme jsonb not null default '{}'` (migration 0008).
Validation on import (yamlio): enums, hex-or-name colors, width range, logo via
`staticfile.ParseRef` grammar (a logo is not part of the import reference check:
a missing logo shows a broken image, it does not fail import).

## Runtime

- `GET /api/w/{ws}/app/{app}/theme` → `{name, theme}` with the logo resolved to a URL.
  Same session/auth rules as `/assets`. Dev reload invalidates `['theme', ws, app]`.
- Root `ThemeHost` owns the `MantineProvider`; `AppShell` pushes the app's theme
  (primary palette generated from a hex, radius, font, forced color scheme) and
  restores the default on unmount — so the builder and login keep the default.
- Shell: header background/color, logo + name; nav `side` (sidebar, width, colors),
  `top` (horizontal menu in the header, children as dropdowns), `none` (no menu);
  footer bar when text is set. `document.title` = app name.
- Nav icons: an icon containing `/` or starting with `#` or `http` is an image
  (tokens resolved); anything else is a CSS class on an `<i>` (e.g. Font Awesome
  loaded through app CSS files).

## Builder

- New page "Theme" (p00009, nav seq 60) with region `builder_theme`:
  form (Application name, colors with pickers, scheme, radius, font, header,
  menu, footer) on the left, live mock preview of header/menu/body/footer on the right.
- `PUT app/theme {name, theme, base_hash}` via the existing `saveApp` (409 on stale).
- `GET app` returns `theme`.
