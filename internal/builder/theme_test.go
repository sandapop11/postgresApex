package builder_test

import (
	"strings"
	"testing"
)

func TestSaveTheme(t *testing.T) {
	s := newSession(t)
	s.putStatic("app", "logo.png", "x")
	app := s.mustCall("GET", "app", nil)
	theme := map[string]any{
		"primary_color": "#0b7285", "color_scheme": "dark",
		"header": map[string]any{"logo": "#APP_FILES#logo.png", "background": "#0b7285", "color": "#ffffff"},
		"nav":    map[string]any{"layout": "top", "show_icons": true},
		"footer": map[string]any{"text": "(c) {year} Acme"},
	}
	s.mustCall("PUT", "app/theme", map[string]any{"name": "Acme orders", "theme": theme, "base_hash": app["app_hash"]})

	app = s.mustCall("GET", "app", nil)
	if app["name"] != "Acme orders" {
		t.Errorf("name %v", app["name"])
	}
	th, _ := app["theme"].(map[string]any)
	nav, _ := th["nav"].(map[string]any)
	if th["primary_color"] != "#0b7285" || nav["layout"] != "top" {
		t.Fatalf("theme %v", th)
	}
	yml := string(s.file("app.yaml"))
	for _, want := range []string{"name: Acme orders", "theme:", "layout: top", "logo: '#APP_FILES#logo.png'"} {
		if !strings.Contains(yml, want) {
			t.Errorf("app.yaml lacks %q:\n%s", want, yml)
		}
	}
	// The logo blocks deleting its file.
	if st, out := s.call("DELETE", "static/app/logo.png", nil); st != 409 {
		t.Fatalf("delete logo: %d %v", st, out)
	}

	// Invalid values and an empty name are rejected; a stale hash conflicts.
	if st, out := s.call("PUT", "app/theme", map[string]any{"name": "x", "theme": map[string]any{"radius": "huge"}, "base_hash": app["app_hash"]}); st != 422 || !strings.Contains(out["error"].(string), "radius") {
		t.Fatalf("bad radius: %d %v", st, out)
	}
	if st, out := s.call("PUT", "app/theme", map[string]any{"name": "  ", "theme": map[string]any{}, "base_hash": app["app_hash"]}); st != 422 {
		t.Fatalf("empty name: %d %v", st, out)
	}
	if st, _ := s.call("PUT", "app/theme", map[string]any{"name": "x", "theme": map[string]any{}, "base_hash": "stale"}); st != 409 {
		t.Fatalf("stale: %d", st)
	}
}
