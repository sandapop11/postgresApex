package workspace_test

import (
	"context"
	"errors"
	"testing"

	"apx/internal/db/testdb"
	"apx/internal/workspace"
)

func TestCreateWorkspace(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	name := testdb.WorkspaceName()

	ws, err := workspace.Create(ctx, tdb.Admin, name, testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	if ws.Schema != "ws_"+name || ws.ID == 0 {
		t.Fatalf("unexpected workspace %+v", ws)
	}

	var owner string
	err = tdb.Admin.QueryRow(ctx,
		"select pg_get_userbyid(nspowner) from pg_namespace where nspname = $1", ws.Schema).Scan(&owner)
	if err != nil {
		t.Fatal(err)
	}
	if owner != ws.Schema {
		t.Fatalf("schema owner = %q, want %q", owner, ws.Schema)
	}

	if _, err := workspace.Create(ctx, tdb.Admin, "Bad-Name", testdb.WorkspaceSecret); !errors.Is(err, workspace.ErrInvalidName) {
		t.Fatalf("want ErrInvalidName, got %v", err)
	}
}

// C1: a workspace role is a LOGIN role with a SCRAM password, and apx_gateway
// is not a member of it (it must not be able to SET ROLE into a workspace).
func TestWorkspaceRoleModel(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	ws, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		var login, scram, member bool
		if err := tdb.Admin.QueryRow(ctx, `select rolcanlogin, coalesce(rolpassword like 'SCRAM-SHA-256$4096:%', false),
				pg_has_role('apx_gateway', rolname, 'MEMBER')
			from pg_authid where rolname = $1`, ws.Schema).Scan(&login, &scram, &member); err != nil {
			t.Fatal(err)
		}
		if !login || !scram || member {
			t.Fatalf("%s: login=%v scram=%v gateway member=%v", when, login, scram, member)
		}
	}
	check("after create")

	// A workspace provisioned by an older version: NOLOGIN, no password,
	// apx_gateway a member. SyncRoles (run by `apx migrate`) repairs it.
	if _, err := tdb.Admin.Exec(ctx, "alter role "+ws.Schema+" nologin password null; grant "+ws.Schema+" to apx_gateway"); err != nil {
		t.Fatal(err)
	}
	if err := workspace.SyncRoles(ctx, tdb.Admin, testdb.WorkspaceSecret); err != nil {
		t.Fatal(err)
	}
	check("after sync")
	if err := workspace.SyncRoles(ctx, tdb.Admin, testdb.WorkspaceSecret); err != nil {
		t.Fatalf("second sync: %v", err)
	}
}
