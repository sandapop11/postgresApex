// Package db applies the framework's embedded SQL migrations.
package db

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Migrations holds the framework schema migrations, applied in file-name order.
//
//go:embed migrations/*.sql
var Migrations embed.FS

// Migrate bootstraps roles and the apx schema, then applies every embedded
// migration not yet recorded in apx.schema_migrations. It is idempotent.
// adminDSN must connect as a superuser. gatewayPassword is (re)set on role
// apx_gateway every run.
func Migrate(ctx context.Context, adminDSN, gatewayPassword string) error {
	conn, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		return fmt.Errorf("connect admin: %w", err)
	}
	defer conn.Close(ctx)

	if err := bootstrap(ctx, conn, gatewayPassword); err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	names, err := fs.Glob(Migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)

	for _, name := range names {
		version := strings.TrimSuffix(strings.TrimPrefix(name, "migrations/"), ".sql")
		var applied bool
		if err := conn.QueryRow(ctx,
			"select exists(select 1 from apx.schema_migrations where version = $1)", version).Scan(&applied); err != nil {
			return err
		}
		if applied {
			continue
		}
		body, err := Migrations.ReadFile(name)
		if err != nil {
			return err
		}
		if err := applyOne(ctx, conn, version, string(body)); err != nil {
			return fmt.Errorf("migration %s: %w", version, err)
		}
	}
	return nil
}

func applyOne(ctx context.Context, conn *pgx.Conn, version, body string) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "set local role apx_owner"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, body); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "insert into apx.schema_migrations(version) values ($1)", version); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func bootstrap(ctx context.Context, conn *pgx.Conn, gatewayPassword string) error {
	stmts := []string{
		ignoreDuplicate("create role apx_owner nologin"),
		ignoreDuplicate("create role apx_gateway login noinherit"),
		"alter role apx_gateway login noinherit password " + quoteLiteral(gatewayPassword),
		`do $$ begin execute format('grant create on database %I to apx_owner', current_database()); end $$`,
		"create schema if not exists apx authorization apx_owner",
		`create table if not exists apx.schema_migrations(
			version text primary key,
			applied_at timestamptz not null default now())`,
		"alter table apx.schema_migrations owner to apx_owner",
	}
	for _, s := range stmts {
		if _, err := conn.Exec(ctx, s); err != nil {
			return fmt.Errorf("%s: %w", firstLine(s), err)
		}
	}
	return nil
}

// ignoreDuplicate wraps a role statement so concurrent or repeated runs succeed.
func ignoreDuplicate(stmt string) string {
	return "do $$ begin " + stmt + "; exception when duplicate_object or unique_violation then null; end $$"
}

func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
