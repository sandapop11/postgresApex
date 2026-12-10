package meta_test

import (
	"context"
	"testing"
	"time"

	"apx/internal/db/testdb"
	"apx/internal/meta"
)

// seedApp inserts workspace "demo" and a minimal app 100 directly as admin.
func seedApp(t *testing.T, tdb *testdb.DB) {
	t.Helper()
	_, err := tdb.Admin.Exec(context.Background(), `
insert into apx.workspace(id, name, schema_name) values (1, 'demo', 'ws_demo');
insert into apx.app(id, workspace_id, alias, name, version, home_page) values (100, 1, 'demo', 'Demo', '1.0.0', 1);
insert into apx.page(app_id, page_no, alias, title, mode) values (100, 1, 'home', 'Home', 'normal');
insert into apx.region(app_id, page_no, static_id, seq, type, title, source_type, source)
  values (100, 1, 'second', 20, 'report', 'Second', 'sql', 'select 1 as x'),
         (100, 1, 'first', 10, 'static', 'First', 'none', '');
insert into apx.region_column(app_id, page_no, region_static_id, name, seq, heading)
  values (100, 1, 'second', 'x', 10, 'X');
insert into apx.item(app_id, page_no, name, seq, region_static_id, type, label, source_type, settings)
  values (100, 1, 'P1_AMOUNT', 10, 'first', 'number', 'Amount', 'none', '{"decimals": 2}');
insert into apx.process(app_id, page_no, static_id, seq, point, type, settings)
  values (100, 1, 'save', 10, 'submit', 'sql', '{"sql": "select 1"}');
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestLoadApp(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	seedApp(t, tdb)

	app, err := meta.LoadApp(ctx, tdb.Gateway, "demo", 100)
	if err != nil {
		t.Fatal(err)
	}
	p := app.Pages[1]
	if p == nil || p.Title != "Home" {
		t.Fatalf("page 1 missing: %+v", app.Pages)
	}
	if len(p.Regions) != 2 || p.Regions[0].StaticID != "first" || p.Regions[1].StaticID != "second" {
		t.Fatalf("regions not sorted by seq: %+v", p.Regions)
	}
	if len(p.Regions[1].Columns) != 1 || p.Regions[1].Columns[0].Heading != "X" {
		t.Fatalf("column not attached: %+v", p.Regions[1].Columns)
	}
	if got := p.Items[0].Settings["decimals"]; got != float64(2) {
		t.Fatalf("decimals = %#v", got)
	}
	if len(p.Processes) != 1 || p.Processes[0].Settings["sql"] != "select 1" {
		t.Fatalf("process: %+v", p.Processes)
	}

	if _, err := meta.LoadApp(ctx, tdb.Gateway, "other", 100); err != meta.ErrNotFound {
		t.Fatalf("want ErrNotFound for wrong workspace, got %v", err)
	}
}

func TestCacheInvalidation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tdb := testdb.New(t)
	seedApp(t, tdb)

	c := meta.NewCache(tdb.Gateway)
	app, err := c.App(ctx, "demo", 100)
	if err != nil {
		t.Fatal(err)
	}
	if app.Pages[1].Title != "Home" {
		t.Fatal("unexpected title")
	}

	ready := make(chan struct{})
	go func() { _ = c.ListenReady(ctx, ready) }()
	<-ready

	if _, err := tdb.Admin.Exec(ctx, "update apx.page set title = 'Start' where app_id = 100 and page_no = 1"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		app, err = c.App(ctx, "demo", 100)
		if err != nil {
			t.Fatal(err)
		}
		if app.Pages[1].Title == "Start" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("cache not invalidated within 2s")
}
