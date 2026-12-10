// Package testdb gives each test its own freshly migrated database.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"apx/internal/db"
	"apx/internal/wstx"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// GatewayPassword is the apx_gateway password tests set and use.
const GatewayPassword = "apx_gateway_test"

// WorkspaceSecret derives workspace role passwords in tests (APX_WORKSPACE_SECRET).
const WorkspaceSecret = "apx_workspace_test"

const defaultAdminDSN = "postgres://postgres:postgres@localhost:5432/postgres"

// lockKey serialises migrations across concurrently running test packages
// (roles are cluster-global). Held in the maintenance database.
const lockKey = 7_100_100

// DB is a migrated, per-test database.
type DB struct {
	Name       string
	AdminDSN   string
	GatewayDSN string
	Admin      *pgxpool.Pool
	Gateway    *pgxpool.Pool
	// WS holds the per-workspace pools (login as ws_<name>), as `apx serve` does.
	WS *wstx.Pools
}

// New creates database apx_test_<random>, migrates it, opens admin and
// gateway pools, and drops everything on test cleanup.
func New(t *testing.T) *DB {
	t.Helper()
	ctx := context.Background()

	baseDSN := os.Getenv("APX_TEST_ADMIN_DSN")
	if baseDSN == "" {
		baseDSN = defaultAdminDSN
	}
	maint, err := pgx.Connect(ctx, baseDSN)
	if err != nil {
		t.Fatalf("testdb: cannot reach Postgres at APX_TEST_ADMIN_DSN (%s): %v", redact(baseDSN), err)
	}

	name := "apx_test_" + randHex(6)
	if _, err := maint.Exec(ctx, "create database "+pgx.Identifier{name}.Sanitize()); err != nil {
		maint.Close(ctx)
		t.Fatalf("testdb: create database: %v", err)
	}

	d := &DB{Name: name}
	d.AdminDSN = withDB(t, baseDSN, name, "", "")
	d.GatewayDSN = withDB(t, baseDSN, name, "apx_gateway", GatewayPassword)

	t.Cleanup(func() {
		ctx := context.Background()
		var roles []string
		if d.Admin != nil {
			if rows, err := d.Admin.Query(ctx, "select schema_name from apx.workspace"); err == nil {
				roles, _ = pgx.CollectRows(rows, pgx.RowTo[string])
			}
			d.Admin.Close()
		}
		if d.WS != nil {
			d.WS.Close()
		}
		if d.Gateway != nil {
			d.Gateway.Close()
		}
		_, _ = maint.Exec(ctx, "drop database if exists "+pgx.Identifier{name}.Sanitize()+" with (force)")
		// Workspace roles are cluster-global; drop the ones this test created.
		for _, r := range roles {
			_, _ = maint.Exec(ctx, "drop role if exists "+pgx.Identifier{r}.Sanitize())
		}
		maint.Close(ctx)
	})

	if _, err := maint.Exec(ctx, "select pg_advisory_lock($1)", lockKey); err != nil {
		t.Fatalf("testdb: advisory lock: %v", err)
	}
	err = db.Migrate(ctx, d.AdminDSN, GatewayPassword)
	_, _ = maint.Exec(ctx, "select pg_advisory_unlock($1)", lockKey)
	if err != nil {
		t.Fatalf("testdb: migrate: %v", err)
	}

	if d.Admin, err = pgxpool.New(ctx, d.AdminDSN); err != nil {
		t.Fatalf("testdb: admin pool: %v", err)
	}
	if d.Gateway, err = pgxpool.New(ctx, d.GatewayDSN); err != nil {
		t.Fatalf("testdb: gateway pool: %v", err)
	}
	if d.WS, err = wstx.NewPools(d.GatewayDSN, WorkspaceSecret, 0, 0); err != nil {
		t.Fatalf("testdb: workspace pools: %v", err)
	}
	return d
}

func withDB(t *testing.T, dsn, dbName, user, password string) string {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme == "" {
		t.Fatalf("testdb: APX_TEST_ADMIN_DSN must be a postgres:// URL")
	}
	u.Path = "/" + dbName
	if user != "" {
		u.User = url.UserPassword(user, password)
	}
	return u.String()
}

func redact(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil {
		return "<unparseable>"
	}
	return u.Redacted()
}

// WorkspaceName returns a unique valid workspace name ("t" + 8 hex chars);
// workspace roles are cluster-global, so tests must not share names.
func WorkspaceName() string {
	return "t" + randHex(4)
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
