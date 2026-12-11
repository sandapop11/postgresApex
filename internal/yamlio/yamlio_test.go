package yamlio_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"apx/internal/db/testdb"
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
