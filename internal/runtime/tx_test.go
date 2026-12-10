package runtime_test

import (
	"context"
	"errors"
	"testing"

	"apx/internal/db/testdb"
	"apx/internal/runtime"
	"apx/internal/workspace"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newWS(t *testing.T, tdb *testdb.DB) workspace.Workspace {
	t.Helper()
	ws, err := workspace.Create(context.Background(), tdb.Admin, testdb.WorkspaceName())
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

func TestWorkspaceIsolation(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	a, b := newWS(t, tdb), newWS(t, tdb)

	if _, err := tdb.Admin.Exec(ctx, "create table "+a.Schema+".secret(x int)"); err != nil {
		t.Fatal(err)
	}

	err := runtime.InTx(ctx, tdb.Gateway, runtime.ReqCtx{Schema: b.Schema}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "select * from "+a.Schema+".secret")
		return err
	})
	wantCode(t, err, "42501")

	err = runtime.InTx(ctx, tdb.Gateway, runtime.ReqCtx{Schema: b.Schema}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "select count(*) from apx.app_user")
		return err
	})
	wantCode(t, err, "42501")
}

func TestInTxSettings(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	ws := newWS(t, tdb)

	var appUser, item, cur string
	err := runtime.InTx(ctx, tdb.Gateway,
		runtime.ReqCtx{Schema: ws.Schema, User: "alice", Items: map[string]string{"P1_X": "5"}},
		func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "select apx_api.v('app_user'), apx_api.v('p1_x'), current_user").Scan(&appUser, &item, &cur)
		})
	if err != nil {
		t.Fatal(err)
	}
	if appUser != "alice" || item != "5" || cur != ws.Schema {
		t.Fatalf("got %q %q %q", appUser, item, cur)
	}
}

func TestNoLeakAfterTx(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	ws := newWS(t, tdb)

	cfg, err := pgxpool.ParseConfig(tdb.GatewayDSN)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var defaultPath string
	if err := pool.QueryRow(ctx, "select current_setting('search_path')").Scan(&defaultPath); err != nil {
		t.Fatal(err)
	}

	rc := runtime.ReqCtx{Schema: ws.Schema, User: "alice", Items: map[string]string{"P1_X": "1"}}
	if err := runtime.InTx(ctx, pool, rc, func(tx pgx.Tx) error { return nil }); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if err := runtime.InTx(ctx, pool, rc, func(tx pgx.Tx) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("want boom, got %v", err)
	}

	var user, path string
	var apxUser *string
	err = pool.QueryRow(ctx,
		"select current_user, current_setting('search_path'), nullif(current_setting('apx.user', true), '')").
		Scan(&user, &path, &apxUser)
	if err != nil {
		t.Fatal(err)
	}
	if user != "apx_gateway" || path != defaultPath || apxUser != nil {
		t.Fatalf("leaked state: user=%q path=%q apx.user=%v", user, path, apxUser)
	}
}
