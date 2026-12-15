// Package yamlio converts apps between YAML files (git-friendly authoring
// format) and the apx metadata tables.
//
// Layout: dir/app.yaml holds the App (without pages); each page lives in
// dir/pages/p%05d-<alias>.yaml.
package yamlio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"apx/internal/meta"
	"apx/internal/staticfile"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"gopkg.in/yaml.v3"
)

// aliasRE is what a page alias may contain: it becomes part of an export
// file name (p00001-<alias>.yaml), so no path separators or dots.
var aliasRE = regexp.MustCompile(`^[A-Za-z0-9_-]{0,64}$`)

// builtinItems are session values every page can read; a page item with one
// of these names would shadow them.
var builtinItems = map[string]bool{"APP_USER": true, "APP_ID": true, "APP_PAGE_ID": true, "APP_SESSION": true}

// Validate rejects metadata the runtime or exporter cannot use safely.
func Validate(app *meta.App) error {
	for _, n := range app.AppItems {
		if builtinItems[strings.ToUpper(n)] {
			return fmt.Errorf("app item %s: name is reserved", n)
		}
	}
	if err := validateFileList("app.yaml", "css_files", app.CSSFiles); err != nil {
		return err
	}
	if err := validateFileList("app.yaml", "js_files", app.JSFiles); err != nil {
		return err
	}
	if err := validateTheme(app.Theme); err != nil {
		return fmt.Errorf("app.yaml: theme: %w", err)
	}
	for _, no := range sortedPageNos(app.Pages) {
		p := app.Pages[no]
		pg := fmt.Sprintf("page %d", p.No)
		if err := validateFileList(pg, "css_files", p.CSSFiles); err != nil {
			return err
		}
		if err := validateFileList(pg, "js_files", p.JSFiles); err != nil {
			return err
		}
		if !aliasRE.MatchString(p.Alias) {
			return fmt.Errorf("page %d: alias %q must match %s", p.No, p.Alias, aliasRE)
		}
		for _, it := range p.Items {
			if builtinItems[strings.ToUpper(it.Name)] {
				return fmt.Errorf("page %d: item %s: name is reserved", p.No, it.Name)
			}
			if it.ColSpan < 0 || it.ColSpan > 12 {
				return fmt.Errorf("page %d: item %s: col_span must be 0-12", p.No, it.Name)
			}
			if !meta.ValidPosition(it.Position) {
				return fmt.Errorf("page %d: item %s: position %q must be empty or one of %s", p.No, it.Name, it.Position, strings.Join(meta.SlotPositions, ", "))
			}
		}
		for _, bt := range p.Buttons {
			if !meta.ValidPosition(bt.Position) {
				return fmt.Errorf("page %d: button %s: position %q must be empty or one of %s", p.No, bt.StaticID, bt.Position, strings.Join(meta.SlotPositions, ", "))
			}
		}
	}
	return nil
}

func validateFileList(where, key string, entries []string) error {
	for i, e := range entries {
		if _, err := staticfile.ParseRef(e); err != nil {
			return fmt.Errorf("%s: %s[%d]: %w", where, key, i, err)
		}
	}
	return nil
}

func or[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}

// seq assigns 10, 20, … to entries that left seq at 0 (authors usually omit it).
func seq(i, s int) int {
	if s == 0 {
		return (i + 1) * 10
	}
	return s
}

func settings(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// Normalize applies the defaults the database applies to a parsed app.
func Normalize(app *meta.App) {
	if app.LOVs == nil {
		app.LOVs = map[string]*meta.LOV{}
	}
	for name, l := range app.LOVs {
		l.Name = name
		if l.StaticValues == nil {
			l.StaticValues = []meta.LOVRow{}
		}
	}
	if app.PrintTemplates == nil {
		app.PrintTemplates = map[string]*meta.PrintTemplate{}
	}
	for name, pt := range app.PrintTemplates {
		pt.Name = name
		pt.PageSize = or(pt.PageSize, "A4")
	}
	app.HomePage = or(app.HomePage, 1)
	for i := range app.Nav {
		app.Nav[i].Seq = seq(i, app.Nav[i].Seq)
	}
	for i, n := range app.AppItems {
		app.AppItems[i] = strings.ToUpper(n)
	}
	sort.Strings(app.AppItems)

	for _, p := range app.Pages {
		p.Mode = or(p.Mode, "normal")
		for i := range p.Regions {
			r := &p.Regions[i]
			r.Seq = seq(i, r.Seq)
			r.ColSpan = or(r.ColSpan, 12)
			r.SourceType = or(r.SourceType, "none")
			r.Settings = settings(r.Settings)
			for j := range r.Columns {
				r.Columns[j].Seq = seq(j, r.Columns[j].Seq)
			}
		}
		for i := range p.Items {
			it := &p.Items[i]
			it.Name = strings.ToUpper(it.Name)
			it.Seq = seq(i, it.Seq)
			it.SourceType = or(it.SourceType, "none")
			it.Settings = settings(it.Settings)
		}
		for i := range p.Buttons {
			p.Buttons[i].Seq = seq(i, p.Buttons[i].Seq)
			p.Buttons[i].Action = or(p.Buttons[i].Action, "submit")
		}
		for i := range p.Processes {
			p.Processes[i].Seq = seq(i, p.Processes[i].Seq)
			p.Processes[i].Settings = settings(p.Processes[i].Settings)
		}
		for i := range p.Validations {
			p.Validations[i].Seq = seq(i, p.Validations[i].Seq)
			p.Validations[i].ItemName = strings.ToUpper(p.Validations[i].ItemName)
		}
		for i := range p.Computations {
			p.Computations[i].Seq = seq(i, p.Computations[i].Seq)
			p.Computations[i].ItemName = strings.ToUpper(p.Computations[i].ItemName)
		}
		for i := range p.DynamicActions {
			da := &p.DynamicActions[i]
			da.Seq = seq(i, da.Seq)
			for j := range da.Actions {
				da.Actions[j].Seq = seq(j, da.Actions[j].Seq)
				da.Actions[j].Branch = or(da.Actions[j].Branch, "true")
				da.Actions[j].Settings = settings(da.Actions[j].Settings)
			}
		}
		sortPage(p)
	}
}

func sortPage(p *meta.Page) {
	sort.SliceStable(p.Regions, func(i, j int) bool { return p.Regions[i].Seq < p.Regions[j].Seq })
	sort.SliceStable(p.Items, func(i, j int) bool { return p.Items[i].Seq < p.Items[j].Seq })
	sort.SliceStable(p.Buttons, func(i, j int) bool { return p.Buttons[i].Seq < p.Buttons[j].Seq })
	sort.SliceStable(p.Processes, func(i, j int) bool { return p.Processes[i].Seq < p.Processes[j].Seq })
	sort.SliceStable(p.Validations, func(i, j int) bool { return p.Validations[i].Seq < p.Validations[j].Seq })
	sort.SliceStable(p.Computations, func(i, j int) bool { return p.Computations[i].Seq < p.Computations[j].Seq })
	sort.SliceStable(p.DynamicActions, func(i, j int) bool { return p.DynamicActions[i].Seq < p.DynamicActions[j].Seq })
}

// Builder constants: the visual builder is an app in its own workspace; no
// other workspace may use its app id or its region types.
const (
	BuilderWorkspace = "builder"
	BuilderAppID     = 999999
)

// ImportDir replaces the whole app found in dir inside one transaction and
// returns its id. See ImportApp.
func ImportDir(ctx context.Context, admin *pgxpool.Pool, workspace, dir string) (int, error) {
	app, err := ReadDir(dir)
	if err != nil {
		return 0, err
	}
	files, err := staticfile.ReadDir(os.DirFS(dir), "static")
	if err != nil {
		return 0, fmt.Errorf("static: %w", err)
	}
	if err := ImportAppFiles(ctx, admin, workspace, app, files); err != nil {
		return 0, err
	}
	return app.ID, nil
}

// ImportApp replaces the whole app inside one transaction. The app row itself
// is upserted (not deleted) so rows that hang off it, such as customizations,
// survive a re-import. admin must be able to write apx tables.
// It normalizes app in place (Normalize) before validating it.
//
// The app's static files are left untouched; token entries in css_files /
// js_files must name files that already exist.
func ImportApp(ctx context.Context, admin *pgxpool.Pool, workspace string, app *meta.App) error {
	return importApp(ctx, admin, workspace, app, nil, false)
}

// ImportAppFiles is ImportApp plus replacing the app's static files with
// files, all in the same transaction.
func ImportAppFiles(ctx context.Context, admin *pgxpool.Pool, workspace string, app *meta.App, files []staticfile.File) error {
	return importApp(ctx, admin, workspace, app, files, true)
}

func importApp(ctx context.Context, admin *pgxpool.Pool, workspace string, app *meta.App, files []staticfile.File, replaceFiles bool) error {
	Normalize(app)
	if err := Validate(app); err != nil {
		return err
	}
	if app.ID == 0 {
		return errors.New("app.yaml: id is required")
	}
	if workspace != BuilderWorkspace {
		if app.ID == BuilderAppID {
			return fmt.Errorf("app id %d is reserved", BuilderAppID)
		}
		for _, no := range sortedPageNos(app.Pages) {
			for _, r := range app.Pages[no].Regions {
				if strings.HasPrefix(r.Type, "builder_") {
					return fmt.Errorf("page %d: region %s: type %s: types starting with builder_ are reserved", no, r.StaticID, r.Type)
				}
			}
		}
	}
	return pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		var wsID int64
		if err := tx.QueryRow(ctx, "select id from apx.workspace where name = $1", workspace).Scan(&wsID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("workspace %q does not exist", workspace)
			}
			return err
		}
		var owner int64
		err := tx.QueryRow(ctx, "select workspace_id from apx.app where id = $1", app.ID).Scan(&owner)
		switch {
		case err == nil && owner != wsID:
			return fmt.Errorf("app %d belongs to another workspace", app.ID)
		case err != nil && !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		if err := writeApp(ctx, tx, wsID, app); err != nil {
			return err
		}
		if replaceFiles {
			if err := staticfile.Replace(ctx, tx, wsID, app.ID, files); err != nil {
				return err
			}
		}
		return checkFileRefs(ctx, tx, wsID, app)
	})
}

// checkFileRefs verifies that every #APP_FILES# / #WORKSPACE_FILES# entry of
// css_files / js_files names an existing file of its scope.
func checkFileRefs(ctx context.Context, tx pgx.Tx, wsID int64, app *meta.App) error {
	var scopes [2]map[string]bool // app, workspace; loaded on first use
	check := func(where, key string, entries []string) error {
		for i, e := range entries {
			r, err := staticfile.ParseRef(e)
			if err != nil || r.Scope == "external" {
				continue
			}
			idx, id, label := 0, app.ID, "app"
			if r.Scope == "workspace" {
				idx, id, label = 1, 0, "workspace"
			}
			if scopes[idx] == nil {
				metas, err := staticfile.Metas(ctx, tx, wsID, id)
				if err != nil {
					return err
				}
				scopes[idx] = make(map[string]bool, len(metas))
				for _, m := range metas {
					scopes[idx][m.Path] = true
				}
			}
			if !scopes[idx][r.Path] {
				return fmt.Errorf("%s: %s[%d]: %s: no such %s file", where, key, i, e, label)
			}
		}
		return nil
	}
	if err := check("app.yaml", "css_files", app.CSSFiles); err != nil {
		return err
	}
	if err := check("app.yaml", "js_files", app.JSFiles); err != nil {
		return err
	}
	for _, no := range sortedPageNos(app.Pages) {
		p := app.Pages[no]
		where := fmt.Sprintf("page %d", p.No)
		if err := check(where, "css_files", p.CSSFiles); err != nil {
			return err
		}
		if err := check(where, "js_files", p.JSFiles); err != nil {
			return err
		}
	}
	return nil
}

// strList is never nil, so it is stored as a JSON array, not null.
func strList(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func writeApp(ctx context.Context, tx pgx.Tx, wsID int64, app *meta.App) error {
	b := &batch{ctx: ctx, tx: tx}
	b.exec(`insert into apx.app(id, workspace_id, alias, name, version, home_page, auth_key, css, js, css_files, js_files, theme)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		on conflict (id) do update set alias = excluded.alias, name = excluded.name, version = excluded.version,
			home_page = excluded.home_page, auth_key = excluded.auth_key, css = excluded.css, js = excluded.js,
			css_files = excluded.css_files, js_files = excluded.js_files, theme = excluded.theme`,
		app.ID, wsID, app.Alias, app.Name, app.Version, app.HomePage, app.AuthKey, app.CSS, app.JS,
		strList(app.CSSFiles), strList(app.JSFiles), app.Theme)
	for _, t := range []string{"page", "lov", "nav_entry", "app_item", "print_template"} {
		b.exec("delete from apx."+t+" where app_id = $1", app.ID)
	}

	for _, name := range sortedKeys(app.LOVs) {
		l := app.LOVs[name]
		b.exec(`insert into apx.lov(app_id, name, type, static_values, sql) values ($1, $2, $3, $4, $5)`,
			app.ID, name, l.Type, l.StaticValues, l.SQL)
	}
	for _, n := range app.Nav {
		b.exec(`insert into apx.nav_entry(app_id, static_id, parent_static_id, seq, label, icon, target, auth_key)
			values ($1, $2, $3, $4, $5, $6, $7, $8)`,
			app.ID, n.StaticID, n.ParentStaticID, n.Seq, n.Label, n.Icon, n.Target, n.AuthKey)
	}
	for _, it := range app.AppItems {
		b.exec(`insert into apx.app_item(app_id, name) values ($1, $2)`, app.ID, it)
	}
	for _, name := range sortedKeys(app.PrintTemplates) {
		pt := app.PrintTemplates[name]
		b.exec(`insert into apx.print_template(app_id, name, data_sql, template_html, page_size, auth_key)
			values ($1, $2, $3, $4, $5, $6)`, app.ID, name, pt.DataSQL, pt.TemplateHTML, pt.PageSize, pt.AuthKey)
	}

	for _, no := range sortedPageNos(app.Pages) {
		p := app.Pages[no]
		b.exec(`insert into apx.page(app_id, page_no, alias, title, mode, parent_page, auth_key, js, css,
				css_files, js_files, js_onload)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
			app.ID, p.No, p.Alias, p.Title, p.Mode, p.ParentPage, p.AuthKey, p.JS, p.CSS,
			strList(p.CSSFiles), strList(p.JSFiles), p.JSOnload)
		for _, r := range p.Regions {
			b.exec(`insert into apx.region(app_id, page_no, static_id, seq, type, title, parent_static_id, col_span,
					source_type, source, settings, condition, auth_key)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
				app.ID, p.No, r.StaticID, r.Seq, r.Type, r.Title, r.ParentStaticID, r.ColSpan,
				r.SourceType, r.Source, r.Settings, r.Condition, r.AuthKey)
			for _, c := range r.Columns {
				b.exec(`insert into apx.region_column(app_id, page_no, region_static_id, name, seq, heading, format,
						hidden, link, html_expr, escape, auth_key)
					values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
					app.ID, p.No, r.StaticID, c.Name, c.Seq, c.Heading, c.Format, c.Hidden, c.Link,
					c.HTMLExpr, c.Escape, c.AuthKey)
			}
		}
		for _, it := range p.Items {
			b.exec(`insert into apx.item(app_id, page_no, name, seq, region_static_id, type, label, source_type, source,
					default_value, lov_name, required, format, settings, condition, auth_key, col_span, new_row, position)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)`,
				app.ID, p.No, it.Name, it.Seq, it.RegionStaticID, it.Type, it.Label, it.SourceType, it.Source,
				it.DefaultValue, it.LOVName, it.Required, it.Format, it.Settings, it.Condition, it.AuthKey, it.ColSpan, it.NewRow,
				it.Position)
		}
		for _, bt := range p.Buttons {
			b.exec(`insert into apx.button(app_id, page_no, static_id, seq, region_static_id, label, action, target,
					hot, condition, auth_key, position)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
				app.ID, p.No, bt.StaticID, bt.Seq, bt.RegionStaticID, bt.Label, bt.Action, bt.Target,
				bt.Hot, bt.Condition, bt.AuthKey, bt.Position)
		}
		for _, pr := range p.Processes {
			b.exec(`insert into apx.process(app_id, page_no, static_id, seq, point, type, settings, condition,
					success_message, error_message)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
				app.ID, p.No, pr.StaticID, pr.Seq, pr.Point, pr.Type, pr.Settings, pr.Condition,
				pr.SuccessMessage, pr.ErrorMessage)
		}
		for _, v := range p.Validations {
			b.exec(`insert into apx.validation(app_id, page_no, static_id, seq, item_name, type, expression, message, condition)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
				app.ID, p.No, v.StaticID, v.Seq, v.ItemName, v.Type, v.Expression, v.Message, v.Condition)
		}
		for _, c := range p.Computations {
			b.exec(`insert into apx.computation(app_id, page_no, static_id, seq, item_name, point, type, expression, condition)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
				app.ID, p.No, c.StaticID, c.Seq, c.ItemName, c.Point, c.Type, c.Expression, c.Condition)
		}
		for _, da := range p.DynamicActions {
			b.exec(`insert into apx.dynamic_action(app_id, page_no, static_id, seq, event, selector, client_condition, auth_key)
				values ($1, $2, $3, $4, $5, $6, $7, $8)`,
				app.ID, p.No, da.StaticID, da.Seq, da.Event, da.Selector, da.ClientCondition, da.AuthKey)
			for _, a := range da.Actions {
				b.exec(`insert into apx.da_action(app_id, page_no, da_static_id, seq, branch, action, settings)
					values ($1, $2, $3, $4, $5, $6, $7)`,
					app.ID, p.No, da.StaticID, a.Seq, a.Branch, a.Action, a.Settings)
			}
		}
	}
	return b.err
}

// batch runs statements in order and keeps the first error.
type batch struct {
	ctx context.Context
	tx  pgx.Tx
	err error
}

func (b *batch) exec(sql string, args ...any) {
	if b.err != nil {
		return
	}
	if _, err := b.tx.Exec(b.ctx, sql, args...); err != nil {
		b.err = fmt.Errorf("%s: %w", strings.Fields(sql)[2], err)
	}
}

// ExportDir writes app appID to dir in the ReadDir layout. Existing page
// files in dir/pages are replaced.
func ExportDir(ctx context.Context, q meta.Querier, workspace string, appID int, dir string) error {
	app, err := meta.LoadApp(ctx, q, workspace, appID)
	if err != nil {
		return err
	}
	// Validate before touching dir: an alias is part of a file name.
	if err := Validate(app); err != nil {
		return err
	}
	pagesDir := filepath.Join(dir, "pages")
	if err := os.MkdirAll(pagesDir, 0o755); err != nil {
		return err
	}
	old, _ := filepath.Glob(filepath.Join(pagesDir, "p*.yaml"))
	for _, f := range old {
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	if err := writeYAML(filepath.Join(dir, "app.yaml"), app); err != nil {
		return err
	}
	for _, no := range sortedPageNos(app.Pages) {
		p := app.Pages[no]
		if err := writeYAML(filepath.Join(dir, filepath.FromSlash(PageFileName(p))), p); err != nil {
			return err
		}
	}
	files, err := loadAppFiles(ctx, q, workspace, appID)
	if err != nil {
		return err
	}
	return staticfile.WriteDir(filepath.Join(dir, "static"), files)
}

func loadAppFiles(ctx context.Context, q meta.Querier, workspace string, appID int) ([]staticfile.File, error) {
	rows, err := q.Query(ctx, `select w.id from apx.workspace w where w.name = $1`, workspace)
	if err != nil {
		return nil, err
	}
	wsID, err := pgx.CollectOneRow(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	return staticfile.Load(ctx, q, wsID, appID)
}

// PageFileName is the export path of a page, relative to the app dir.
func PageFileName(p *meta.Page) string {
	return fmt.Sprintf("pages/p%05d-%s.yaml", p.No, or(p.Alias, "page"))
}

// EncodePage renders a page as its YAML file content.
func EncodePage(p *meta.Page) ([]byte, error) { return encode(p) }

// EncodeApp renders app.yaml content (the app without its pages).
func EncodeApp(app *meta.App) ([]byte, error) { return encode(app) }

func encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeYAML(path string, v any) error {
	b, err := encode(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortedPageNos(m map[int]*meta.Page) []int {
	nos := make([]int, 0, len(m))
	for no := range m {
		nos = append(nos, no)
	}
	sort.Ints(nos)
	return nos
}
