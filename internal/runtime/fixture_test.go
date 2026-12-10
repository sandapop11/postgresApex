package runtime_test

import (
	"context"
	"net/http"
	"net/netip"
	"testing"

	"apx/internal/auth"
	"apx/internal/db/testdb"
	"apx/internal/meta"
	"apx/internal/runtime"
	"apx/internal/workspace"
	"apx/internal/yamlio"
)

// fixture: a workspace with table t(id, name, secret), the testdata app
// imported, and an engine. Sessions come from real logins.
type fixture struct {
	t   *testing.T
	tdb *testdb.DB
	ws  workspace.Workspace
	eng *runtime.Engine
	svc *auth.Service
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	tdb := testdb.New(t)
	ws, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, tdb: tdb, ws: ws, svc: auth.NewService(tdb.Gateway, tdb.WS)}
	f.asWorkspace(`
		create table t (id int primary key, name text not null, secret numeric(10,2), d date);
		insert into t values (1, 'Alpha', 10.50, '2024-04-13'), (2, 'Beta', 20, null), (3, 'Gamma', null, null);
		create table o (id serial primary key, name text not null, weight numeric, secret numeric, note text, status text);
		create table state (id int primary key, name text);
		create table city (id int primary key, state_id int, name text);
		insert into state values (1, 'Bagmati'), (2, 'Gandaki');
		insert into city values (1, 1, 'Kathmandu'), (2, 1, 'Lalitpur'), (3, 1, 'Bhaktapur'), (4, 2, 'Pokhara');
		create function fail_if_heavy(w numeric) returns void language plpgsql as $$
		begin if w > 100 then raise exception 'Gold weight exceeds issued'; end if; end $$;`)
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, ws.Name, "testdata/app"); err != nil {
		t.Fatal(err)
	}
	f.eng = runtime.NewEngine(tdb.Gateway, tdb.WS, meta.NewCache(tdb.Gateway), true)
	return f
}

// asWorkspace runs SQL as the workspace role (objects owned by it).
func (f *fixture) asWorkspace(sql string) {
	f.t.Helper()
	if _, err := f.tdb.Admin.Exec(context.Background(),
		"set role "+f.ws.Schema+"; set search_path = "+f.ws.Schema+"; "+sql+"; reset role; reset search_path"); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.tdb.Admin.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
}

// login creates user name with the given permission keys and logs in.
func (f *fixture) login(name string, perms ...string) *auth.Session {
	f.t.Helper()
	ctx := context.Background()
	hash, _ := auth.HashPassword("pw")
	var uid, gid int64
	if err := f.tdb.Admin.QueryRow(ctx,
		`insert into apx.app_user(workspace_id, username, password_hash) values ($1, $2, $3) returning id`,
		f.ws.ID, name, hash).Scan(&uid); err != nil {
		f.t.Fatal(err)
	}
	if err := f.tdb.Admin.QueryRow(ctx,
		`insert into apx.user_group(workspace_id, name) values ($1, $2) returning id`, f.ws.ID, name).Scan(&gid); err != nil {
		f.t.Fatal(err)
	}
	f.exec(`insert into apx.group_member values ($1, $2)`, gid, uid)
	for _, p := range perms {
		f.exec(`insert into apx.group_permission values ($1, $2)`, gid, p)
	}
	_, s, err := f.svc.Login(ctx, f.ws.Name, name, "pw", netip.MustParseAddr("127.0.0.1"), http.Header{})
	if err != nil {
		f.t.Fatal(err)
	}
	return s
}

// sessionState returns stored session state for app 100.
func (f *fixture) sessionState(s *auth.Session) map[string]string {
	f.t.Helper()
	rows, err := f.tdb.Admin.Query(context.Background(),
		`select item, coalesce(value, '') from apx.session_state where id_hash = $1 and app_id = 100`, s.IDHash)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			f.t.Fatal(err)
		}
		m[k] = v
	}
	return m
}
