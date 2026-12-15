package runtime

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"apx/internal/auth"
	"apx/internal/meta"
	"apx/internal/sqlbind"

	"github.com/jackc/pgx/v5"
)

// ClientPage is what the browser receives for a page: layout and values,
// never SQL, and only components the user may see.
type ClientPage struct {
	AppID          int               `json:"app_id"`
	PageNo         int               `json:"page_no"`
	Title          string            `json:"title"`
	Mode           string            `json:"mode"`
	User           string            `json:"user"` // APP_USER, for client templates (&APP_USER.)
	Breadcrumb     []Crumb           `json:"breadcrumb"`
	Regions        []ClientRegion    `json:"regions"`
	Items          []ClientItem      `json:"items"`
	Buttons        []ClientButton    `json:"buttons"`
	DynamicActions []ClientDA        `json:"dynamic_actions"`
	Values         map[string]string `json:"values"`
	JS             string            `json:"js,omitempty"`
	CSS            string            `json:"css,omitempty"`
	CSSFiles       []string          `json:"css_files,omitempty"`
	JSFiles        []string          `json:"js_files,omitempty"`
	JSOnload       string            `json:"js_onload,omitempty"`
	Files          FileBases         `json:"files"`
}

// FileBases are the static-file base URLs (with trailing slash); the
// HTTP layer fills them in.
type FileBases struct {
	App       string `json:"app"`
	Workspace string `json:"workspace"`
}

type Crumb struct {
	PageNo int    `json:"page_no"`
	Title  string `json:"title"`
}

type ClientRegion struct {
	StaticID       string         `json:"static_id"`
	Seq            int            `json:"seq"`
	Type           string         `json:"type"`
	Title          string         `json:"title"`
	ParentStaticID string         `json:"parent_static_id,omitempty"`
	ColSpan        int            `json:"col_span"`
	Settings       map[string]any `json:"settings"`
	Columns        []ClientColumn `json:"columns,omitempty"`
}

type ClientColumn struct {
	Name     string    `json:"name"`
	Seq      int       `json:"seq"`
	Heading  string    `json:"heading"`
	Format   string    `json:"format,omitempty"`
	Hidden   bool      `json:"hidden,omitempty"`
	Link     *meta.Nav `json:"link,omitempty"`
	HTMLExpr string    `json:"html_expr,omitempty"`
	Escape   bool      `json:"escape"`
}

type ClientItem struct {
	Name           string         `json:"name"`
	Seq            int            `json:"seq"`
	RegionStaticID string         `json:"region_static_id,omitempty"`
	Type           string         `json:"type"`
	Label          string         `json:"label"`
	DefaultValue   string         `json:"default_value,omitempty"`
	LOVName        string         `json:"lov_name,omitempty"`
	Required       bool           `json:"required,omitempty"`
	Format         string         `json:"format,omitempty"`
	Settings       map[string]any `json:"settings"`
	LOV            []meta.LOVRow  `json:"lov,omitempty"`
	ColSpan        int            `json:"col_span,omitempty"`
	NewRow         bool           `json:"new_row,omitempty"`
	Position       string         `json:"position,omitempty"`
}

type ClientButton struct {
	StaticID       string    `json:"static_id"`
	Seq            int       `json:"seq"`
	RegionStaticID string    `json:"region_static_id,omitempty"`
	Label          string    `json:"label"`
	Action         string    `json:"action"`
	Target         *meta.Nav `json:"target,omitempty"`
	Hot            bool      `json:"hot,omitempty"`
	Position       string    `json:"position,omitempty"`
}

type ClientDA struct {
	StaticID        string          `json:"static_id"`
	Seq             int             `json:"seq"`
	Event           string          `json:"event"`
	Selector        meta.Selector   `json:"selector"`
	ClientCondition map[string]any  `json:"client_condition,omitempty"`
	Actions         []meta.DAAction `json:"actions"`
}

// serverOnlySettings are region/item settings keys that carry SQL or
// server-side details and never reach the client.
var serverOnlySettings = map[string]bool{"schema_sql": true, "sql": true, "source": true}

// serverOnlyDASettings are the dynamic-action settings keys that never reach
// the client. source stays: set_value reads it (static|js|process).
var serverOnlyDASettings = map[string]bool{"schema_sql": true, "sql": true}

func clientSettings(m map[string]any) map[string]any {
	return without(m, serverOnlySettings)
}

func without(m map[string]any, drop map[string]bool) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if !drop[k] {
			out[k] = v
		}
	}
	return out
}

// RenderPage executes a page for a session: applies URL params (accept rule:
// visible, editable items of this page), runs load computations and processes,
// saves session state, and returns the visible components.
func (e *Engine) RenderPage(ctx context.Context, s *auth.Session, appID, pageNo int, params map[string]string) (*ClientPage, error) {
	p, err := e.open(ctx, s, appID, pageNo)
	if err != nil {
		return nil, err
	}

	clear := false
	for k, v := range params {
		if strings.EqualFold(k, "clear") {
			clear = v == "1"
		}
	}
	if clear {
		names := make([]string, 0, len(p.page.Items))
		for _, it := range p.page.Items {
			names = append(names, it.Name)
			delete(p.state, it.Name)
		}
		if err := clearState(ctx, e.Pool, s.IDHash, appID, names); err != nil {
			return nil, err
		}
	}
	p.applyItems()

	var cp *ClientPage
	err = p.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := p.accept(ctx, tx, params, true); err != nil {
			return err
		}
		if err := p.runComputations(ctx, tx, "load", ""); err != nil {
			return err
		}
		if err := p.runLoadProcesses(ctx, tx); err != nil {
			return err
		}
		var err error
		cp, err = p.clientPage(ctx, tx)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := saveState(ctx, e.Pool, s.IDHash, appID, p.vals); err != nil {
		return nil, err
	}
	return cp, nil
}

// runComputations runs computations at point (load/submit) in seq order.
func (p *pageCtx) runComputations(ctx context.Context, tx pgx.Tx, point, button string) error {
	for _, c := range p.page.Computations {
		if c.Point != point || p.items[c.ItemName] == nil {
			continue // only items of this page the user may use
		}
		ok, err := p.condOK(ctx, tx, c.Condition, button)
		if err != nil {
			return err
		}
		if !ok {
			continue // a false condition skips this computation only
		}
		var v string
		switch c.Type {
		case "static":
			v = c.Expression
		case "sql":
			if v, err = p.scalar(ctx, tx, c.Expression); err != nil {
				return fmt.Errorf("computation %s: %w", c.StaticID, err)
			}
		case "item":
			v, _ = p.resolve(c.Expression)
		default:
			return fmt.Errorf("computation %s: unknown type %q", c.StaticID, c.Type)
		}
		p.vals[c.ItemName] = v
		if err := p.syncItems(ctx, tx); err != nil {
			return err
		}
	}
	return nil
}

func (p *pageCtx) runLoadProcesses(ctx context.Context, tx pgx.Tx) error {
	for _, pr := range p.page.Processes {
		if pr.Point != "load" {
			continue
		}
		ok, err := p.condOK(ctx, tx, pr.Condition, "")
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		switch pr.Type {
		case "form_fetch":
			err = p.formFetch(ctx, tx, pr)
		case "sql":
			err = p.runSQLProcess(ctx, tx, pr)
		default:
			err = fmt.Errorf("process %s: type %q cannot run on load", pr.StaticID, pr.Type)
		}
		if err != nil {
			return err
		}
		if err := p.syncItems(ctx, tx); err != nil {
			return err
		}
	}
	return nil
}

func setting(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

// ident quotes a possibly schema-qualified name.
func ident(name string) string {
	return pgx.Identifier(strings.Split(name, ".")).Sanitize()
}

// formItems are the column-sourced items filled from table: items in a
// region whose table setting is table, or in a region without one.
func (p *pageCtx) formItems(table string) []*meta.Item {
	regionTable := map[string]string{}
	for _, r := range p.page.Regions {
		regionTable[r.StaticID] = setting(r.Settings, "table")
	}
	var out []*meta.Item
	for i := range p.page.Items {
		it := p.items[p.page.Items[i].Name]
		if it == nil || it.SourceType != "column" {
			continue
		}
		if t := regionTable[it.RegionStaticID]; t == "" || t == table {
			out = append(out, it)
		}
	}
	return out
}

// formFetch loads one row into the form's column items. With an empty
// primary key the items are reset to their defaults (new record).
func (p *pageCtx) formFetch(ctx context.Context, tx pgx.Tx, pr meta.Process) error {
	table, pkCol, pkItem := setting(pr.Settings, "table"), setting(pr.Settings, "pk_column"), setting(pr.Settings, "pk_item")
	if table == "" || pkCol == "" || pkItem == "" {
		return fmt.Errorf("process %s: form_fetch needs table, pk_column, pk_item", pr.StaticID)
	}
	items := p.formItems(table)
	pk, _ := p.resolve(pkItem)
	if pk == "" {
		for _, it := range items {
			if it.Name != strings.ToUpper(pkItem) {
				p.vals[it.Name] = it.DefaultValue
			}
		}
		return nil
	}
	pred, args, err := p.scopePredicate(ctx, tx, pr, table)
	if err != nil {
		return err
	}
	args = append(args, pk)
	sql := "select * from " + ident(table) + " where " + ident(pkCol) + " = $" + strconv.Itoa(len(args))
	if pred != "" {
		sql += " and " + pred
	}
	rows, err := tx.Query(ctx, sql, append([]any{pgx.QueryResultFormats{pgx.TextFormatCode}}, args...)...)
	if err != nil {
		return fmt.Errorf("process %s: %w", pr.StaticID, err)
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return fmt.Errorf("process %s: %w: no row with %s = %s", pr.StaticID, meta.ErrNotFound, pkCol, pk)
	}
	col := map[string]int{}
	for i, fd := range rows.FieldDescriptions() {
		col[fd.Name] = i
	}
	raw := rows.RawValues()
	for _, it := range items {
		i, ok := col[strings.ToLower(it.Source)]
		if !ok {
			return fmt.Errorf("process %s: item %s: column %q not in %s", pr.StaticID, it.Name, it.Source, table)
		}
		if raw[i] == nil {
			p.vals[it.Name] = ""
		} else {
			p.vals[it.Name] = string(raw[i])
		}
	}
	rows.Close()
	return rows.Err()
}

// names reads a settings value that is a list of names or a
// comma-separated string, upper-cased.
func names(v any) []string {
	var raw []string
	switch v := v.(type) {
	case string:
		raw = strings.Split(v, ",")
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok {
				raw = append(raw, s)
			}
		}
	}
	var out []string
	for _, n := range raw {
		if n = strings.ToUpper(strings.TrimSpace(n)); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// runSQLProcess runs a sql process. Items listed in items_to_return
// receive the first row's column of the same (upper-cased) name.
func (p *pageCtx) runSQLProcess(ctx context.Context, tx pgx.Tx, pr meta.Process) error {
	rows, err := p.query(ctx, tx, setting(pr.Settings, "sql"))
	if err != nil {
		return fmt.Errorf("process %s: %w", pr.StaticID, err)
	}
	defer rows.Close()
	ret := map[string]bool{}
	for _, n := range names(pr.Settings["items_to_return"]) {
		ret[n] = p.items[n] != nil
	}
	if rows.Next() {
		raw := rows.RawValues()
		for i, fd := range rows.FieldDescriptions() {
			if n := strings.ToUpper(fd.Name); ret[n] {
				p.vals[n] = ""
				if raw[i] != nil {
					p.vals[n] = string(raw[i])
				}
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("process %s: %w", pr.StaticID, err)
	}
	return nil
}

// regionVisibility evaluates auth and conditions for every region; a
// region whose parent is hidden is hidden too.
func (p *pageCtx) regionVisibility(ctx context.Context, tx pgx.Tx) (map[string]bool, error) {
	own := map[string]bool{}
	parent := map[string]string{}
	for _, r := range p.page.Regions {
		parent[r.StaticID] = r.ParentStaticID
		ok := auth.Allowed(p.s.Permissions, r.AuthKey)
		if ok {
			var err error
			if ok, err = p.condOK(ctx, tx, r.Condition, ""); err != nil {
				return nil, fmt.Errorf("region %s: %w", r.StaticID, err)
			}
		}
		own[r.StaticID] = ok
	}
	vis := map[string]bool{}
	for id := range own {
		ok := true
		for cur, depth := id, 0; cur != "" && depth <= len(own); cur, depth = parent[cur], depth+1 {
			if !own[cur] {
				ok = false
				break
			}
		}
		vis[id] = ok
	}
	return vis, nil
}

// visibility is which regions, items and buttons the user sees, given the
// current item values: permission, condition, and a visible region.
type visibility struct {
	regions, items, buttons map[string]bool
}

func (p *pageCtx) visibility(ctx context.Context, tx pgx.Tx) (*visibility, error) {
	regions, err := p.regionVisibility(ctx, tx)
	if err != nil {
		return nil, err
	}
	v := &visibility{regions: regions, items: map[string]bool{}, buttons: map[string]bool{}}
	inRegion := func(id string) bool { return id == "" || regions[id] }
	for _, it := range p.page.Items {
		if p.items[it.Name] == nil || !inRegion(it.RegionStaticID) {
			continue
		}
		ok, err := p.condOK(ctx, tx, it.Condition, "")
		if err != nil {
			return nil, fmt.Errorf("item %s: %w", it.Name, err)
		}
		v.items[it.Name] = ok
	}
	for _, b := range p.page.Buttons {
		if !auth.Allowed(p.s.Permissions, b.AuthKey) || !inRegion(b.RegionStaticID) {
			continue
		}
		ok, err := p.condOK(ctx, tx, b.Condition, "")
		if err != nil {
			return nil, fmt.Errorf("button %s: %w", b.StaticID, err)
		}
		v.buttons[b.StaticID] = ok
	}
	return v, nil
}

func (p *pageCtx) clientPage(ctx context.Context, tx pgx.Tx) (*ClientPage, error) {
	perms := p.s.Permissions
	vis, err := p.visibility(ctx, tx)
	if err != nil {
		return nil, err
	}

	cp := &ClientPage{AppID: p.app.ID, PageNo: p.page.No, Title: p.page.Title, Mode: p.page.Mode,
		User: p.s.Username, Breadcrumb: p.breadcrumb(), Regions: []ClientRegion{}, Items: []ClientItem{},
		Buttons: []ClientButton{}, DynamicActions: []ClientDA{}, Values: map[string]string{},
		JS: p.page.JS, CSS: p.page.CSS,
		CSSFiles: p.page.CSSFiles, JSFiles: p.page.JSFiles, JSOnload: p.page.JSOnload}

	for _, r := range p.page.Regions {
		if !vis.regions[r.StaticID] {
			continue
		}
		cr := ClientRegion{StaticID: r.StaticID, Seq: r.Seq, Type: r.Type, Title: r.Title,
			ParentStaticID: r.ParentStaticID, ColSpan: r.ColSpan, Settings: clientSettings(r.Settings)}
		for _, c := range r.Columns {
			if auth.Allowed(perms, c.AuthKey) {
				cr.Columns = append(cr.Columns, ClientColumn{Name: c.Name, Seq: c.Seq, Heading: c.Heading,
					Format: c.Format, Hidden: c.Hidden, Link: c.Link, HTMLExpr: c.HTMLExpr, Escape: c.Escape})
			}
		}
		cp.Regions = append(cp.Regions, cr)
	}

	for _, it := range p.page.Items {
		if !vis.items[it.Name] {
			continue
		}
		ci := ClientItem{Name: it.Name, Seq: it.Seq, RegionStaticID: it.RegionStaticID, Type: it.Type,
			Label: it.Label, DefaultValue: it.DefaultValue, LOVName: it.LOVName, Required: it.Required,
			Format: it.Format, Settings: clientSettings(it.Settings), ColSpan: it.ColSpan, NewRow: it.NewRow,
			Position: it.Position}
		if l := p.app.LOVs[it.LOVName]; l != nil && l.Type == "static" {
			ci.LOV = l.StaticValues
		}
		cp.Items = append(cp.Items, ci)
		cp.Values[it.Name] = p.vals[it.Name]
	}

	for _, b := range p.page.Buttons {
		if vis.buttons[b.StaticID] {
			cp.Buttons = append(cp.Buttons, ClientButton{StaticID: b.StaticID, Seq: b.Seq,
				RegionStaticID: b.RegionStaticID, Label: b.Label, Action: b.Action, Target: b.Target, Hot: b.Hot,
				Position: b.Position})
		}
	}

	for _, da := range p.page.DynamicActions {
		if !auth.Allowed(perms, da.AuthKey) {
			continue
		}
		cd := ClientDA{StaticID: da.StaticID, Seq: da.Seq, Event: da.Event, Selector: da.Selector,
			ClientCondition: da.ClientCondition, Actions: make([]meta.DAAction, 0, len(da.Actions))}
		for _, a := range da.Actions {
			a.Settings = without(a.Settings, serverOnlyDASettings)
			cd.Actions = append(cd.Actions, a)
		}
		cp.DynamicActions = append(cp.DynamicActions, cd)
	}
	return cp, nil
}

// breadcrumb follows ParentPage links up from the page, root first. Parent
// pages the user may not open are left out (their titles are not shown).
func (p *pageCtx) breadcrumb() []Crumb {
	var rev []Crumb
	seen := map[int]bool{}
	for pg := p.page; pg != nil && !seen[pg.No]; pg = p.app.Pages[pg.ParentPage] {
		seen[pg.No] = true
		if auth.Allowed(p.s.Permissions, pg.AuthKey) {
			rev = append(rev, Crumb{PageNo: pg.No, Title: pg.Title})
		}
		if pg.ParentPage == 0 {
			break
		}
	}
	out := make([]Crumb, len(rev))
	for i, c := range rev {
		out[len(rev)-1-i] = c
	}
	return out
}

// scopePredicate returns a form process's optional scope setting — a SQL
// predicate with :binds written by the app developer, e.g.
// "store_id = :G_STORE" — translated with sqlbind.Prepare, wrapped in
// parentheses, and its bind values. The predicate uses $1..$n; callers
// number their own parameters after len(args). pred is "" without a scope.
func (p *pageCtx) scopePredicate(ctx context.Context, tx pgx.Tx, pr meta.Process, table string) (pred string, args []any, err error) {
	scope := strings.TrimSpace(setting(pr.Settings, "scope"))
	if scope == "" {
		return "", nil, nil
	}
	prefix := "select 1 from " + ident(table) + " where ("
	sql, binds, err := sqlbind.Prepare(ctx, tx, p.s.Schema, prefix+scope+"\n)")
	if err != nil {
		return "", nil, fmt.Errorf("process %s: scope: %w", pr.StaticID, err)
	}
	rest, ok := strings.CutPrefix(sql, prefix)
	if !ok {
		return "", nil, fmt.Errorf("process %s: scope: unexpected translation", pr.StaticID)
	}
	return "(" + rest, sqlbind.Args(binds, p.resolve), nil
}
