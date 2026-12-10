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
