package builder_test

import (
	"testing"

	"apx/internal/builder"
	"apx/internal/meta"
)

func TestReferences(t *testing.T) {
	const target = 7
	nav := func(page int) *meta.Nav { return &meta.Nav{Page: page} }
	app := &meta.App{
		LOVs: map[string]*meta.LOV{
			"lov_sql": {Name: "lov_sql", Type: "sql", SQL: "select a, b from t where x = :p7_ID"},
			"other":   {Name: "other", Type: "sql", SQL: "select 1 from t where x = :P70_ID or y = :P17_ID"},
		},
		Nav: []meta.NavEntry{
			{StaticID: "to7", Label: "Seven", Target: nav(target)},
			{StaticID: "to8", Label: "Eight", Target: nav(8)},
		},
		PrintTemplates: map[string]*meta.PrintTemplate{
			"card": {Name: "card", DataSQL: "select 1 where id = :P7_ID"},
		},
		Pages: map[int]*meta.Page{
			target: {No: target, Alias: "seven", Items: []meta.Item{{Name: "P7_ID"}},
				Regions: []meta.Region{{StaticID: "self", Source: "select :P7_ID"}}},
			1: {No: 1, Alias: "child_of", ParentPage: 7},
			2: {No: 2, Alias: "col_link", Regions: []meta.Region{{StaticID: "r", Columns: []meta.RegionColumn{{Name: "c", Link: nav(target)}}}}},
			3: {No: 3, Alias: "button", Buttons: []meta.Button{{StaticID: "go", Target: nav(target)}}},
			4: {No: 4, Alias: "da", DynamicActions: []meta.DynamicAction{{StaticID: "d", Actions: []meta.DAAction{
				{Action: "open_modal", Settings: map[string]any{"target": map[string]any{"page": float64(target)}}},
				{Action: "open_modal", Settings: map[string]any{"target": map[string]any{"page": 9}}},
			}}}},
			5: {No: 5, Alias: "clear", Processes: []meta.Process{
				{StaticID: "clr", Type: "clear_state", Settings: map[string]any{"pages": []any{1, 7}}},
				{StaticID: "sql", Type: "sql", Settings: map[string]any{"sql": "update t set a = 1 where id = :P7_ID"}},
				{StaticID: "clr_other", Type: "clear_state", Settings: map[string]any{"pages": "1,2"}},
			}},
			6: {No: 6, Alias: "text", Regions: []meta.Region{{StaticID: "rep", Source: "select * from t where id = :p7_id"}},
				Validations:  []meta.Validation{{StaticID: "v", Expression: "select 1 where :P7_X is null"}},
				Computations: []meta.Computation{{StaticID: "c", Expression: "select :P7_Y"}}},
			8: {No: 8, Alias: "unrelated", ParentPage: 1, Regions: []meta.Region{{StaticID: "r", Source: "select :P17_ID, :P70_ID"}}},
		},
	}
	refs := builder.References(app, target)

	want := []string{
		"page 1 parent_page", "page 2 column link", "page 3 button", "page 4 dynamic action",
		"page 5 clear_state", "page 5 process sql", "page 6 region source", "page 6 validation", "page 6 computation",
		"nav to7", "lov lov_sql", "print template card",
	}
	count := map[string]int{}
	for _, r := range refs {
		if r.Where == "" || r.File == "" {
			t.Errorf("incomplete reference %+v", r)
		}
		count[r.File+"|"+r.Where]++
	}
	if len(refs) != len(want) {
		t.Fatalf("got %d references, want %d: %+v", len(refs), len(want), refs)
	}
	kinds := map[string]bool{}
	for _, r := range refs {
		kinds[r.Where] = true
	}
	for _, w := range want {
		found := false
		for _, r := range refs {
			if r.Where == w {
				found = true
			}
		}
		if !found {
			t.Errorf("missing reference %q in %+v", w, refs)
		}
	}
	for k, n := range count {
		if n != 1 {
			t.Errorf("%s reported %d times", k, n)
		}
	}
}

// The app's home page is a reference too: deleting or renumbering it breaks
// the landing page after login.
func TestReferencesHomePage(t *testing.T) {
	app := &meta.App{HomePage: 3, Pages: map[int]*meta.Page{3: {No: 3, Alias: "home"}, 4: {No: 4, Alias: "other"}}}
	refs := builder.References(app, 3)
	if len(refs) != 1 || refs[0] != (builder.Reference{File: "app.yaml", Where: "home_page"}) {
		t.Fatalf("home page refs %+v", refs)
	}
	if refs := builder.References(app, 4); len(refs) != 0 {
		t.Fatalf("other page refs %+v", refs)
	}
}
