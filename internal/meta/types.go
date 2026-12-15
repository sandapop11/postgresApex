// Package meta defines application metadata (apps, pages, regions, items, …),
// loads it from the apx schema, and caches it.
//
// Settings keys by component type (the contract for YAML authors):
//
//	region static      {template, raw_html}
//	region report      {page_size}
//	region grid        {page_size, export}
//	region form        {table, pk_column}
//	region chart       {chart_type: bar|line|pie|area, label_column, value_columns}
//	region json_form   {schema_sql, item}
//	region breadcrumb  {}
//	region (any type)  {columns}: grid columns for the items placed in the
//	  region (item region_static_id), default 2; non-form regions show them
//	  below their own content
//	process sql        {sql, items_to_return}
//	process form_fetch {table, pk_column, pk_item, scope}
//	process form_dml   {table, pk_column, pk_item, create_button, save_button, delete_button, scope}
//	  scope: optional SQL predicate with :binds (e.g. "store_id = :G_STORE")
//	  ANDed into the fetch/update/delete; rows outside it are not found and
//	  an insert landing outside it is rejected (403) and rolled back.
//	process clear_state {pages}
//	item number        {decimals}
//	item date          {calendar: ad|bs|both, with_time}
//	item select/popup_lov {parent_items}
//
// Print templates: {data_sql, template_html, page_size, auth_key}; auth_key
// is checked like a page's (print.Render).
//
// Conditions: {type: always|button|item_not_null|item_null|item_equals|sql_exists,
// value, sql}; item_equals uses value "P1_X=val".
//
// Region columns (grid/report `columns`):
//
//	name       result column (lower case)
//	heading    header text
//	format     '' | number | number:N | money | date | date_bs | datetime | badge | image
//	hidden     not shown (still usable in templates and links)
//	link       a Nav ({page, items, clear_cache} or {url}); item values may use
//	           #COL# (this row) and &ITEM. (page values); url "print:<template>?P=&P."
//	           opens a print template in a new tab
//	html_expr  cell template with #COL# and &ITEM. placeholders
//	escape     default true: html_expr is shown as plain text. false: the
//	           html_expr template itself is HTML, but the substituted #COL# /
//	           &ITEM. values are still HTML-escaped (as in a static region with
//	           raw_html); a column value is never inserted as raw HTML
//	auth_key   column only for users with this permission
//
// Dynamic actions: event load (selector {type: page}), change ({type: item,
// name}), click ({type: button, name}) or dialog_closed ({type: page}, or
// {type: region, name} for dialogs opened from that region's links/buttons).
// Each action has seq, branch (true|false: which client_condition outcome
// runs it, default true), action and settings:
//
//	show|hide|enable|disable {items, regions, buttons}  (lists or "A,B")
//	clear       {items}
//	set_value   {items (or item), source: static|js|process, value, process, items_to_submit}
//	            static: value as is; js: value is a JS expression with
//	            `values` in scope; process: runs ajax process `process` with
//	            the items_to_submit values and sets items from its result
//	refresh     {regions}: reload region data (paging back to page 1)
//	submit      {button}: submit the page; a failed submit stops the chain
//	server_process {process, items_to_submit}: run an ajax process and apply
//	            its result (items, messages, errors); failure stops the chain
//	open_modal  {target: Nav}
//	confirm     {message}: Cancel stops the remaining actions (and a
//	            button's own action)
//	notify      {message, color}
//	js          {code}: runs with `values` and `api` {setValue, refresh, submit}
//
// DA action settings reach the browser except sql/schema_sql; never put SQL
// or secrets in them. client_condition (evaluated in the browser on the
// current values; absent means true):
//
//	{type: item_equals, item, value}
//	{type: item_not_null, item}
//	{type: js, expression}   JS expression with `values` in scope
package meta

import "errors"

// ErrNotFound is returned when an app, page, or component does not exist
// (or belongs to another workspace).
var ErrNotFound = errors.New("not found")

type App struct {
	ID             int                       `json:"id" yaml:"id"`
	Workspace      string                    `json:"workspace" yaml:"-"`
	Alias          string                    `json:"alias" yaml:"alias,omitempty"`
	Name           string                    `json:"name" yaml:"name,omitempty"`
	Version        string                    `json:"version" yaml:"version,omitempty"`
	HomePage       int                       `json:"home_page" yaml:"home_page,omitempty"`
	AuthKey        string                    `json:"auth_key" yaml:"auth_key,omitempty"`
	CSS            string                    `json:"css" yaml:"css,omitempty"`
	JS             string                    `json:"js" yaml:"js,omitempty"`
	CSSFiles       []string                  `json:"css_files" yaml:"css_files,omitempty"`
	JSFiles        []string                  `json:"js_files" yaml:"js_files,omitempty"`
	Theme          Theme                     `json:"theme" yaml:"theme,omitempty"`
	Pages          map[int]*Page             `json:"pages" yaml:"-"`
	LOVs           map[string]*LOV           `json:"lovs" yaml:"lovs,omitempty"`
	Nav            []NavEntry                `json:"nav" yaml:"nav,omitempty"`
	AppItems       []string                  `json:"app_items" yaml:"app_items,omitempty"`
	PrintTemplates map[string]*PrintTemplate `json:"print_templates" yaml:"print_templates,omitempty"`
}

type Page struct {
	No             int             `json:"no" yaml:"no"`
	Alias          string          `json:"alias" yaml:"alias,omitempty"`
	Title          string          `json:"title" yaml:"title,omitempty"`
	Mode           string          `json:"mode" yaml:"mode,omitempty"`
	ParentPage     int             `json:"parent_page" yaml:"parent_page,omitempty"`
	AuthKey        string          `json:"auth_key" yaml:"auth_key,omitempty"`
	JS             string          `json:"js" yaml:"js,omitempty"`
	CSS            string          `json:"css" yaml:"css,omitempty"`
	CSSFiles       []string        `json:"css_files" yaml:"css_files,omitempty"`
	JSFiles        []string        `json:"js_files" yaml:"js_files,omitempty"`
	JSOnload       string          `json:"js_onload" yaml:"js_onload,omitempty"`
	Regions        []Region        `json:"regions" yaml:"regions,omitempty"`
	Items          []Item          `json:"items" yaml:"items,omitempty"`
	Buttons        []Button        `json:"buttons" yaml:"buttons,omitempty"`
	Processes      []Process       `json:"processes" yaml:"processes,omitempty"`
	Validations    []Validation    `json:"validations" yaml:"validations,omitempty"`
	Computations   []Computation   `json:"computations" yaml:"computations,omitempty"`
	DynamicActions []DynamicAction `json:"dynamic_actions" yaml:"dynamic_actions,omitempty"`
}

type Region struct {
	StaticID       string         `json:"static_id" yaml:"static_id" db:"static_id"`
	Seq            int            `json:"seq" yaml:"seq,omitempty" db:"seq"`
	Type           string         `json:"type" yaml:"type" db:"type"`
	Title          string         `json:"title" yaml:"title,omitempty" db:"title"`
	ParentStaticID string         `json:"parent_static_id" yaml:"parent_static_id,omitempty" db:"parent_static_id"`
	ColSpan        int            `json:"col_span" yaml:"col_span,omitempty" db:"col_span"`
	SourceType     string         `json:"source_type" yaml:"source_type,omitempty" db:"source_type"`
	Source         string         `json:"source" yaml:"source,omitempty" db:"source"`
	Settings       map[string]any `json:"settings" yaml:"settings,omitempty" db:"settings"`
	Condition      *Condition     `json:"condition" yaml:"condition,omitempty" db:"condition"`
	AuthKey        string         `json:"auth_key" yaml:"auth_key,omitempty" db:"auth_key"`
	Columns        []RegionColumn `json:"columns" yaml:"columns,omitempty" db:"-"`
}

type RegionColumn struct {
	Name     string `json:"name" yaml:"name" db:"name"`
	Seq      int    `json:"seq" yaml:"seq,omitempty" db:"seq"`
	Heading  string `json:"heading" yaml:"heading,omitempty" db:"heading"`
	Format   string `json:"format" yaml:"format,omitempty" db:"format"`
	Hidden   bool   `json:"hidden" yaml:"hidden,omitempty" db:"hidden"`
	Link     *Nav   `json:"link" yaml:"link,omitempty" db:"link"`
	HTMLExpr string `json:"html_expr" yaml:"html_expr,omitempty" db:"html_expr"`
	Escape   bool   `json:"escape" yaml:"escape" db:"escape"`
	AuthKey  string `json:"auth_key" yaml:"auth_key,omitempty" db:"auth_key"`
}

type Item struct {
	Name           string         `json:"name" yaml:"name" db:"name"`
	Seq            int            `json:"seq" yaml:"seq,omitempty" db:"seq"`
	RegionStaticID string         `json:"region_static_id" yaml:"region_static_id,omitempty" db:"region_static_id"`
	Type           string         `json:"type" yaml:"type" db:"type"`
	Label          string         `json:"label" yaml:"label,omitempty" db:"label"`
	SourceType     string         `json:"source_type" yaml:"source_type,omitempty" db:"source_type"`
	Source         string         `json:"source" yaml:"source,omitempty" db:"source"`
	DefaultValue   string         `json:"default_value" yaml:"default_value,omitempty" db:"default_value"`
	LOVName        string         `json:"lov_name" yaml:"lov_name,omitempty" db:"lov_name"`
	Required       bool           `json:"required" yaml:"required,omitempty" db:"required"`
	Format         string         `json:"format" yaml:"format,omitempty" db:"format"`
	Settings       map[string]any `json:"settings" yaml:"settings,omitempty" db:"settings"`
	Condition      *Condition     `json:"condition" yaml:"condition,omitempty" db:"condition"`
	AuthKey        string         `json:"auth_key" yaml:"auth_key,omitempty" db:"auth_key"`
	ColSpan        int            `json:"col_span" yaml:"col_span,omitempty" db:"col_span"`
	NewRow         bool           `json:"new_row" yaml:"new_row,omitempty" db:"new_row"`
	// Position is the region slot the item sits in: "" (the body grid) or one of SlotPositions.
	Position string `json:"position" yaml:"position,omitempty" db:"position"`
}

// SlotPositions are the places an item or button can sit in its region besides the body: bars above and
// below the region content, each with a left, center and right cell.
var SlotPositions = []string{"top_left", "top_center", "top_right", "bottom_left", "bottom_center", "bottom_right"}

// ValidPosition reports whether p is "" (the body) or one of SlotPositions.
func ValidPosition(p string) bool {
	if p == "" {
		return true
	}
	for _, s := range SlotPositions {
		if s == p {
			return true
		}
	}
	return false
}

type Button struct {
	StaticID       string     `json:"static_id" yaml:"static_id" db:"static_id"`
	Seq            int        `json:"seq" yaml:"seq,omitempty" db:"seq"`
	RegionStaticID string     `json:"region_static_id" yaml:"region_static_id,omitempty" db:"region_static_id"`
	Label          string     `json:"label" yaml:"label,omitempty" db:"label"`
	Action         string     `json:"action" yaml:"action,omitempty" db:"action"`
	Target         *Nav       `json:"target" yaml:"target,omitempty" db:"target"`
	Hot            bool       `json:"hot" yaml:"hot,omitempty" db:"hot"`
	Condition      *Condition `json:"condition" yaml:"condition,omitempty" db:"condition"`
	AuthKey        string     `json:"auth_key" yaml:"auth_key,omitempty" db:"auth_key"`
	// Position is the region slot the button sits in: "" (the strip below the content) or one of SlotPositions.
	Position string `json:"position" yaml:"position,omitempty" db:"position"`
}

type Process struct {
	StaticID       string         `json:"static_id" yaml:"static_id" db:"static_id"`
	Seq            int            `json:"seq" yaml:"seq,omitempty" db:"seq"`
	Point          string         `json:"point" yaml:"point" db:"point"`
	Type           string         `json:"type" yaml:"type" db:"type"`
	Settings       map[string]any `json:"settings" yaml:"settings,omitempty" db:"settings"`
	Condition      *Condition     `json:"condition" yaml:"condition,omitempty" db:"condition"`
	SuccessMessage string         `json:"success_message" yaml:"success_message,omitempty" db:"success_message"`
	ErrorMessage   string         `json:"error_message" yaml:"error_message,omitempty" db:"error_message"`
}

type Validation struct {
	StaticID   string     `json:"static_id" yaml:"static_id" db:"static_id"`
	Seq        int        `json:"seq" yaml:"seq,omitempty" db:"seq"`
	ItemName   string     `json:"item_name" yaml:"item_name,omitempty" db:"item_name"`
	Type       string     `json:"type" yaml:"type" db:"type"`
	Expression string     `json:"expression" yaml:"expression,omitempty" db:"expression"`
	Message    string     `json:"message" yaml:"message,omitempty" db:"message"`
	Condition  *Condition `json:"condition" yaml:"condition,omitempty" db:"condition"`
}

type Computation struct {
	StaticID   string     `json:"static_id" yaml:"static_id" db:"static_id"`
	Seq        int        `json:"seq" yaml:"seq,omitempty" db:"seq"`
	ItemName   string     `json:"item_name" yaml:"item_name" db:"item_name"`
	Point      string     `json:"point" yaml:"point" db:"point"`
	Type       string     `json:"type" yaml:"type" db:"type"`
	Expression string     `json:"expression" yaml:"expression,omitempty" db:"expression"`
	Condition  *Condition `json:"condition" yaml:"condition,omitempty" db:"condition"`
}

type DynamicAction struct {
	StaticID        string         `json:"static_id" yaml:"static_id" db:"static_id"`
	Seq             int            `json:"seq" yaml:"seq,omitempty" db:"seq"`
	Event           string         `json:"event" yaml:"event" db:"event"`
	Selector        Selector       `json:"selector" yaml:"selector" db:"selector"`
	ClientCondition map[string]any `json:"client_condition" yaml:"client_condition,omitempty" db:"client_condition"`
	AuthKey         string         `json:"auth_key" yaml:"auth_key,omitempty" db:"auth_key"`
	Actions         []DAAction     `json:"actions" yaml:"actions,omitempty" db:"-"`
}

// Selector names what a dynamic action listens on: Type item|button|region|page.
type Selector struct {
	Type string `json:"type" yaml:"type"`
	Name string `json:"name" yaml:"name,omitempty"`
}

type DAAction struct {
	Seq      int            `json:"seq" yaml:"seq,omitempty" db:"seq"`
	Branch   string         `json:"branch" yaml:"branch,omitempty" db:"branch"`
	Action   string         `json:"action" yaml:"action" db:"action"`
	Settings map[string]any `json:"settings" yaml:"settings,omitempty" db:"settings"`
}

type Condition struct {
	Type  string `json:"type" yaml:"type"`
	Value string `json:"value,omitempty" yaml:"value,omitempty"`
	SQL   string `json:"sql,omitempty" yaml:"sql,omitempty"`
}

// Nav is a navigation target: an app page with item values, or a URL.
type Nav struct {
	Page       int               `json:"page,omitempty" yaml:"page,omitempty"`
	Items      map[string]string `json:"items,omitempty" yaml:"items,omitempty"`
	ClearCache bool              `json:"clear_cache,omitempty" yaml:"clear_cache,omitempty"`
	URL        string            `json:"url,omitempty" yaml:"url,omitempty"`
}

type LOV struct {
	Name         string   `json:"name" yaml:"-" db:"name"`
	Type         string   `json:"type" yaml:"type" db:"type"`
	StaticValues []LOVRow `json:"static_values" yaml:"static_values,omitempty" db:"static_values"`
	SQL          string   `json:"sql" yaml:"sql,omitempty" db:"sql"`
}

type LOVRow struct {
	Display string `json:"display" yaml:"display"`
	Return  string `json:"return" yaml:"return"`
}

type NavEntry struct {
	StaticID       string `json:"static_id" yaml:"static_id" db:"static_id"`
	ParentStaticID string `json:"parent_static_id" yaml:"parent_static_id,omitempty" db:"parent_static_id"`
	Seq            int    `json:"seq" yaml:"seq,omitempty" db:"seq"`
	Label          string `json:"label" yaml:"label" db:"label"`
	Icon           string `json:"icon" yaml:"icon,omitempty" db:"icon"`
	Target         *Nav   `json:"target" yaml:"target,omitempty" db:"target"`
	AuthKey        string `json:"auth_key" yaml:"auth_key,omitempty" db:"auth_key"`
}

type PrintTemplate struct {
	Name         string `json:"name" yaml:"-" db:"name"`
	DataSQL      string `json:"data_sql" yaml:"data_sql,omitempty" db:"data_sql"`
	TemplateHTML string `json:"template_html" yaml:"template_html,omitempty" db:"template_html"`
	PageSize     string `json:"page_size" yaml:"page_size,omitempty" db:"page_size"`
	AuthKey      string `json:"auth_key" yaml:"auth_key,omitempty" db:"auth_key"`
}
