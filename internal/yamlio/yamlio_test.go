package yamlio_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"apx/internal/db/testdb"
	"apx/internal/meta"
	"apx/internal/staticfile"
	"apx/internal/yamlio"
)

func setup(t *testing.T) *testdb.DB {
	t.Helper()
	tdb := testdb.New(t)
	if _, err := tdb.Admin.Exec(context.Background(),
		"insert into apx.workspace(name, schema_name) values ('demo', 'ws_demo')"); err != nil {
		t.Fatal(err)
	}
	return tdb
}

func TestRoundTrip(t *testing.T) {
	ctx := context.Background()
	tdb := setup(t)

	appID, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", "testdata/app1")
	if err != nil {
		t.Fatal(err)
	}
	if appID != 100 {
		t.Fatalf("appID = %d", appID)
	}

	out := t.TempDir()
	if err := yamlio.ExportDir(ctx, tdb.Admin, "demo", 100, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "pages", "p00001-home.yaml")); err != nil {
		t.Fatalf("expected page file: %v", err)
	}

	want, err := yamlio.ReadDir("testdata/app1")
	if err != nil {
		t.Fatal(err)
	}
	got, err := yamlio.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("round trip mismatch\nwant: %+v\ngot:  %+v", want.Pages[1], got.Pages[1])
	}
}

func TestEscapeDefaultsTrue(t *testing.T) {
	ctx := context.Background()
	tdb := setup(t)
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", "testdata/app1"); err != nil {
		t.Fatal(err)
	}
	var esc bool
	if err := tdb.Admin.QueryRow(ctx,
		"select escape from apx.region_column where app_id = 100 and name = 'customer_name'").Scan(&esc); err != nil {
		t.Fatal(err)
	}
	if !esc {
		t.Fatal("column without escape: key must default to escape=true")
	}
}

func TestImportReplaces(t *testing.T) {
	ctx := context.Background()
	tdb := setup(t)
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", "testdata/app1"); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	copyDir(t, "testdata/app1", dir)
	page := filepath.Join(dir, "pages", "p00001-home.yaml")
	b, _ := os.ReadFile(page)
	// Drop the "welcome" region (first region entry, up to the next "  - static_id").
	s := string(b)
	start := strings.Index(s, "  - static_id: welcome")
	end := strings.Index(s, "  - static_id: orders")
	if start < 0 || end < 0 {
		t.Fatal("fixture changed")
	}
	if err := os.WriteFile(page, []byte(s[:start]+s[end:]), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", dir); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tdb.Admin.QueryRow(ctx,
		"select count(*) from apx.region where app_id = 100 and static_id = 'welcome'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("welcome region still present after re-import")
	}
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// writeApp writes a one-page app directory with the given page YAML.
func writeApp(t *testing.T, page string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte("id: 200\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pages", "p00001-x.yaml"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Minor: a page alias becomes part of an export file name; reject path
// separators and "..".
func TestAliasValidated(t *testing.T) {
	ctx := context.Background()
	for _, alias := range []string{"../evil", `..\evil`, "a/b", "..", "x y"} {
		if _, err := yamlio.ReadDir(writeApp(t, "no: 1\nalias: '"+alias+"'\n")); err == nil {
			t.Errorf("alias %q accepted by import", alias)
		}
	}
	if _, err := yamlio.ReadDir(writeApp(t, "no: 1\nalias: order-list_2\n")); err != nil {
		t.Fatalf("valid alias: %v", err)
	}

	// Export refuses an alias written to the database by other means.
	tdb := setup(t)
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", "testdata/app1"); err != nil {
		t.Fatal(err)
	}
	if _, err := tdb.Admin.Exec(ctx, "update apx.page set alias = '../../escaped' where app_id = 100"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "a", "b")
	if err := yamlio.ExportDir(ctx, tdb.Admin, "demo", 100, out); err == nil {
		t.Fatal("export accepted alias ../../escaped")
	}
	if _, err := os.Stat(filepath.Join(out, "..", "..", "escaped.yaml")); err == nil {
		t.Fatal("file written outside the export dir")
	}
}

// Minor: page items may not shadow built-in items.
func TestBuiltinItemNamesRejected(t *testing.T) {
	for _, name := range []string{"APP_USER", "app_id", "App_Page_Id", "APP_SESSION"} {
		page := "no: 1\nitems:\n  - {name: " + name + ", type: text}\n"
		if _, err := yamlio.ReadDir(writeApp(t, page)); err == nil {
			t.Errorf("item %s accepted", name)
		}
	}
}

func TestItemLayoutRoundTrip(t *testing.T) {
	ctx := context.Background()
	tdb := setup(t)
	page := "no: 1\nitems:\n  - {name: P1_A, type: text, col_span: 4, new_row: true}\n  - {name: P1_B, type: text}\n"
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", writeApp(t, page)); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := yamlio.ExportDir(ctx, tdb.Admin, "demo", 200, out); err != nil {
		t.Fatal(err)
	}
	app, err := yamlio.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	items := app.Pages[1].Items
	if items[0].ColSpan != 4 || !items[0].NewRow {
		t.Fatalf("item A = %+v", items[0])
	}
	if items[1].ColSpan != 0 || items[1].NewRow {
		t.Fatalf("item B = %+v", items[1])
	}
	files, _ := filepath.Glob(filepath.Join(out, "pages", "*.yaml"))
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), "col_span"); n != 1 {
		t.Fatalf("col_span appears %d times in export, want 1:\n%s", n, raw)
	}
	if n := strings.Count(string(raw), "new_row"); n != 1 {
		t.Fatalf("new_row appears %d times in export, want 1:\n%s", n, raw)
	}
}

func TestItemColSpanRange(t *testing.T) {
	for _, v := range []string{"13", "-1"} {
		page := "no: 1\nitems:\n  - {name: P1_A, type: text, col_span: " + v + "}\n"
		_, err := yamlio.ReadDir(writeApp(t, page))
		if err == nil || !strings.Contains(err.Error(), "col_span") {
			t.Errorf("col_span %s: err = %v", v, err)
		}
	}
}

func TestReadFSPageFiles(t *testing.T) {
	fsys := fstest.MapFS{
		"app.yaml":                         {Data: []byte("id: 5\nname: X\n")},
		"pages/p00007-craftsmen form.yaml": {Data: []byte("no: 7\nalias: craftsman-form\n")},
	}
	l, err := yamlio.ReadFS(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.PageFiles[7]; got != "pages/p00007-craftsmen form.yaml" {
		t.Fatalf("PageFiles[7] = %q", got)
	}
	if l.App.Pages[7] == nil {
		t.Fatal("page 7 not parsed")
	}
}

func TestImportAppBuilderRules(t *testing.T) {
	ctx := context.Background()
	tdb := setup(t)
	// A workspace row is enough for ImportApp; inserting it directly avoids
	// creating the cluster-global role ws_builder, which could collide with
	// concurrently running test packages.
	if _, err := tdb.Admin.Exec(ctx,
		"insert into apx.workspace(name, schema_name) values ('builder', 'ws_builder')"); err != nil {
		t.Fatal(err)
	}

	reserved := &meta.App{ID: yamlio.BuilderAppID, Name: "B", Pages: map[int]*meta.Page{}}
	err := yamlio.ImportApp(ctx, tdb.Admin, "demo", reserved)
	if err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("reserved id: err = %v", err)
	}

	withRegion := func(id int) *meta.App {
		return &meta.App{ID: id, Name: "B", Pages: map[int]*meta.Page{
			1: {No: 1, Regions: []meta.Region{{StaticID: "r", Type: "builder_page_list"}}},
		}}
	}
	err = yamlio.ImportApp(ctx, tdb.Admin, "demo", withRegion(101))
	if err == nil || !strings.Contains(err.Error(), "builder_") {
		t.Fatalf("builder_ region: err = %v", err)
	}

	app := withRegion(yamlio.BuilderAppID)
	if err := yamlio.ImportApp(ctx, tdb.Admin, yamlio.BuilderWorkspace, app); err != nil {
		t.Fatalf("builder workspace: %v", err)
	}
}

func TestEncodePageMatchesExport(t *testing.T) {
	ctx := context.Background()
	tdb := setup(t)
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", "testdata/app1"); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := yamlio.ExportDir(ctx, tdb.Admin, "demo", 100, out); err != nil {
		t.Fatal(err)
	}
	l, err := yamlio.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	p := l.Pages[1]
	got, err := yamlio.EncodePage(p)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(yamlio.PageFileName(p))))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("EncodePage differs from exported file:\n%s\n---\n%s", got, want)
	}
}

func TestStaticFieldsRoundTrip(t *testing.T) {
	ctx := context.Background()
	tdb := setup(t)
	dir := writeApp(t, `no: 1
css_files: ["https://cdn.example.com/p.css"]
js_files: ["https://cdn.example.com/p.js"]
css: ".p{color:red}"
js: "console.log(1)"
js_onload: "console.log('show')"
`)
	appYAML := "id: 200\nalias: x\ncss: \"a{b:c}\"\njs: \"var a=1\"\n" +
		"css_files: [\"https://cdn.example.com/a.css\", \"https://cdn.example.com/b.css\"]\n" +
		"js_files: [\"https://cdn.example.com/a.js\"]\n"
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte(appYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	want, err := yamlio.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", dir); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := yamlio.ExportDir(ctx, tdb.Admin, "demo", 200, out); err != nil {
		t.Fatal(err)
	}
	got, err := yamlio.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if want.CSS == "" || len(want.CSSFiles) != 2 || len(want.JSFiles) != 1 || want.JS == "" {
		t.Fatalf("app fields not parsed: %+v", want)
	}
	if want.CSS != got.CSS || want.JS != got.JS ||
		!reflect.DeepEqual(want.CSSFiles, got.CSSFiles) || !reflect.DeepEqual(want.JSFiles, got.JSFiles) {
		t.Fatalf("app mismatch\nwant: %+v\ngot:  %+v", want, got)
	}
	wp, gp := want.Pages[1], got.Pages[1]
	if wp.JSOnload == "" || wp.CSS == "" || wp.JS == "" ||
		wp.CSS != gp.CSS || wp.JS != gp.JS || wp.JSOnload != gp.JSOnload ||
		!reflect.DeepEqual(wp.CSSFiles, gp.CSSFiles) || !reflect.DeepEqual(wp.JSFiles, gp.JSFiles) {
		t.Fatalf("page mismatch\nwant: %+v\ngot:  %+v", wp, gp)
	}
}

func TestFileListEntryValidated(t *testing.T) {
	dir := writeApp(t, "no: 1\n")
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"),
		[]byte("id: 200\nalias: x\ncss_files: [\"#APP_FILES#a.css\", \"app.css\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app, err := yamlio.ReadDir(dir)
	if err == nil {
		err = yamlio.Validate(app)
	}
	if err == nil || !strings.Contains(err.Error(), "css_files[1]") {
		t.Fatalf("app: err = %v", err)
	}
	for _, e := range []string{"#APP_FILES#a.css", "#WORKSPACE_FILES#b/c.js", "https://x.example/y.js"} {
		a := &meta.App{ID: 1, Pages: map[int]*meta.Page{}, CSSFiles: []string{e}}
		if err := yamlio.Validate(a); err != nil {
			t.Errorf("entry %q rejected: %v", e, err)
		}
	}
	p := &meta.App{ID: 1, Pages: map[int]*meta.Page{3: {No: 3, JSFiles: []string{"http://x/y.js"}}}}
	if err := yamlio.Validate(p); err == nil || !strings.Contains(err.Error(), "page 3: js_files[0]") {
		t.Fatalf("page: err = %v", err)
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, c := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestImportDirStatic(t *testing.T) {
	ctx := context.Background()
	tdb := setup(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"app.yaml":            "id: 200\ncss_files: [\"#APP_FILES#app.css\"]\n",
		"static/img/logo.png": "PNGDATA",
		"static/app.css":      "a{b:c}",
		"static/.DS_Store":    "junk",
	})
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", dir); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := yamlio.ExportDir(ctx, tdb.Admin, "demo", 200, out); err != nil {
		t.Fatal(err)
	}
	want, err := staticfile.ReadDir(os.DirFS(dir), "static")
	if err != nil {
		t.Fatal(err)
	}
	got, err := staticfile.ReadDir(os.DirFS(out), "static")
	if err != nil {
		t.Fatal(err)
	}
	if len(want) != 2 || !reflect.DeepEqual(want, got) {
		t.Fatalf("want %+v\ngot  %+v", want, got)
	}
}

func TestMissingFileRefFails(t *testing.T) {
	ctx := context.Background()
	tdb := setup(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"app.yaml": "id: 200\nname: v1\n", "static/a.css": "a"})
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", dir); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{
		"app.yaml":     "id: 200\nname: v2\njs_files: [\"#APP_FILES#nope.js\"]\n",
		"static/b.css": "b",
	})
	_, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", dir)
	if err == nil || !strings.Contains(err.Error(), "no such app file") {
		t.Fatalf("%v", err)
	}
	var name string
	if err := tdb.Admin.QueryRow(ctx, "select name from apx.app where id = 200").Scan(&name); err != nil || name != "v1" {
		t.Fatalf("%q %v", name, err)
	}
	var n int
	if err := tdb.Admin.QueryRow(ctx, "select count(*) from apx.static_file where path = 'b.css'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("b.css stored: %d %v", n, err)
	}

	// Page entry message shape.
	writeFiles(t, dir, map[string]string{
		"app.yaml":            "id: 200\n",
		"pages/p00002-x.yaml": "no: 2\ncss_files: [\"#APP_FILES#x.css\"]\n",
	})
	_, err = yamlio.ImportDir(ctx, tdb.Admin, "demo", dir)
	if err == nil || !strings.Contains(err.Error(), "page 2: css_files[0]: #APP_FILES#x.css: no such app file") {
		t.Fatalf("%v", err)
	}
}

func TestWorkspaceFileRefChecked(t *testing.T) {
	ctx := context.Background()
	tdb := setup(t)
	brand, err := staticfile.New("brand.css", []byte("b{}"))
	if err != nil {
		t.Fatal(err)
	}
	if err := staticfile.ImportWorkspace(ctx, tdb.Admin, "demo", []staticfile.File{brand}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"app.yaml": "id: 200\ncss_files: [\"#WORKSPACE_FILES#brand.css\"]\n"})
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", dir); err != nil {
		t.Fatal(err)
	}
	err = staticfile.ImportWorkspace(ctx, tdb.Admin, "demo", nil)
	if err == nil || !strings.Contains(err.Error(), "app 200") || !strings.Contains(err.Error(), "brand.css") {
		t.Fatalf("%v", err)
	}
	var n int
	if err := tdb.Admin.QueryRow(ctx, "select count(*) from apx.static_file").Scan(&n); err != nil || n != 1 {
		t.Fatalf("rollback failed: %d %v", n, err)
	}
	if err := staticfile.ImportWorkspace(ctx, tdb.Admin, "demo", []staticfile.File{brand}); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := staticfile.ExportWorkspace(ctx, tdb.Admin, "demo", out); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(out, "brand.css")); err != nil || string(b) != "b{}" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestSlotPositionRoundTrip(t *testing.T) {
	ctx := context.Background()
	tdb := setup(t)
	page := "no: 1\nregions:\n  - {static_id: r, type: report}\n" +
		"items:\n  - {name: P1_A, type: text, region_static_id: r, position: top_left}\n  - {name: P1_B, type: text, region_static_id: r}\n" +
		"buttons:\n  - {static_id: ADD, region_static_id: r, position: top_right}\n  - {static_id: OK, region_static_id: r}\n"
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, "demo", writeApp(t, page)); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := yamlio.ExportDir(ctx, tdb.Admin, "demo", 200, out); err != nil {
		t.Fatal(err)
	}
	app, err := yamlio.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	p := app.Pages[1]
	if p.Items[0].Position != "top_left" || p.Items[1].Position != "" {
		t.Fatalf("items = %+v", p.Items)
	}
	if p.Buttons[0].Position != "top_right" || p.Buttons[1].Position != "" {
		t.Fatalf("buttons = %+v", p.Buttons)
	}
	files, _ := filepath.Glob(filepath.Join(out, "pages", "*.yaml"))
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), "position"); n != 2 {
		t.Fatalf("position appears %d times in export, want 2:\n%s", n, raw)
	}
}

func TestSlotPositionValidated(t *testing.T) {
	for _, page := range []string{
		"no: 1\nitems:\n  - {name: P1_A, type: text, position: middle}\n",
		"no: 1\nbuttons:\n  - {static_id: OK, position: top}\n",
	} {
		_, err := yamlio.ReadDir(writeApp(t, page))
		if err == nil || !strings.Contains(err.Error(), "position") {
			t.Errorf("%q: err = %v", page, err)
		}
	}
}
