package sqlbind_test

import (
	"context"
	"reflect"
	"testing"

	"apx/internal/db/testdb"
	"apx/internal/sqlbind"
	"apx/internal/workspace"
	"apx/internal/wstx"

	"github.com/jackc/pgx/v5"
)

func TestTranslate(t *testing.T) {
	cases := []struct {
		in, out string
		names   []string
	}{
		{"select * from t where a = :p1_x and b = :P1_X",
			"select * from t where a = $1 and b = $1", []string{"P1_X"}},
		{"select ':P1_X', x::int, $$:Y$$ from t -- :Z",
			"select ':P1_X', x::int, $$:Y$$ from t -- :Z", nil},
		{"select :A, :B, :A", "select $1, $2, $1", []string{"A", "B"}},
		{"select 'it''s :X', E'\\' :Y', \":Z\" from t /* :W */ where c = :ID",
			"select 'it''s :X', E'\\' :Y', \":Z\" from t /* :W */ where c = $1", []string{"ID"}},
		{"select $fn$ :X $fn$, :P1_ID::int", "select $fn$ :X $fn$, $1::int", []string{"P1_ID"}},
		{"select a[1:2] from t", "select a[1:2] from t", nil},
	}
	for _, c := range cases {
		out, names, err := sqlbind.Translate(c.in)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if out != c.out {
			t.Errorf("Translate(%q)\n got %q\nwant %q", c.in, out, c.out)
		}
		if len(names) != 0 || len(c.names) != 0 {
			if !reflect.DeepEqual(names, c.names) {
				t.Errorf("Translate(%q) names = %v, want %v", c.in, names, c.names)
			}
		}
	}
}

func TestTranslateUnterminated(t *testing.T) {
	if _, _, err := sqlbind.Translate("select 'oops"); err == nil {
		t.Fatal("want error for unterminated string")
	}
}

func TestArgs(t *testing.T) {
	vals := map[string]string{"A": "1", "B": ""}
	args := sqlbind.Args([]string{"A", "B", "C"}, func(n string) (string, bool) {
		v, ok := vals[n]
		return v, ok
	})
	if args[0] == nil || args[1] != nil || args[2] != nil {
		t.Fatalf("args = %#v; want [non-nil nil nil]", args)
	}
}

func TestTypedBinds(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	vals := map[string]string{"A": "5", "D": "2024-04-13", "E": "", "ID": "41"}
	resolve := func(n string) (string, bool) { v, ok := vals[n]; return v, ok }

	// queryRow runs src through Prepare inside a workspace transaction, as the
	// runtime does (workspace pool: QueryExecModeExec, no statement cache).
	ws, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	queryRow := func(src string, dest ...any) {
		t.Helper()
		err := tdb.WS.InTx(ctx, wstx.ReqCtx{Schema: ws.Schema}, func(tx pgx.Tx) error {
			sql, names, err := sqlbind.Prepare(ctx, tx, ws.Schema, src)
			if err != nil {
				return err
			}
			return tx.QueryRow(ctx, sql, sqlbind.Args(names, resolve)...).Scan(dest...)
		})
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
	}

	var b1, b2, b3 bool
	queryRow("select :A = 5::int, :D = date '2024-04-13', :E is null", &b1, &b2, &b3)
	if !b1 || !b2 || !b3 {
		t.Fatalf("typed binds: %v %v %v", b1, b2, b3)
	}

	var n int
	queryRow("select :ID::int + 1", &n)
	if n != 42 {
		t.Fatalf("got %d", n)
	}

	// Comparison against an int column without a cast.
	queryRow("select count(*) from (values (5), (6)) v(id) where id = :A", &n)
	if n != 1 {
		t.Fatalf("int column compare count = %d", n)
	}

	// Common APEX filter pattern: optional item, typed by a later cast.
	queryRow("select count(*) from (values (5), (6)) v(id) where (:E is null or id = :E::int)", &n)
	if n != 2 {
		t.Fatalf("optional filter with empty item count = %d", n)
	}

	// Second call uses the cached probe result (no savepoint needed) and still works.
	queryRow("select :A = 5::int, :D = date '2024-04-13', :E is null", &b1, &b2, &b3)
	if !b3 {
		t.Fatal("cached prepare broke null check")
	}
}
