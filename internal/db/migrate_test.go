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
