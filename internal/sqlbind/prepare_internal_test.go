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

func probedLen() int {
	n := 0
	probed.Range(func(_, _ any) bool { n++; return true })
	return n
}

// Probe serves arbitrary user SQL, so it must not add to the probe cache.
func TestProbeDoesNotCache(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	ws, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	before := probedLen()
	err = tdb.WS.InTx(ctx, wstx.ReqCtx{Schema: ws.Schema}, func(tx pgx.Tx) error {
		p, err := Probe(ctx, tx, "select :X is null /* user text */")
		if err != nil {
			return err
		}
		if !strings.Contains(p.SQL, "$1::text") {
			t.Errorf("untyped bind not probed as text: %s", p.SQL)
		}
		// a failing statement still yields a Probed to map positions with
		p, err = Probe(ctx, tx, "select nope, :X")
		if err == nil || p == nil {
			t.Errorf("want error and Probed, got %v, %v", err, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if after := probedLen(); after != before {
		t.Fatalf("probe cache grew from %d to %d", before, after)
	}
}

func TestSourcePos(t *testing.T) {
	cases := []struct {
		src, mark string // mark: text whose first occurrence in the translated SQL is the error position
		text      map[string]bool
		want      string // text at the mapped source position
	}{
		{"select id from t where id = :P1_ID and nope = 1", "nope", nil, "nope"},
		{"select id from t where id = :P1_ID and nope = 1", "nope", map[string]bool{"P1_ID": true}, "nope"},
		{"select :LONG_NAME, :LONG_NAME, :B and nope", "nope", map[string]bool{"B": true}, "nope"},
		{"select 'é€', :A, \"ü\" and nope", "nope", nil, "nope"},
		{"select :A_BIND_NAME + 1", "$1", nil, ":A_BIND_NAME"}, // inside a bind: its start
		{"select nope", "nope", nil, "nope"},
	}
	for _, c := range cases {
		sql, names, spans, err := translateSpans(c.src, c.text)
		if err != nil {
			t.Fatal(err)
		}
		p := &Probed{SQL: sql, Names: names, src: c.src, spans: spans}
		byteOff := strings.Index(sql, c.mark)
		pos := len([]rune(sql[:byteOff])) + 1 // Postgres: 1-based characters
		got := p.SourcePos(pos)
		rs := []rune(c.src)
		if g := string(rs[got-1:]); !strings.HasPrefix(g, c.want) {
			t.Errorf("%q (translated %q) pos %d -> %d (%q), want %q", c.src, sql, pos, got, g, c.want)
		}
	}
	if (&Probed{}).SourcePos(0) != 0 {
		t.Error("pos 0 must stay 0")
	}
}
