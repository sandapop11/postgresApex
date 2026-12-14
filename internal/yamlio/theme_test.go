package yamlio_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"apx/internal/meta"
	"apx/internal/yamlio"
)

const themeYAML = `id: 200
alias: x
name: Acme orders
theme:
  primary_color: "#0b7285"
  color_scheme: dark
  radius: md
  font_family: "Inter, sans-serif"
  header:
    logo: "#APP_FILES#img/logo.png"
    hide_name: true
    background: "#0b7285"
    color: "#fff"
  nav:
    layout: top
    width: 200
    background: "#f1f3f5"
    show_icons: true
  footer:
    text: "(c) {year} Acme"
    color: "#868e96"
`

func TestThemeRoundTrip(t *testing.T) {
	ctx := context.Background()
	tdb := setup(t)
	dir := writeApp(t, "no: 1\n")
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte(themeYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{"static/img/logo.png": "png"})
	want, err := yamlio.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want.Theme.Nav.Layout != "top" || !want.Theme.Header.HideName || want.Theme.Footer.Text == "" {
		t.Fatalf("theme not parsed: %+v", want.Theme)
	}
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", dir); err != nil {
		t.Fatal(err)
	}
	loaded, err := meta.LoadApp(ctx, tdb.Admin, "demo", 200)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want.Theme, loaded.Theme) {
		t.Fatalf("loaded theme\nwant %+v\ngot  %+v", want.Theme, loaded.Theme)
	}
	out := t.TempDir()
	if err := yamlio.ExportDir(ctx, tdb.Admin, "demo", 200, out); err != nil {
		t.Fatal(err)
	}
	got, err := yamlio.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want.Theme, got.Theme) {
		t.Fatalf("exported theme\nwant %+v\ngot  %+v", want.Theme, got.Theme)
	}
}

func TestEmptyThemeNotExported(t *testing.T) {
	ctx := context.Background()
	tdb := setup(t)
	dir := writeApp(t, "no: 1\n")
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte("id: 200\nalias: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", dir); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := yamlio.ExportDir(ctx, tdb.Admin, "demo", 200, out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "app.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "theme") {
		t.Fatalf("empty theme exported:\n%s", b)
	}
}

func TestThemeValidated(t *testing.T) {
	ok := []meta.Theme{
		{},
		{PrimaryColor: "teal"},
		{PrimaryColor: "#abc", ColorScheme: "auto", Radius: "xl"},
		{Nav: meta.ThemeNav{Layout: "none"}},
		{Nav: meta.ThemeNav{Width: 160}},
		{Header: meta.ThemeHeader{Logo: "https://cdn.example.com/l.svg"}},
	}
	for _, th := range ok {
		if err := yamlio.Validate(&meta.App{ID: 1, Pages: map[int]*meta.Page{}, Theme: th}); err != nil {
			t.Errorf("%+v rejected: %v", th, err)
		}
	}
	bad := map[string]meta.Theme{
		"primary_color":     {PrimaryColor: "purple-ish"},
		"color_scheme":      {ColorScheme: "night"},
		"radius":            {Radius: "huge"},
		"nav.layout":        {Nav: meta.ThemeNav{Layout: "left"}},
		"nav.width":         {Nav: meta.ThemeNav{Width: 1000}},
		"header.background": {Header: meta.ThemeHeader{Background: "red; x: y"}},
		"footer.color":      {Footer: meta.ThemeFooter{Color: "url(x)"}},
		"header.logo":       {Header: meta.ThemeHeader{Logo: "logo.png"}},
	}
	for field, th := range bad {
		err := yamlio.Validate(&meta.App{ID: 1, Pages: map[int]*meta.Page{}, Theme: th})
		if err == nil || !strings.Contains(err.Error(), "theme: "+field) {
			t.Errorf("%s: err = %v", field, err)
		}
	}
}
