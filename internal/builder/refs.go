package builder

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"apx/internal/meta"
	"apx/internal/yamlio"
)

// Reference is one place in the app that points at a page. File is the file
// holding it (PageFileName for a page, "app.yaml" otherwise), Where says what
// kind of place it is and Detail names it.
type Reference struct {
	File   string `json:"file"`
	Where  string `json:"where"`
	Detail string `json:"detail"`
}

// References lists everything in app, outside page no itself, that points at
// page no: parent_page, region column links, button targets, dynamic action
// targets, clear_state pages, the app's home_page, nav entries, and SQL or
// text mentioning :P<no>_ (case-insensitive). Nothing is ever rewritten from
// this list.
func References(app *meta.App, no int) []Reference {
	var refs []Reference
	needle := fmt.Sprintf(":p%d_", no)
	mentions := func(s string) bool { return strings.Contains(strings.ToLower(s), needle) }

	for _, pno := range sortedPageNos(app) {
		if pno == no {
			continue
		}
		p := app.Pages[pno]
		file := yamlio.PageFileName(p)
		add := func(where, detail string) {
			refs = append(refs, Reference{File: file, Where: fmt.Sprintf("page %d %s", pno, where), Detail: detail})
		}
		if p.ParentPage == no {
			add("parent_page", "")
		}
		for _, r := range p.Regions {
			for _, c := range r.Columns {
				if c.Link != nil && c.Link.Page == no {
					add("column link", r.StaticID+"."+c.Name)
				}
			}
			if mentions(r.Source) {
				add("region source", r.StaticID)
			}
		}
		for _, b := range p.Buttons {
			if b.Target != nil && b.Target.Page == no {
				add("button", b.StaticID)
			}
		}
		for _, da := range p.DynamicActions {
			for _, a := range da.Actions {
				if t, ok := a.Settings["target"].(map[string]any); ok && pageNumber(t["page"]) == no {
					add("dynamic action", da.StaticID+" "+a.Action)
				}
			}
		}
		for _, pr := range p.Processes {
			if pr.Type == "clear_state" && listsPage(pr.Settings["pages"], no) {
				add("clear_state", pr.StaticID)
			}
			if s, _ := pr.Settings["sql"].(string); mentions(s) {
				add("process sql", pr.StaticID)
			}
		}
		for _, v := range p.Validations {
			if mentions(v.Expression) {
				add("validation", v.StaticID)
			}
		}
		for _, c := range p.Computations {
			if mentions(c.Expression) {
				add("computation", c.StaticID)
			}
		}
	}
	if app.HomePage == no {
		refs = append(refs, Reference{File: "app.yaml", Where: "home_page"})
	}
	for _, n := range app.Nav {
		if n.Target != nil && n.Target.Page == no {
			refs = append(refs, Reference{File: "app.yaml", Where: "nav " + n.StaticID, Detail: n.Label})
		}
	}
	for _, name := range sortedKeys(app.LOVs) {
		if mentions(app.LOVs[name].SQL) {
			refs = append(refs, Reference{File: "app.yaml", Where: "lov " + name})
		}
	}
	for _, name := range sortedKeys(app.PrintTemplates) {
		if mentions(app.PrintTemplates[name].DataSQL) {
			refs = append(refs, Reference{File: "app.yaml", Where: "print template " + name})
		}
	}
	return refs
}

// pageNumber reads a page number from a decoded YAML or JSON value.
func pageNumber(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		i, _ := strconv.Atoi(strings.TrimSpace(n))
		return i
	}
	return 0
}

// listsPage reports whether a clear_state "pages" setting (a list, a
// comma-separated string or a single number) names page no.
func listsPage(v any, no int) bool {
	switch l := v.(type) {
	case []any:
		for _, e := range l {
			if pageNumber(e) == no {
				return true
			}
		}
		return false
	case string:
		for _, e := range strings.Split(l, ",") {
			if pageNumber(e) == no {
				return true
			}
		}
		return false
	}
	return pageNumber(v) == no
}

func sortedPageNos(app *meta.App) []int {
	nos := make([]int, 0, len(app.Pages))
	for no := range app.Pages {
		nos = append(nos, no)
	}
	sort.Ints(nos)
	return nos
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
