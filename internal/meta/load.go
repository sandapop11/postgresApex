package meta

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Querier is satisfied by *pgxpool.Pool, *pgx.Conn and pgx.Tx.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func queryAll[T any](ctx context.Context, q Querier, sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[T])
}

// AppSummary is an app as listed for a workspace (no components).
type AppSummary struct {
	ID       int    `json:"id" db:"id"`
	Name     string `json:"name" db:"name"`
	HomePage int    `json:"home_page" db:"home_page"`
	AuthKey  string `json:"-" db:"auth_key"`
}

// ListApps returns the apps of the named workspace, by id.
func ListApps(ctx context.Context, q Querier, workspace string) ([]AppSummary, error) {
	return queryAll[AppSummary](ctx, q, `
		select a.id, a.name, a.home_page, a.auth_key
		from apx.app a join apx.workspace w on w.id = a.workspace_id
		where w.name = $1 order by a.id`, workspace)
}

// LoadApp reads app appID of the named workspace with all its components.
// Component slices are sorted by seq (then key). Returns ErrNotFound if the
// app does not exist in that workspace.
func LoadApp(ctx context.Context, q Querier, workspace string, appID int) (*App, error) {
	type appRow struct {
		ID       int      `db:"id"`
		Alias    string   `db:"alias"`
		Name     string   `db:"name"`
		Version  string   `db:"version"`
		HomePage int      `db:"home_page"`
		AuthKey  string   `db:"auth_key"`
		CSS      string   `db:"css"`
		JS       string   `db:"js"`
		CSSFiles []string `db:"css_files"`
		JSFiles  []string `db:"js_files"`
		Theme    Theme    `db:"theme"`
	}
	apps, err := queryAll[appRow](ctx, q, `
		select a.id, a.alias, a.name, a.version, a.home_page, a.auth_key, a.css, a.js, a.css_files, a.js_files, a.theme
		from apx.app a join apx.workspace w on w.id = a.workspace_id
		where w.name = $1 and a.id = $2`, workspace, appID)
	if err != nil {
		return nil, err
	}
	if len(apps) == 0 {
		return nil, ErrNotFound
	}
	ar := apps[0]
	app := &App{
		ID: ar.ID, Workspace: workspace, Alias: ar.Alias, Name: ar.Name, Version: ar.Version,
		HomePage: ar.HomePage, AuthKey: ar.AuthKey, CSS: ar.CSS, JS: ar.JS,
		CSSFiles: nilIfEmpty(ar.CSSFiles), JSFiles: nilIfEmpty(ar.JSFiles), Theme: ar.Theme,
		Pages: map[int]*Page{}, LOVs: map[string]*LOV{}, PrintTemplates: map[string]*PrintTemplate{},
	}

	type pageRow struct {
		No         int      `db:"page_no"`
		Alias      string   `db:"alias"`
		Title      string   `db:"title"`
		Mode       string   `db:"mode"`
		ParentPage int      `db:"parent_page"`
		AuthKey    string   `db:"auth_key"`
		JS         string   `db:"js"`
		CSS        string   `db:"css"`
		CSSFiles   []string `db:"css_files"`
		JSFiles    []string `db:"js_files"`
		JSOnload   string   `db:"js_onload"`
	}
	pages, err := queryAll[pageRow](ctx, q, `
		select page_no, alias, title, mode, parent_page, auth_key, js, css, css_files, js_files, js_onload
		from apx.page where app_id = $1`, appID)
	if err != nil {
		return nil, err
	}
	for _, p := range pages {
		app.Pages[p.No] = &Page{No: p.No, Alias: p.Alias, Title: p.Title, Mode: p.Mode,
			ParentPage: p.ParentPage, AuthKey: p.AuthKey, JS: p.JS, CSS: p.CSS,
			CSSFiles: nilIfEmpty(p.CSSFiles), JSFiles: nilIfEmpty(p.JSFiles), JSOnload: p.JSOnload}
	}
	page := func(no int) *Page {
		if p := app.Pages[no]; p != nil {
			return p
		}
		p := &Page{No: no}
		app.Pages[no] = p
		return p
	}

	type regionRow struct {
		PageNo int `db:"page_no"`
		Region
	}
	regions, err := queryAll[regionRow](ctx, q, `
		select page_no, static_id, seq, type, title, parent_static_id, col_span, source_type, source,
		       settings, condition, auth_key
		from apx.region where app_id = $1 order by page_no, seq, static_id`, appID)
	if err != nil {
		return nil, err
	}
	for _, r := range regions {
		p := page(r.PageNo)
		p.Regions = append(p.Regions, r.Region)
	}

	type columnRow struct {
		PageNo         int    `db:"page_no"`
		RegionStaticID string `db:"region_static_id"`
		RegionColumn
	}
	cols, err := queryAll[columnRow](ctx, q, `
		select page_no, region_static_id, name, seq, heading, format, hidden, link, html_expr, escape, auth_key
		from apx.region_column where app_id = $1 order by page_no, region_static_id, seq, name`, appID)
	if err != nil {
		return nil, err
	}
	for _, c := range cols {
		p := page(c.PageNo)
		for i := range p.Regions {
			if p.Regions[i].StaticID == c.RegionStaticID {
				p.Regions[i].Columns = append(p.Regions[i].Columns, c.RegionColumn)
			}
		}
	}

	type itemRow struct {
		PageNo int `db:"page_no"`
		Item
	}
	items, err := queryAll[itemRow](ctx, q, `
		select page_no, name, seq, region_static_id, type, label, source_type, source, default_value,
		       lov_name, required, format, settings, condition, auth_key, col_span, new_row, position
		from apx.item where app_id = $1 order by page_no, seq, name`, appID)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		p := page(it.PageNo)
		p.Items = append(p.Items, it.Item)
	}

	type buttonRow struct {
		PageNo int `db:"page_no"`
		Button
	}
	buttons, err := queryAll[buttonRow](ctx, q, `
		select page_no, static_id, seq, region_static_id, label, action, target, hot, condition, auth_key, position
		from apx.button where app_id = $1 order by page_no, seq, static_id`, appID)
	if err != nil {
		return nil, err
	}
	for _, b := range buttons {
		p := page(b.PageNo)
		p.Buttons = append(p.Buttons, b.Button)
	}

	type processRow struct {
		PageNo int `db:"page_no"`
		Process
	}
	procs, err := queryAll[processRow](ctx, q, `
		select page_no, static_id, seq, point, type, settings, condition, success_message, error_message
		from apx.process where app_id = $1 order by page_no, seq, static_id`, appID)
	if err != nil {
		return nil, err
	}
	for _, pr := range procs {
		p := page(pr.PageNo)
		p.Processes = append(p.Processes, pr.Process)
	}

	type validationRow struct {
		PageNo int `db:"page_no"`
		Validation
	}
	vals, err := queryAll[validationRow](ctx, q, `
		select page_no, static_id, seq, item_name, type, expression, message, condition
		from apx.validation where app_id = $1 order by page_no, seq, static_id`, appID)
	if err != nil {
		return nil, err
	}
	for _, v := range vals {
		p := page(v.PageNo)
		p.Validations = append(p.Validations, v.Validation)
	}

	type computationRow struct {
		PageNo int `db:"page_no"`
		Computation
	}
	comps, err := queryAll[computationRow](ctx, q, `
		select page_no, static_id, seq, item_name, point, type, expression, condition
		from apx.computation where app_id = $1 order by page_no, seq, static_id`, appID)
	if err != nil {
		return nil, err
	}
	for _, c := range comps {
		p := page(c.PageNo)
		p.Computations = append(p.Computations, c.Computation)
	}

	type daRow struct {
		PageNo int `db:"page_no"`
		DynamicAction
	}
	das, err := queryAll[daRow](ctx, q, `
		select page_no, static_id, seq, event, selector, client_condition, auth_key
		from apx.dynamic_action where app_id = $1 order by page_no, seq, static_id`, appID)
	if err != nil {
		return nil, err
	}
	for _, d := range das {
		p := page(d.PageNo)
		p.DynamicActions = append(p.DynamicActions, d.DynamicAction)
	}

	type daActionRow struct {
		PageNo     int    `db:"page_no"`
		DAStaticID string `db:"da_static_id"`
		DAAction
	}
	actions, err := queryAll[daActionRow](ctx, q, `
		select page_no, da_static_id, seq, branch, action, settings
		from apx.da_action where app_id = $1 order by page_no, da_static_id, seq`, appID)
	if err != nil {
		return nil, err
	}
	for _, a := range actions {
		p := page(a.PageNo)
		for i := range p.DynamicActions {
			if p.DynamicActions[i].StaticID == a.DAStaticID {
				p.DynamicActions[i].Actions = append(p.DynamicActions[i].Actions, a.DAAction)
			}
		}
	}

	lovs, err := queryAll[LOV](ctx, q, `
		select name, type, static_values, sql from apx.lov where app_id = $1 order by name`, appID)
	if err != nil {
		return nil, err
	}
	for i := range lovs {
		app.LOVs[lovs[i].Name] = &lovs[i]
	}

	if app.Nav, err = queryAll[NavEntry](ctx, q, `
		select static_id, parent_static_id, seq, label, icon, target, auth_key
		from apx.nav_entry where app_id = $1 order by seq, static_id`, appID); err != nil {
		return nil, err
	}

	rows, err := q.Query(ctx, `select name from apx.app_item where app_id = $1 order by name`, appID)
	if err != nil {
		return nil, err
	}
	if app.AppItems, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, err
	}

	tmpls, err := queryAll[PrintTemplate](ctx, q, `
		select name, data_sql, template_html, page_size, auth_key from apx.print_template where app_id = $1`, appID)
	if err != nil {
		return nil, err
	}
	for i := range tmpls {
		app.PrintTemplates[tmpls[i].Name] = &tmpls[i]
	}
	return app, nil
}

// nilIfEmpty maps the database's '[]' to nil so loaded metadata equals
// parsed YAML that omitted the list.
func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}
