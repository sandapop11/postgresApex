package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"apx/internal/runtime"
)

func regionIDs(p *runtime.ClientPage) []string {
	var ids []string
	for _, r := range p.Regions {
		ids = append(ids, r.StaticID)
	}
	return ids
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestRenderFormFetch(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	p, err := f.eng.RenderPage(context.Background(), s, 100, 2, map[string]string{"P2_ID": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Values["P2_NAME"] != "Alpha" {
		t.Fatalf("P2_NAME = %q, values %v", p.Values["P2_NAME"], p.Values)
	}
	if p.Values["P2_KARAT"] != "22" {
		t.Fatalf("default value not applied: %q", p.Values["P2_KARAT"])
	}
	if p.Values["P2_LOADED_BY"] != "viewer via 1" {
		t.Fatalf("load computation: %q", p.Values["P2_LOADED_BY"])
	}
	if st := f.sessionState(s); st["P2_NAME"] != "Alpha" || st["P2_ID"] != "1" {
		t.Fatalf("session state %v", st)
	}
	if len(p.Breadcrumb) != 2 || p.Breadcrumb[0].PageNo != 1 || p.Breadcrumb[1].Title != "Detail" {
		t.Fatalf("breadcrumb %+v", p.Breadcrumb)
	}
	var karat *runtime.ClientItem
	for i := range p.Items {
		if p.Items[i].Name == "P2_KARAT" {
			karat = &p.Items[i]
		}
	}
	if karat == nil || len(karat.LOV) != 2 || karat.LOV[1].Return != "24" {
		t.Fatalf("static LOV not attached: %+v", karat)
	}
	if karat.ColSpan != 4 || !karat.NewRow {
		t.Fatalf("ClientItem layout = %d/%v, want 4/true", karat.ColSpan, karat.NewRow)
	}
	if karat.Position != "top_left" {
		t.Fatalf("ClientItem position = %q, want top_left", karat.Position)
	}
}

func TestRenderPermissions(t *testing.T) {
	f := newFixture(t)
	viewer := f.login("viewer")
	p, err := f.eng.RenderPage(context.Background(), viewer, 100, 2, map[string]string{"P2_ID": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if has(regionIDs(p), "costs") {
		t.Fatal("viewer sees region costs")
	}
	for _, r := range p.Regions {
		if r.StaticID == "list" {
			for _, c := range r.Columns {
				if c.Name == "secret" {
					t.Fatal("viewer sees column secret")
				}
			}
		}
	}
	for _, it := range p.Items {
		if it.Name == "P2_SECRET" {
			t.Fatal("viewer sees item P2_SECRET")
		}
	}
	if _, ok := p.Values["P2_SECRET"]; ok {
		t.Fatal("viewer receives P2_SECRET value")
	}

	boss := f.login("boss", "CostPrice_View")
	p, err = f.eng.RenderPage(context.Background(), boss, 100, 2, map[string]string{"P2_ID": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if !has(regionIDs(p), "costs") || p.Values["P2_SECRET"] != "10.50" {
		t.Fatalf("boss: regions %v secret %q", regionIDs(p), p.Values["P2_SECRET"])
	}

	if _, err := f.eng.RenderPage(context.Background(), viewer, 100, 3, nil); !errors.Is(err, runtime.ErrForbidden) {
		t.Fatalf("page 3 without Admin: %v", err)
	}
}

func TestRenderConditions(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	p, err := f.eng.RenderPage(context.Background(), s, 100, 2, map[string]string{"P2_ID": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if has(regionIDs(p), "empty_state") {
		t.Fatal("empty_state shown although P2_ID is set")
	}
	p, err = f.eng.RenderPage(context.Background(), s, 100, 2, map[string]string{"P2_ID": "", "clear": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if !has(regionIDs(p), "empty_state") {
		t.Fatalf("empty_state missing with P2_ID empty: %v (values %v)", regionIDs(p), p.Values)
	}
}

func TestRenderNoSQLLeak(t *testing.T) {
	f := newFixture(t)
	s := f.login("boss", "CostPrice_View")
	p, err := f.eng.RenderPage(context.Background(), s, 100, 2, map[string]string{"P2_ID": "1"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(p)
	// item type "select" is legitimate; look for real SQL fragments.
	for _, frag := range []string{"select id", " from ", "apx_api", "coalesce("} {
		if strings.Contains(strings.ToLower(string(b)), frag) {
			t.Fatalf("client page leaks SQL (%q): %s", frag, b)
		}
	}
}

func TestRenderIgnoresForeignParams(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	p, err := f.eng.RenderPage(context.Background(), s, 100, 2,
		map[string]string{"P2_ID": "1", "P9_OTHER": "1", "P2_SECRET": "999"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.Values["P9_OTHER"]; ok {
		t.Fatal("foreign item in values")
	}
	st := f.sessionState(s)
	if _, ok := st["P9_OTHER"]; ok {
		t.Fatal("foreign item saved to session state")
	}
	if _, ok := st["P2_SECRET"]; ok {
		t.Fatal("unauthorized item saved to session state")
	}
}

func TestRenderNotFound(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	if _, err := f.eng.RenderPage(context.Background(), s, 100, 99, nil); err == nil {
		t.Fatal("want error for missing page")
	}
	if _, err := f.eng.RenderPage(context.Background(), s, 100, 2, map[string]string{"P2_ID": "42"}); err == nil {
		t.Fatal("want error for missing row")
	}
}

// DA action settings keep source (set_value js|process needs it on the
// client) but never carry SQL.
func TestRenderDAActionSettings(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	p, err := f.eng.RenderPage(context.Background(), s, 100, 6, nil)
	if err != nil {
		t.Fatal(err)
	}
	var da *runtime.ClientDA
	for i := range p.DynamicActions {
		if p.DynamicActions[i].StaticID == "da_fill" {
			da = &p.DynamicActions[i]
		}
	}
	if da == nil || len(da.Actions) != 2 {
		t.Fatalf("da_fill missing: %+v", p.DynamicActions)
	}
	if got := da.Actions[0].Settings["source"]; got != "js" {
		t.Fatalf("action 1 source = %v, settings %v", got, da.Actions[0].Settings)
	}
	if got := da.Actions[1].Settings["source"]; got != "process" {
		t.Fatalf("action 2 source = %v, settings %v", got, da.Actions[1].Settings)
	}
	if _, ok := da.Actions[1].Settings["sql"]; ok {
		t.Fatalf("action sql leaked: %v", da.Actions[1].Settings)
	}
	b, _ := json.Marshal(p)
	if strings.Contains(string(b), "da_secret_sql") {
		t.Fatalf("DA sql leaked: %s", b)
	}
}
