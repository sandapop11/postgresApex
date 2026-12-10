package wstx_test

import (
	"context"
	"errors"
	"testing"

	"apx/internal/db/testdb"
	"apx/internal/workspace"
	"apx/internal/wstx"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newWS(t *testing.T, tdb *testdb.DB) workspace.Workspace {
	t.Helper()
	ws, err := workspace.Create(context.Background(), tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	return ws
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Fatalf("want SQLSTATE %s, got %v", code, err)
	}
}

// onePool is a workspace pool with a single connection, so consecutive
// transactions reuse the same server session.
func onePool(t *testing.T, tdb *testdb.DB, ws workspace.Workspace) *pgxpool.Pool {
	t.Helper()
	cfg, err := wstx.PoolConfig(tdb.GatewayDSN, testdb.WorkspaceSecret, ws.Schema, 1)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestWorkspaceIsolation(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	a, b := newWS(t, tdb), newWS(t, tdb)

	if _, err := tdb.Admin.Exec(ctx, "create table "+a.Schema+".secret(x int)"); err != nil {
		t.Fatal(err)
	}

	err := tdb.WS.InTx(ctx, wstx.ReqCtx{Schema: b.Schema}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "select * from "+a.Schema+".secret")
		return err
	})
	wantCode(t, err, "42501")

	err = tdb.WS.InTx(ctx, wstx.ReqCtx{Schema: b.Schema}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "select count(*) from apx.app_user")
		return err
	})
	wantCode(t, err, "42501")
}

func TestInTxSettings(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	ws := newWS(t, tdb)

	var appUser, item, cur, sess string
	err := tdb.WS.InTx(ctx,
		wstx.ReqCtx{Schema: ws.Schema, User: "alice", Items: map[string]string{"P1_X": "5"}},
		func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "select apx_api.v('app_user'), apx_api.v('p1_x'), current_user, session_user").
				Scan(&appUser, &item, &cur, &sess)
		})
	if err != nil {
		t.Fatal(err)
	}
	if appUser != "alice" || item != "5" || cur != ws.Schema || sess != ws.Schema {
		t.Fatalf("got %q %q %q %q", appUser, item, cur, sess)
	}
}

// InTx refuses a pool that is not logged in as the workspace role (e.g. the
// gateway pool).
func TestInTxRejectsForeignPool(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	ws := newWS(t, tdb)
	ran := false
	err := wstx.InTx(ctx, tdb.Gateway, wstx.ReqCtx{Schema: ws.Schema}, func(tx pgx.Tx) error {
		ran = true
		return nil
	})
	if err == nil || ran {
		t.Fatalf("gateway pool accepted: err=%v ran=%v", err, ran)
	}
}

func TestNoLeakAfterTx(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	ws := newWS(t, tdb)
	pool := onePool(t, tdb, ws)

	var defaultPath string
	if err := pool.QueryRow(ctx, "select current_setting('search_path')").Scan(&defaultPath); err != nil {
		t.Fatal(err)
	}

	rc := wstx.ReqCtx{Schema: ws.Schema, User: "alice", Items: map[string]string{"P1_X": "1"}}
	if err := wstx.InTx(ctx, pool, rc, func(tx pgx.Tx) error { return nil }); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if err := wstx.InTx(ctx, pool, rc, func(tx pgx.Tx) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("want boom, got %v", err)
	}

	var user, path string
	var apxUser *string
	err := pool.QueryRow(ctx,
		"select current_user, current_setting('search_path'), nullif(current_setting('apx.user', true), '')").
		Scan(&user, &path, &apxUser)
	if err != nil {
		t.Fatal(err)
	}
	if user != ws.Schema || path != defaultPath || apxUser != nil {
		t.Fatalf("leaked state: user=%q path=%q apx.user=%v", user, path, apxUser)
	}
}
