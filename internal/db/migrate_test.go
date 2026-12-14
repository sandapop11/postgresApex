package db_test

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"apx/internal/db"
	"apx/internal/db/testdb"

	"github.com/jackc/pgx/v5/pgconn"
)

// Several processes (test packages, two `apx migrate` runs) may migrate at
// once; roles are cluster-global, so bootstrap must tolerate the race.
func TestMigrateConcurrent(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	errs := make(chan error, 8)
	for range 8 {
		go func() { errs <- db.Migrate(ctx, tdb.AdminDSN, testdb.GatewayPassword) }()
	}
	for range 8 {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent migrate: %v", err)
		}
	}
}

func TestMigrateIdempotent(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)

	if err := db.Migrate(ctx, tdb.AdminDSN, testdb.GatewayPassword); err != nil {
		t.Fatalf("second migrate: %v", err)
	}

	files, err := fs.Glob(db.Migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tdb.Admin.QueryRow(ctx, "select count(*) from apx.schema_migrations").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != len(files) {
		t.Fatalf("schema_migrations rows = %d, want %d", n, len(files))
	}

	var user string
	if err := tdb.Gateway.QueryRow(ctx, "select current_user").Scan(&user); err != nil {
		t.Fatal(err)
	}
	if user != "apx_gateway" {
		t.Fatalf("gateway current_user = %q", user)
	}

	_, err = tdb.Gateway.Exec(ctx, "insert into apx.workspace(name, schema_name) values ('x','ws_x')")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("gateway insert into apx.workspace: want 42501, got %v", err)
	}
}

// C1: no temp tables for PUBLIC (workspace roles); the gateway may update
// only the login columns of apx.app_user.
func TestMigrateHardening(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	var temp bool
	if err := tdb.Admin.QueryRow(ctx,
		"select has_database_privilege('public', current_database(), 'TEMPORARY')").Scan(&temp); err != nil {
		t.Fatal(err)
	}
	if temp {
		t.Fatal("PUBLIC still has TEMPORARY on the database")
	}
	if _, err := tdb.Gateway.Exec(ctx,
		"update apx.app_user set password_hash = null, legacy_hash = null, last_login = now() where false"); err != nil {
		t.Fatalf("gateway login-column update: %v", err)
	}
	for _, col := range []string{"active", "username", "workspace_id"} {
		_, err := tdb.Gateway.Exec(ctx, "update apx.app_user set "+col+" = "+col+" where false")
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("gateway update of %s: want 42501, got %v", col, err)
		}
	}
}

func TestStaticFileConstraints(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	var ws int64
	if err := tdb.Admin.QueryRow(ctx,
		"insert into apx.workspace(name, schema_name) values ('sf','ws_sf') returning id").Scan(&ws); err != nil {
		t.Fatal(err)
	}
	ins := func(size int64, path string) error {
		_, err := tdb.Admin.Exec(ctx, `insert into apx.static_file(workspace_id, app_id, path, mime, size, sha256, content)
			values ($1, null, $2, 'text/css', $3, '\x00', '\x00')`, ws, path, size)
		return err
	}
	var pgErr *pgconn.PgError
	if err := ins(20*1024*1024+1, "big.css"); !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("oversize: want 23514, got %v", err)
	}
	if err := ins(1, "a.css"); err != nil {
		t.Fatal(err)
	}
	if err := ins(1, "a.css"); !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("duplicate: want 23505, got %v", err)
	}
	if _, err := tdb.Gateway.Exec(ctx, "select path from apx.static_file"); err != nil {
		t.Fatalf("gateway select: %v", err)
	}
}
