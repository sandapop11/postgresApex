package builder

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"apx/internal/appdir"
	"apx/internal/auth"
	"apx/internal/meta"
	"apx/internal/yamlio"

	"github.com/jackc/pgx/v5"
)

// WizardRequest is the create-page wizard input. FormNo/FormAlias are used by
// the list_form template only (the generated form page is always modal).
type WizardRequest struct {
	Template   string `json:"template"` // blank | report | grid | form | list_form
	No         int    `json:"no"`
	Alias      string `json:"alias"`
	Title      string `json:"title"`
	Mode       string `json:"mode"` // normal | modal
	Table      string `json:"table"`
	FormNo     int    `json:"form_no"`
	FormAlias  string `json:"form_alias"`
	CreateLOVs bool   `json:"create_lovs"`
}

var wizardAliasRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

const (
	yesNoLOV     = "yes_no_bool"
	listRegionID = "main"
	formRegionID = "form"
)

// Generate builds the page(s) for req from the columns of req.Table. fkCols
// holds the columns of the tables cols reference (by table name); it is only
// used to pick the display column of a new LOV, and a missing entry falls back
// to the referenced column itself. lovs holds the LOVs to add to the app: only
// with req.CreateLOVs, and never one that app already has. It is pure; the
// caller checks page numbers and file names against the app dir.
func Generate(req WizardRequest, cols []Column, fkCols map[string][]Column, app *meta.App) (pages []*meta.Page, lovs map[string]*meta.LOV, err error) {
	if req.No <= 0 {
		return nil, nil, invalid(errors.New("page number must be positive"))
	}
	if !wizardAliasRE.MatchString(req.Alias) {
		return nil, nil, invalid(fmt.Errorf("alias %q must match %s", req.Alias, wizardAliasRE))
	}
	if req.Mode == "" {
		req.Mode = "normal"
	}
	if req.Mode != "normal" && req.Mode != "modal" {
		return nil, nil, invalid(fmt.Errorf("mode %q must be normal or modal", req.Mode))
	}
	title := req.Title
	if title == "" {
		title = heading(req.Alias)
	}
	lovs = map[string]*meta.LOV{}
	switch req.Template {
	case "blank":
		pages = []*meta.Page{{No: req.No, Alias: req.Alias, Title: title, Mode: req.Mode,
			Regions: []meta.Region{{StaticID: "main", Type: "static", Title: title}}}}
		return pages, lovs, nil
	case "report", "grid", "form", "list_form":
	default:
		return nil, nil, invalid(fmt.Errorf("unknown template %q", req.Template))
	}
	if req.Table == "" || len(cols) == 0 {
		return nil, nil, invalid(errors.New("table is required"))
	}
	pk := ""
	for _, c := range cols {
		if c.PK {
			if pk != "" {
				return nil, nil, invalid(errors.New("tables with a composite primary key are not supported"))
			}
			pk = c.Name
		}
	}
	needsForm := req.Template == "form" || req.Template == "list_form"
	if needsForm && pk == "" {
		return nil, nil, invalid(fmt.Errorf("table %q has no primary key; a form needs one", req.Table))
	}

	switch req.Template {
	case "report", "grid":
		p := &meta.Page{No: req.No, Alias: req.Alias, Title: title, Mode: req.Mode}
		p.Regions = []meta.Region{listRegion(req.Template, title, req.Table, cols, nil)}
		pages = []*meta.Page{p}
	case "form":
		p := formPage(req, title, req.No, req.Mode, 0, cols, pk, lovs, fkCols, app)
		pages = []*meta.Page{p}
	case "list_form":
		if req.FormNo <= 0 || req.FormNo == req.No {
			return nil, nil, invalid(errors.New("form page number must be positive and differ from the list page"))
		}
		if !wizardAliasRE.MatchString(req.FormAlias) {
			return nil, nil, invalid(fmt.Errorf("form alias %q must match %s", req.FormAlias, wizardAliasRE))
		}
		if strings.EqualFold(req.FormAlias, req.Alias) {
			// aliases need not be unique, but equal ones make file names confusing
			return nil, nil, invalid(errors.New("form alias must differ from the list page alias"))
		}
		link := &meta.Nav{Page: req.FormNo, Items: map[string]string{itemName(req.FormNo, pk): "#" + pk + "#"}}
		list := &meta.Page{No: req.No, Alias: req.Alias, Title: title, Mode: "normal"}
		list.Regions = []meta.Region{listRegion("report", title, req.Table, cols, map[string]*meta.Nav{pk: link})}
		list.Buttons = []meta.Button{{StaticID: "CREATE", Label: "Create", Action: "redirect", Hot: true,
			Target: &meta.Nav{Page: req.FormNo, ClearCache: true}}}
		list.DynamicActions = []meta.DynamicAction{{StaticID: "dialog_closed", Event: "dialog_closed",
			Selector: meta.Selector{Type: "page"},
			Actions:  []meta.DAAction{{Action: "refresh", Settings: map[string]any{"regions": []string{listRegionID}}}}}}
		fr := req
		fr.Alias = req.FormAlias
		form := formPage(fr, title+" form", req.FormNo, "modal", req.No, cols, pk, lovs, fkCols, app)
		pages = []*meta.Page{list, form}
	}
	return pages, lovs, nil
}

// quoteIdent quotes a SQL identifier (always, so mixed-case, reserved and
// special-character names stay valid).
func quoteIdent(name string) string { return pgx.Identifier{name}.Sanitize() }

func itemName(no int, col string) string { return fmt.Sprintf("P%d_%s", no, strings.ToUpper(col)) }

// heading turns a column name into a header: "order_date" -> "Order date".
func heading(name string) string {
	s := strings.ReplaceAll(name, "_", " ")
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

// baseType is the type without length/precision and array marks.
func baseType(t string) string {
	if i := strings.IndexByte(t, '('); i >= 0 {
		rest := t[i:]
		t = t[:i]
		if j := strings.IndexByte(rest, ')'); j >= 0 {
			t += rest[j+1:]
		}
	}
	return strings.TrimSpace(t)
}

func listRegion(kind, title, table string, cols []Column, links map[string]*meta.Nav) meta.Region {
	r := meta.Region{StaticID: listRegionID, Type: kind, Title: title, SourceType: "table", Source: table,
		Settings: map[string]any{"page_size": 25}}
	if kind == "grid" {
		r.Settings["export"] = true
	}
	for _, c := range cols {
		rc := meta.RegionColumn{Name: c.Name, Heading: heading(c.Name), Link: links[c.Name], Escape: true}
		switch bt := baseType(c.Type); {
		case bt == "date":
			rc.Format = "date"
		case strings.HasPrefix(bt, "timestamp"):
			rc.Format = "datetime"
		case bt == "numeric":
			rc.Format = "number:2"
		}
		r.Columns = append(r.Columns, rc)
	}
	return r
}

// textLike reports whether a format_type string is a character type.
func textLike(t string) bool {
	switch bt := baseType(t); bt {
	case "text", "character varying", "character", "bpchar", "citext":
		return true
	}
	return false
}

// fkLOV is the LOV of a foreign-key target: first text-like column of the
// target (else the referenced column) as display, the referenced column as
// return value.
func fkLOV(c Column, fkCols map[string][]Column) *meta.LOV {
	display := c.FKColumn
	for _, fc := range fkCols[c.FKTable] {
		if textLike(fc.Type) && fc.Name != c.FKColumn {
			display = fc.Name
			break
		}
	}
	return &meta.LOV{Name: c.FKTable, Type: "sql",
		SQL: fmt.Sprintf("select %s d, %s r from %s order by 1", quoteIdent(display), quoteIdent(c.FKColumn), quoteIdent(c.FKTable))}
}

func formPage(req WizardRequest, title string, no int, mode string, parent int, cols []Column, pk string,
	lovs map[string]*meta.LOV, fkCols map[string][]Column, app *meta.App) *meta.Page {
	p := &meta.Page{No: no, Alias: req.Alias, Title: title, Mode: mode, ParentPage: parent}
	p.Regions = []meta.Region{{StaticID: formRegionID, Type: "form", Title: title,
		Settings: map[string]any{"table": req.Table, "pk_column": pk}}}
	pkItem := itemName(no, pk)
	// An LOV is only created when the app lacks one of that name: an existing
	// one (e.g. a hand-made yes_no_bool) is reused as is, by design.
	addLOV := func(name string, lov *meta.LOV) {
		if _, has := app.LOVs[name]; !has && req.CreateLOVs {
			lovs[name] = lov
		}
	}
	for _, c := range cols {
		it := meta.Item{Name: itemName(no, c.Name), Type: "text", Label: heading(c.Name),
			RegionStaticID: formRegionID, SourceType: "column", Source: c.Name}
		bt := baseType(c.Type)
		switch {
		case c.PK:
			it.Type, it.Label = "hidden", ""
		case c.FKTable != "":
			it.Type, it.LOVName = "popup_lov", c.FKTable
			addLOV(c.FKTable, fkLOV(c, fkCols))
		case bt == "boolean":
			it.Type, it.LOVName = "select", yesNoLOV
			addLOV(yesNoLOV, &meta.LOV{Name: yesNoLOV, Type: "static",
				StaticValues: []meta.LOVRow{{Display: "Yes", Return: "t"}, {Display: "No", Return: "f"}}})
		case bt == "numeric":
			it.Type, it.Settings = "number", map[string]any{"decimals": 2}
		case bt == "integer" || bt == "bigint" || bt == "smallint" || bt == "real" || bt == "double precision":
			it.Type = "number"
		case bt == "date":
			it.Type = "date"
		case strings.HasPrefix(bt, "timestamp"):
			it.Type, it.Settings = "date", map[string]any{"with_time": true}
		}
		it.Required = !c.Nullable && !c.PK
		p.Items = append(p.Items, it)
	}
	p.Buttons = []meta.Button{
		{StaticID: "CREATE", Label: "Create", Hot: true, Condition: &meta.Condition{Type: "item_null", Value: pkItem}},
		{StaticID: "SAVE", Label: "Save", Hot: true, Condition: &meta.Condition{Type: "item_not_null", Value: pkItem}},
	}
	p.Processes = []meta.Process{
		{StaticID: "fetch", Point: "load", Type: "form_fetch",
			Settings: map[string]any{"table": req.Table, "pk_column": pk, "pk_item": pkItem}},
		{StaticID: "dml", Point: "submit", Type: "form_dml",
			Settings:       map[string]any{"table": req.Table, "pk_column": pk, "pk_item": pkItem, "create_button": "CREATE", "save_button": "SAVE"},
			SuccessMessage: "Saved"},
	}
	if mode == "modal" {
		p.Processes = append(p.Processes, meta.Process{StaticID: "close", Point: "submit", Type: "close_dialog"})
	}
	return p
}

// postPage runs the wizard: it generates the page(s) and writes them (and any
// new LOVs, in app.yaml) in one Update.
func (a *API) postPage(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var req WizardRequest
	if !readJSON(w, r, &req) {
		return
	}
	var cols []Column
	fkCols := map[string][]Column{}
	if req.Template != "blank" && req.Template != "" && req.Table != "" {
		var err error
		if cols, err = a.columns(r.Context(), sess.Username, req.Table); err != nil {
			writeErr(w, err)
			return
		}
		if req.CreateLOVs && (req.Template == "form" || req.Template == "list_form") {
			for _, c := range cols {
				if c.FKTable == "" || fkCols[c.FKTable] != nil {
					continue
				}
				fc, err := a.columns(r.Context(), sess.Username, c.FKTable)
				var ae *apiError
				if errors.As(err, &ae) && ae.status == http.StatusNotFound {
					continue // unreadable target: the LOV falls back to the key column
				}
				if err != nil {
					writeErr(w, err)
					return
				}
				fkCols[c.FKTable] = fc
			}
		}
	}
	var nos []int
	err := a.mutate(r.Context(), func(l *yamlio.Loaded) ([]appdir.FileChange, *meta.App, error) {
		pages, lovs, err := Generate(req, cols, fkCols, l.App)
		if err != nil {
			return nil, nil, err
		}
		var changes []appdir.FileChange
		files := map[int]string{}
		nos = nos[:0]
		for _, p := range pages {
			if _, taken := l.App.Pages[p.No]; taken {
				return nil, nil, invalid(fmt.Errorf("page %d already exists", p.No))
			}
			file := yamlio.PageFileName(p)
			for other, f := range l.PageFiles {
				if strings.EqualFold(f, file) {
					return nil, nil, invalid(fmt.Errorf("file %s already holds page %d", f, other))
				}
			}
			files[p.No] = file
			nos = append(nos, p.No)
		}
		for _, p := range pages {
			l.App.Pages[p.No] = p
		}
		if len(lovs) > 0 {
			if l.App.LOVs == nil {
				l.App.LOVs = map[string]*meta.LOV{}
			}
			names := make([]string, 0, len(lovs))
			for n := range lovs {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, n := range names {
				l.App.LOVs[n] = lovs[n]
			}
		}
		if err := settle(l.App); err != nil {
			return nil, nil, err
		}
		// Encode after settle, from the normalized pages the import will see.
		for _, p := range pages {
			data, err := yamlio.EncodePage(l.App.Pages[p.No])
			if err != nil {
				return nil, nil, err
			}
			changes = append(changes, appdir.FileChange{Path: files[p.No], Data: data})
		}
		if len(lovs) > 0 {
			data, err := yamlio.EncodeApp(l.App)
			if err != nil {
				return nil, nil, err
			}
			changes = append(changes, appdir.FileChange{Path: "app.yaml", Data: data})
		}
		return changes, l.App, nil
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pages": nos})
}
