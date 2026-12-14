package staticfile_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"apx/internal/db/testdb"
	"apx/internal/staticfile"

	"github.com/jackc/pgx/v5"
)

func mk(t *testing.T, p, data string) staticfile.File {
	t.Helper()
	f, err := staticfile.New(p, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func setupWS(t *testing.T) (*testdb.DB, int64) {
	t.Helper()
	tdb := testdb.New(t)
	var id int64
	if err := tdb.Admin.QueryRow(context.Background(),
		"insert into apx.workspace(name, schema_name) values ('demo', 'ws_demo') returning id").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return tdb, id
}

func replace(t *testing.T, tdb *testdb.DB, ws int64, app int, files ...staticfile.File) {
	t.Helper()
	ctx := context.Background()
	if err := pgx.BeginFunc(ctx, tdb.Admin, func(tx pgx.Tx) error {
		return staticfile.Replace(ctx, tx, ws, app, files)
	}); err != nil {
		t.Fatal(err)
	}
}

func stamps(t *testing.T, tdb *testdb.DB) map[string]time.Time {
	t.Helper()
	rows, err := tdb.Admin.Query(context.Background(), "select path, updated_at from apx.static_file")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	m := map[string]time.Time{}
	for rows.Next() {
		var p string
		var ts time.Time
		if err := rows.Scan(&p, &ts); err != nil {
			t.Fatal(err)
		}
		m[p] = ts
	}
	return m
}

func TestReplaceSkipsUnchanged(t *testing.T) {
	tdb, ws := setupWS(t)
	replace(t, tdb, ws, 0, mk(t, "a.css", "a"), mk(t, "b.png", "b1"))
	before := stamps(t, tdb)
	time.Sleep(20 * time.Millisecond)
	replace(t, tdb, ws, 0, mk(t, "a.css", "a"), mk(t, "b.png", "b2"))
	after := stamps(t, tdb)
	if !after["a.css"].Equal(before["a.css"]) {
		t.Fatal("a.css rewritten")
	}
	if !after["b.png"].After(before["b.png"]) {
		t.Fatal("b.png not rewritten")
	}
	files, err := staticfile.Load(context.Background(), tdb.Admin, ws, 0)
	if err != nil || len(files) != 2 || string(files[1].Data) != "b2" {
		t.Fatalf("%v %+v", err, files)
	}
	replace(t, tdb, ws, 0)
	if n := len(stamps(t, tdb)); n != 0 {
		t.Fatalf("%d rows left", n)
	}
}

func TestScopesIsolated(t *testing.T) {
	tdb, ws := setupWS(t)
	ctx := context.Background()
	if _, err := tdb.Admin.Exec(ctx, "insert into apx.app(id, workspace_id, alias, name) values (100, $1, 'x', 'x')", ws); err != nil {
		t.Fatal(err)
	}
	replace(t, tdb, ws, 0, mk(t, "x.css", "ws"))
	replace(t, tdb, ws, 100, mk(t, "x.css", "app"))
	for _, app := range []int{0, 100} {
		m, err := staticfile.Metas(ctx, tdb.Admin, ws, app)
		if err != nil || len(m) != 1 || m[0].Path != "x.css" {
			t.Fatalf("app %d: %v %+v", app, err, m)
		}
	}
}

// A workspace import that breaks both a css_files and a js_files reference
// always reports css_files first (lists are checked in a fixed order).
func TestImportWorkspaceRefErrorOrderStable(t *testing.T) {
	tdb, ws := setupWS(t)
	ctx := context.Background()
	if _, err := tdb.Admin.Exec(ctx, `insert into apx.app(id, workspace_id, alias, name, css_files, js_files)
		values (100, $1, 'x', 'x', '["#WORKSPACE_FILES#a.css"]', '["#WORKSPACE_FILES#b.js"]')`, ws); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		err := staticfile.ImportWorkspace(ctx, tdb.Admin, "demo", nil)
		if err == nil || !strings.Contains(err.Error(), "css_files[0]") {
			t.Fatalf("try %d: %v", i, err)
		}
	}
}
