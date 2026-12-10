package wstx_test

import (
	"context"
	"testing"
	"time"

	"apx/internal/db/testdb"
	"apx/internal/wstx"

	"github.com/jackc/pgx/v5"
)

// C1: workspace SQL must not be able to switch to another workspace role or
// to apx_gateway (SET ROLE is checked against the session user).
func TestCannotSwitchRole(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	a, b := newWS(t, tdb), newWS(t, tdb)
	if _, err := tdb.Admin.Exec(ctx, "create table "+b.Schema+".secret(x int); insert into "+b.Schema+".secret values (42); "+
		"alter table "+b.Schema+".secret owner to "+b.Schema); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{b.Schema, "apx_gateway"} {
		err := tdb.WS.InTx(ctx, wstx.ReqCtx{Schema: a.Schema}, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "select set_config('role', $1, true)", target)
			return err
		})
		wantCode(t, err, "42501")
		err = tdb.WS.InTx(ctx, wstx.ReqCtx{Schema: a.Schema}, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "set session authorization "+pgx.Identifier{target}.Sanitize())
			return err
		})
		wantCode(t, err, "42501")
	}
	err := tdb.WS.InTx(ctx, wstx.ReqCtx{Schema: a.Schema}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "reset role; select * from "+b.Schema+".secret")
		return err
	})
	wantCode(t, err, "42501")
	err = tdb.WS.InTx(ctx, wstx.ReqCtx{Schema: a.Schema}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "select password_hash from apx.app_user")
		return err
	})
	wantCode(t, err, "42501")
}

// C1: session-level settings and temp tables made inside a workspace tx must
// not reach the next user of the pooled connection.
func TestNoSessionLeak(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	a := newWS(t, tdb)
	pool := onePool(t, tdb, a)
	rc := wstx.ReqCtx{Schema: a.Schema}

	var pid1, pid2 int
	if err := wstx.InTx(ctx, pool, rc, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select pg_backend_pid() from (select
			set_config('search_path', 'evil, pg_catalog', false),
			set_config('apx.user', 'mallory', false),
			set_config('statement_timeout', '1ms', false)) s`).Scan(&pid1)
	}); err != nil {
		t.Fatal(err)
	}
	var path string
	var apxUser *string
	if err := pool.QueryRow(ctx, "select pg_backend_pid(), current_setting('search_path'), nullif(current_setting('apx.user', true), '')").
		Scan(&pid2, &path, &apxUser); err != nil {
		t.Fatal(err)
	}
	if pid1 != pid2 {
		t.Fatalf("test needs the same backend: %d vs %d", pid1, pid2)
	}
	if path == "evil, pg_catalog" || apxUser != nil {
		t.Fatalf("session state leaked: search_path=%q apx.user=%v", path, apxUser)
	}

	// Workspace roles have no TEMP privilege at all ...
	err := wstx.InTx(ctx, pool, rc, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "create temp table leak(x int) on commit preserve rows")
		return err
	})
	wantCode(t, err, "42501")

	// ... and even where TEMP is granted, a temp table does not survive the
	// connection going back to the pool.
	if _, err := tdb.Admin.Exec(ctx, "grant temporary on database "+pgx.Identifier{tdb.Name}.Sanitize()+" to "+a.Schema); err != nil {
		t.Fatal(err)
	}
	if err := wstx.InTx(ctx, pool, rc, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "create temp table leak(x int) on commit preserve rows; insert into leak values (1)")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var reg *string
	if err := wstx.InTx(ctx, pool, rc, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "select to_regclass('pg_temp.leak')::text").Scan(&reg)
	}); err != nil {
		t.Fatal(err)
	}
	if reg != nil {
		t.Fatalf("temp table survived: %s", *reg)
	}
}

// I1: no statement cache on workspace pools — a table's shape may change
// between two runs of the same SQL on one connection.
func TestNoCachedPlanError(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	a := newWS(t, tdb)
	if _, err := tdb.Admin.Exec(ctx, "create table "+a.Schema+".t(x int); alter table "+a.Schema+".t owner to "+a.Schema); err != nil {
		t.Fatal(err)
	}
	pool := onePool(t, tdb, a)
	run := func() error {
		return wstx.InTx(ctx, pool, wstx.ReqCtx{Schema: a.Schema}, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, "select * from t where $1::int is null", nil)
			if err != nil {
				return err
			}
			rows.Close()
			return rows.Err()
		})
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if _, err := tdb.Admin.Exec(ctx, "alter table "+a.Schema+".t add column y text"); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatalf("after ALTER TABLE: %v", err)
	}
}

// Pools are created per workspace on first use and closed when idle.
func TestPoolsLazyAndIdleClose(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	a, b := newWS(t, tdb), newWS(t, tdb)
	ps, err := wstx.NewPools(tdb.GatewayDSN, testdb.WorkspaceSecret, 2, 200*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer ps.Close()
	if ps.Len() != 0 {
		t.Fatalf("pools before use: %d", ps.Len())
	}
	errs := make(chan error, 20)
	for i := range 20 {
		ws := a
		if i%2 == 1 {
			ws = b
		}
		go func() {
			errs <- ps.InTx(ctx, wstx.ReqCtx{Schema: ws.Schema}, func(tx pgx.Tx) error {
				var u string
				if err := tx.QueryRow(ctx, "select session_user").Scan(&u); err != nil {
					return err
				}
				if u != ws.Schema {
					t.Errorf("session_user %q, want %q", u, ws.Schema)
				}
				return nil
			})
		}()
	}
	for range 20 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if ps.Len() != 2 {
		t.Fatalf("pools after use: %d", ps.Len())
	}
	deadline := time.Now().Add(5 * time.Second)
	for ps.Len() != 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if ps.Len() != 0 {
		t.Fatalf("idle pools not closed: %d", ps.Len())
	}
	if err := ps.InTx(ctx, wstx.ReqCtx{Schema: "apx_gateway"}, func(pgx.Tx) error { return nil }); err == nil {
		t.Fatal("non-workspace role accepted")
	}
}
