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

	ws, err := workspace.Create(ctx, tdb.Admin, name)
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

	if _, err := workspace.Create(ctx, tdb.Admin, "Bad-Name"); !errors.Is(err, workspace.ErrInvalidName) {
		t.Fatalf("want ErrInvalidName, got %v", err)
	}
}
