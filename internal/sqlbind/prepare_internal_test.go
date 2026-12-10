package sqlbind

import (
	"context"
	"strings"
	"testing"

	"apx/internal/db/testdb"
	"apx/internal/workspace"
	"apx/internal/wstx"

	"github.com/jackc/pgx/v5"
)

// Minor: probe results are cached per (schema, src). A ::text decision made
// for one workspace (whose objects left a bind untypeable) must not be
// reused for another workspace where the same SQL text types the bind.
func TestProbeCacheKeyedBySchema(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	ws, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	src := "select :X::int + 1 /* " + ws.Schema + " */"
	// Another workspace probed the same text and needed :X as text.
	probed.Store(probeKey{schema: "ws_other", src: src}, map[string]bool{"X": true})

	err = tdb.WS.InTx(ctx, wstx.ReqCtx{Schema: ws.Schema}, func(tx pgx.Tx) error {
		sql, _, err := Prepare(ctx, tx, ws.Schema, src)
		if err != nil {
			return err
		}
		if strings.Contains(sql, "$1::text") {
			t.Errorf("reused another schema's probe: %s", sql)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := probed.Load(probeKey{schema: ws.Schema, src: src}); !ok {
		t.Fatal("probe result not cached for this schema")
	}
}
