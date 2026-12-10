package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"apx/internal/meta"
	"apx/internal/runtime"
)

func TestJSONFormSchema(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	ctx := context.Background()

	// Request items bind (accept rule) but are not saved to session state.
	sc, ui, err := f.eng.JSONFormSchema(ctx, s, 100, 9, "jf", map[string]string{"P9_TITLE": "Hello"})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(sc, &got); err != nil || got["title"] != "Hello" || got["type"] != "object" {
		t.Fatalf("schema %s (%v)", sc, err)
	}
	if !strings.Contains(string(ui), "ui:autofocus") {
		t.Fatalf("ui_schema %s", ui)
	}
	if st := f.sessionState(s); st["P9_TITLE"] != "" {
		t.Fatalf("bind item leaked into session state: %v", st)
	}

	// Invisible (condition false), unknown regions: not found.
	for _, id := range []string{"jf_hidden", "nope"} {
		if _, _, err := f.eng.JSONFormSchema(ctx, s, 100, 9, id, nil); !errors.Is(err, meta.ErrNotFound) {
			t.Errorf("%s: err %v, want ErrNotFound", id, err)
		}
	}
	// A client-supplied item that makes the condition true does not reveal it:
	// visibility is evaluated on session state.
	if _, _, err := f.eng.JSONFormSchema(ctx, s, 100, 9, "jf_hidden", map[string]string{"P9_TITLE": "zzz"}); !errors.Is(err, meta.ErrNotFound) {
		t.Errorf("client item changed visibility: %v", err)
	}
	// Missing schema_sql: 400. Zero rows: 404.
	_, _, err = f.eng.JSONFormSchema(ctx, s, 100, 9, "jf_nosql", nil)
	if status, _, _ := runtime.UserError(err, false); status != http.StatusBadRequest {
		t.Errorf("no schema_sql: %d (%v)", status, err)
	}
	if _, _, err = f.eng.JSONFormSchema(ctx, s, 100, 9, "jf_empty", nil); !errors.Is(err, meta.ErrNotFound) {
		t.Errorf("zero rows: %v", err)
	}
	// A NULL or non-object schema: 400 (the client cannot render it).
	for _, id := range []string{"jf_null", "jf_array"} {
		_, _, err = f.eng.JSONFormSchema(ctx, s, 100, 9, id, nil)
		if status, _, _ := runtime.UserError(err, false); status != http.StatusBadRequest {
			t.Errorf("%s: %d (%v)", id, status, err)
		}
	}
}

// schema_sql (like report SQL) never reaches the client.
func TestClientPageOmitsSchemaSQL(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	p, err := f.eng.RenderPage(context.Background(), s, 100, 9, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(p)
	if strings.Contains(string(b), "schema_sql") || strings.Contains(string(b), "jsonb_build_object") {
		t.Fatalf("schema_sql leaked: %s", b)
	}
	if !strings.Contains(string(b), `"item":"P9_DATA"`) {
		t.Fatalf("item setting missing: %s", b)
	}
}
