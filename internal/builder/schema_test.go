package builder_test

import (
	"context"
	"strings"
	"testing"
)

// schemaSession is a builder session whose target workspace owns tables t
// (id pk, ref -> t2.id, name), t2 and view v.
func schemaSession(t *testing.T) *session {
	t.Helper()
	s := newSession(t)
	sc := s.e.target.Schema
	s.e.exec("set role " + sc + `; create table t2 (id int primary key);
		create table t (id int primary key, ref int references t2(id), name text not null);
		create view v as select id from t;
		insert into t2 values (1); insert into t values (1, 1, 'orig'); reset role`)
	return s
}

func (s *session) validate(sql string) map[string]any {
	s.e.t.Helper()
	return s.mustCall("POST", "sql/validate", map[string]string{"sql": sql})
}

func (s *session) tName() string {
	var n string
	s.e.t.Helper()
	if err := s.e.tdb.Admin.QueryRow(context.Background(),
		"select name from "+s.e.target.Schema+".t where id = 1").Scan(&n); err != nil {
		s.e.t.Fatal(err)
	}
	return n
}

func TestTablesAndColumns(t *testing.T) {
	s := schemaSession(t)
	out := s.mustCall("GET", "schema/tables", nil)
	got := ""
	for _, x := range out["tables"].([]any) {
		m := x.(map[string]any)
		got += m["name"].(string) + ":" + m["kind"].(string) + ","
	}
	if got != "t:table,t2:table,v:view," {
		t.Fatalf("tables = %s", got)
	}
	cols := s.mustCall("GET", "schema/columns?table=t", nil)["columns"].([]any)
	if len(cols) != 3 {
		t.Fatalf("columns = %v", cols)
	}
	id, ref, name := cols[0].(map[string]any), cols[1].(map[string]any), cols[2].(map[string]any)
	if id["name"] != "id" || id["pk"] != true || id["nullable"] != false || id["type"] != "integer" {
		t.Fatalf("id = %v", id)
	}
	if ref["pk"] != false || ref["nullable"] != true || ref["fk_table"] != "t2" || ref["fk_column"] != "id" {
		t.Fatalf("ref = %v", ref)
	}
	if name["name"] != "name" || name["fk_table"] != "" || name["nullable"] != false {
		t.Fatalf("name = %v", name)
	}
	if st, _ := s.call("GET", "schema/columns?table=nope", nil); st != 404 {
		t.Fatalf("unknown table status %d", st)
	}
	// the table parameter is a bind value, never SQL
	if st, _ := s.call("GET", "schema/columns?table="+"t'%20or%20'1'='1", nil); st != 404 {
		t.Fatalf("injection status %d", st)
	}
	if st, _ := s.call("GET", "schema/columns?table=apx.app_user", nil); st != 404 {
		t.Fatalf("foreign schema status %d", st)
	}
}

func TestValidateOK(t *testing.T) {
	s := schemaSession(t)
	out := s.validate("select id, name from t where id = :P1_ID")
	if out["ok"] != true {
		t.Fatalf("out = %v", out)
	}
	cols := out["columns"].([]any)
	c0, c1 := cols[0].(map[string]any), cols[1].(map[string]any)
	if c0["name"] != "id" || c0["type"] != "int4" || c1["name"] != "name" || c1["type"] != "text" {
		t.Fatalf("columns = %v", cols)
	}
	if b := out["binds"].([]any); len(b) != 1 || b[0] != "P1_ID" {
		t.Fatalf("binds = %v", b)
	}
}

func TestValidateError(t *testing.T) {
	s := schemaSession(t)
	out := s.validate("select nope from t")
	if out["ok"] != false || !strings.Contains(out["error"].(string), "nope") || out["position"].(float64) <= 0 {
		t.Fatalf("out = %v", out)
	}
}

func TestValidateDoesNotExecute(t *testing.T) {
	s := schemaSession(t)
	for _, sql := range []string{"delete from t", "update t set name = 'x'", "insert into t values (2, 1, 'new')",
		"update t set name = 'x' where id = :P1_ID"} {
		if out := s.validate(sql); out["ok"] != true {
			t.Fatalf("%s: %v", sql, out)
		}
	}
	// multi-statement text is refused; explain analyze and call must not run
	if out := s.validate("select 1; delete from t"); out["ok"] != false {
		t.Fatalf("multi-statement: %v", out)
	}
	s.validate("explain analyze delete from t")
	s.e.exec("set role " + s.e.target.Schema + `; create procedure add_row() language sql as 'insert into t values (9, 1, ''p'')'; reset role`)
	s.validate("call add_row()")
	var n int
	if err := s.e.tdb.Admin.QueryRow(context.Background(), "select count(*) from "+s.e.target.Schema+".t").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 || s.tName() != "orig" {
		t.Fatalf("rows = %d, name = %q", n, s.tName())
	}
}

// Even if a statement were executed, the transaction is read-only.
func TestValidateTxIsReadOnly(t *testing.T) {
	s := schemaSession(t)
	err := s.e.api.ReadOnlyProbe(context.Background(), "dev", "insert into t values (3, 1, 'w')")
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("insert in validation tx: %v", err)
	}
}

// position is 1-based, in characters of the user's SQL (not the translated
// $n text).
func TestValidateErrorPosition(t *testing.T) {
	s := schemaSession(t)
	for _, sql := range []string{
		"select id from t where id = :P1_ID and nope = 1",
		"select id from t where :P1_ID is null and nope = 1", // bind typed as $1::text
		"select 'é€' as x, :A, :A from t where nope = 1",
	} {
		want := float64(len([]rune(sql[:strings.Index(sql, "nope")])) + 1)
		out := s.validate(sql)
		if out["ok"] != false || out["position"] != want {
			t.Errorf("%q: %v, want position %v", sql, out, want)
		}
	}
}

func TestValidateRunsAsWorkspace(t *testing.T) {
	s := schemaSession(t)
	out := s.validate("select * from apx.app_user")
	if out["ok"] != false || !strings.Contains(out["error"].(string), "permission denied") {
		t.Fatalf("out = %v", out)
	}
}

func TestValidateDoBlock(t *testing.T) {
	s := schemaSession(t)
	for _, sql := range []string{"do $$ begin end $$", "  -- c\n /* x /* y */ */ DO $$ begin end $$", "DO\n$$ begin end $$"} {
		out := s.validate(sql)
		if out["ok"] != false || out["error"] != "DO blocks cannot be validated" {
			t.Fatalf("%q: %v", sql, out)
		}
	}
	if out := s.validate("select 1 as done"); out["ok"] != true {
		t.Fatalf("%v", out)
	}
}
