// Package workspace provisions client workspaces: one Postgres role and one
// schema per workspace (the APEX parsing-schema model).
package workspace

import (
	"context"
	"errors"
	"fmt"
	"regexp"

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

// Create makes role ws_<name> (NOLOGIN), schema ws_<name> owned by it, lets
// apx_gateway SET ROLE to it, grants it apx_api, and records it in
// apx.workspace. admin must be a superuser pool.
func Create(ctx context.Context, admin *pgxpool.Pool, name string) (Workspace, error) {
	if !nameRE.MatchString(name) {
		return Workspace{}, ErrInvalidName
	}
	ws := Workspace{Name: name, Schema: "ws_" + name}
	role := pgx.Identifier{ws.Schema}.Sanitize()

	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		stmts := []string{
			"create role " + role + " nologin",
			"create schema " + role + " authorization " + role,
			"grant " + role + " to apx_gateway",
			"grant usage on schema apx_api to " + role,
			"grant execute on all functions in schema apx_api to " + role,
		}
		for _, s := range stmts {
			if _, err := tx.Exec(ctx, s); err != nil {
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
