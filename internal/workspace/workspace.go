// Package workspace provisions client workspaces: one Postgres LOGIN role and
// one schema per workspace (the APEX parsing-schema model).
package workspace

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"apx/internal/pgrole"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrInvalidName is returned for names not matching ^[a-z][a-z0-9_]{1,30}$.
var ErrInvalidName = errors.New("workspace name must match ^[a-z][a-z0-9_]{1,30}$")

var nameRE = regexp.MustCompile(`^[a-z][a-z0-9_]{1,30}$`)

// Workspace identifies a provisioned workspace. Schema is also its role name.
type Workspace struct {
	ID     int64
	Name   string
	Schema string
}

// Create makes LOGIN role ws_<name> with the password derived from secret
// (pgrole.WorkspacePassword), schema ws_<name> owned by it, grants it
// apx_api, and records it in apx.workspace. The role is a member of no other
// role and apx_gateway is not a member of it: the gateway reaches workspace
// SQL only by logging in as the role (wstx.Pools). admin must be a superuser
// pool.
func Create(ctx context.Context, admin *pgxpool.Pool, name, secret string) (Workspace, error) {
	if !nameRE.MatchString(name) {
		return Workspace{}, ErrInvalidName
	}
	ws := Workspace{Name: name, Schema: "ws_" + name}
	role := pgx.Identifier{ws.Schema}.Sanitize()
	pw, err := pgrole.PasswordClause(pgrole.WorkspacePassword(secret, name))
	if err != nil {
		return Workspace{}, err
	}

	err = pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		stmts := []string{
			"create role " + role + " login noinherit " + pw,
			"create schema " + role + " authorization " + role,
			"grant usage on schema apx_api to " + role,
			"grant execute on all functions in schema apx_api to " + role,
		}
		for i, s := range stmts {
			if _, err := tx.Exec(ctx, s); err != nil {
				if i == 0 {
					s = "create role " + role // never echo the password clause
				}
				return fmt.Errorf("%s: %w", s, err)
			}
		}
		return tx.QueryRow(ctx,
			"insert into apx.workspace(name, schema_name) values ($1, $2) returning id",
			ws.Name, ws.Schema).Scan(&ws.ID)
	})
	if err != nil {
		return Workspace{}, err
	}
	return ws, nil
}

// SyncRoles (re)applies the connection model to every workspace in
// apx.workspace: role LOGIN with the password derived from secret, and no
// membership of apx_gateway in it (older versions granted that). Run by
// `apx migrate`; re-run after changing APX_WORKSPACE_SECRET. admin must be a
// superuser pool.
func SyncRoles(ctx context.Context, admin *pgxpool.Pool, secret string) error {
	rows, err := admin.Query(ctx, "select name, schema_name from apx.workspace order by id")
	if err != nil {
		return err
	}
	type wsRow struct{ name, schema string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (wsRow, error) {
		var w wsRow
		return w, r.Scan(&w.name, &w.schema)
	})
	if err != nil {
		return err
	}
	for _, w := range list {
		role := pgx.Identifier{w.schema}.Sanitize()
		pw, err := pgrole.PasswordClause(pgrole.WorkspacePassword(secret, w.name))
		if err != nil {
			return err
		}
		if _, err := admin.Exec(ctx, "alter role "+role+" login noinherit "+pw); err != nil {
			return fmt.Errorf("alter role %s: %w", role, err)
		}
		// A no-op (with a server warning) when the membership does not exist.
		if _, err := admin.Exec(ctx, "revoke "+role+" from apx_gateway"); err != nil {
			return fmt.Errorf("revoke %s from apx_gateway: %w", role, err)
		}
	}
	return nil
}
