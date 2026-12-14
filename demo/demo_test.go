package demo_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"

	"apx/internal/auth"
	"apx/internal/db/testdb"
	"apx/internal/meta"
	"apx/internal/print"
	"apx/internal/runtime"
	"apx/internal/staticfile"
	"apx/internal/workspace"
	"apx/internal/yamlio"
)

// demo is the demo app loaded into a fresh test workspace: schema.sql and
// seed.sql run as the workspace role with its schema first on the
// search_path (as scripts/demo-setup.ps1 does with SET ROLE ws_demo), then
// app/ is imported.
type demo struct {
	t   *testing.T
	tdb *testdb.DB
	ws  workspace.Workspace
	eng *runtime.Engine
	svc *auth.Service
}

func newDemo(t *testing.T) *demo {
	t.Helper()
	ctx := context.Background()
	tdb := testdb.New(t)
	ws, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	d := &demo{t: t, tdb: tdb, ws: ws, svc: auth.NewService(tdb.Gateway, tdb.WS)}
	for _, f := range []string{"schema.sql", "seed.sql"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		// One dedicated connection so SET ROLE cannot leak into the pool.
		conn, err := tdb.Admin.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, err = conn.Exec(ctx, "set role "+ws.Schema+"; set search_path = "+ws.Schema+", apx_api")
		if err == nil {
			_, err = conn.Exec(ctx, string(b))
		}
		conn.Conn().Close(ctx) // never return a connection with a changed role
		conn.Release()
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, ws.Name, "app"); err != nil {
		t.Fatal(err)
	}
	d.eng = runtime.NewEngine(tdb.Gateway, tdb.WS, meta.NewCache(tdb.Gateway), true)
	return d
}

func (d *demo) exec(sql string, args ...any) {
	d.t.Helper()
	if _, err := d.tdb.Admin.Exec(context.Background(), sql, args...); err != nil {
		d.t.Fatalf("%s: %v", sql, err)
	}
}

// scalar runs sql (with %s replaced by the workspace schema) as admin.
func (d *demo) scalar(sql string, args ...any) string {
	d.t.Helper()
	var v *string
	if err := d.tdb.Admin.QueryRow(context.Background(), strings.ReplaceAll(sql, "%s", d.ws.Schema), args...).Scan(&v); err != nil {
		d.t.Fatalf("%s: %v", sql, err)
	}
	if v == nil {
		return ""
	}
	return *v
}

// login creates user name in group name with perms and logs in.
func (d *demo) login(name string, perms ...string) *auth.Session {
	d.t.Helper()
	ctx := context.Background()
	hash, _ := auth.HashPassword("pw")
	var uid, gid int64
	if err := d.tdb.Admin.QueryRow(ctx,
		`insert into apx.app_user(workspace_id, username, password_hash) values ($1, $2, $3) returning id`,
		d.ws.ID, name, hash).Scan(&uid); err != nil {
		d.t.Fatal(err)
	}
	if err := d.tdb.Admin.QueryRow(ctx,
		`insert into apx.user_group(workspace_id, name) values ($1, $2) returning id`, d.ws.ID, name).Scan(&gid); err != nil {
		d.t.Fatal(err)
	}
	d.exec(`insert into apx.group_member values ($1, $2)`, gid, uid)
	for _, p := range perms {
		d.exec(`insert into apx.group_permission values ($1, $2)`, gid, p)
	}
	_, s, err := d.svc.Login(ctx, d.ws.Name, name, "pw", netip.MustParseAddr("127.0.0.1"), http.Header{})
	if err != nil {
		d.t.Fatal(err)
	}
	return s
}

func regionCols(p *runtime.ClientPage, region string) []string {
	var out []string
	for _, r := range p.Regions {
		if r.StaticID == region {
			for _, c := range r.Columns {
				out = append(out, c.Name)
			}
		}
	}
	return out
}

func dataCols(rd *runtime.RegionData) []string {
	var out []string
	for _, c := range rd.Columns {
		out = append(out, c.Name)
	}
	return out
}

var allPerms = []string{"Order_View", "Order_Edit", "Order_UpdateStatus", "CostPrice_View"}

func TestDemoApp(t *testing.T) {
	d := newDemo(t)
	ctx := context.Background()
	admin := d.login("admin", allPerms...)
	viewer := d.login("viewer", "Order_View")

	// Seed sizes.
	if n := d.scalar("select count(*)::text from %s.customer"); n != "50" {
		t.Fatalf("customers %s", n)
	}
	if n := d.scalar("select count(*)::text from %s.orders"); n != "200" {
		t.Fatalf("orders %s", n)
	}

	// Every page renders for admin and every data region of it loads.
	for no, params := range map[int]map[string]string{
		1: nil, 2: nil, 3: {"P3_ID": "1"}, 4: {"P4_ID": "1"}, 5: {"P5_ID": "1"},
	} {
		p, err := d.eng.RenderPage(ctx, admin, 100, no, params)
		if err != nil {
			t.Fatalf("render P%d: %v", no, err)
		}
		for _, r := range p.Regions {
			switch r.Type {
			case "report", "grid", "chart":
				if _, err := d.eng.RegionData(ctx, admin, 100, no, r.StaticID, runtime.RegionDataRequest{}); err != nil {
					t.Fatalf("P%d region %s: %v", no, r.StaticID, err)
				}
			case "json_form":
				if _, _, err := d.eng.JSONFormSchema(ctx, admin, 100, no, r.StaticID, nil); err != nil {
					t.Fatalf("P%d json form %s: %v", no, r.StaticID, err)
				}
			}
		}
	}

	// P1: welcome names the user; chart counts all orders.
	p1, err := d.eng.RenderPage(ctx, admin, 100, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p1.User != "admin" {
		t.Fatalf("P1 user %q", p1.User)
	}
	chart, err := d.eng.RegionData(ctx, admin, 100, 1, "by_status", runtime.RegionDataRequest{})
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, r := range chart.Rows {
		var n json.Number
		if n, _ = r["orders"].(json.Number); n == "" {
			t.Fatalf("chart row %v", r)
		}
		i, _ := n.Int64()
		total += int(i)
	}
	if total != 200 {
		t.Fatalf("chart total %d", total)
	}

	// P2: grid pages 25 of 200; the status filter item narrows it.
	if _, err := d.eng.RenderPage(ctx, admin, 100, 2, nil); err != nil {
		t.Fatal(err)
	}
	grid, err := d.eng.RegionData(ctx, admin, 100, 2, "orders", runtime.RegionDataRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(grid.Rows) != 25 || grid.Total != 200 {
		t.Fatalf("grid rows %d total %d", len(grid.Rows), grid.Total)
	}
	want := d.scalar("select count(*)::text from %s.orders where status_id = 2")
	grid, err = d.eng.RegionData(ctx, admin, 100, 2, "orders",
		runtime.RegionDataRequest{Items: map[string]string{"P2_STATUS": "2"}})
	if err != nil {
		t.Fatal(err)
	}
	if want == "0" || want == "200" || grid.Total != int64(atoi(t, want)) {
		t.Fatalf("filtered total %d want %s", grid.Total, want)
	}

	// P3 as admin: the summary shows the estimate price.
	p3, err := d.eng.RenderPage(ctx, admin, 100, 3, map[string]string{"P3_ID": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(regionCols(p3, "summary"), "estimate_price") {
		t.Fatalf("admin P3 summary columns %v", regionCols(p3, "summary"))
	}
	sum, err := d.eng.RegionData(ctx, admin, 100, 3, "summary", runtime.RegionDataRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Rows) != 1 || sum.Rows[0]["id"] != json.Number("1") || sum.Rows[0]["estimate_price"] == nil ||
		!slices.Contains(dataCols(sum), "order_date_bs") {
		t.Fatalf("admin summary %+v", sum)
	}

	// P3 as viewer: no estimate price; P4 and P5 are forbidden.
	p3v, err := d.eng.RenderPage(ctx, viewer, 100, 3, map[string]string{"P3_ID": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(regionCols(p3v, "summary"), "estimate_price") {
		t.Fatalf("viewer P3 summary columns %v", regionCols(p3v, "summary"))
	}
	sumv, err := d.eng.RegionData(ctx, viewer, 100, 3, "summary", runtime.RegionDataRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(dataCols(sumv), "estimate_price") || len(sumv.Rows) != 1 || sumv.Rows[0]["estimate_price"] != nil {
		t.Fatalf("viewer summary %+v", sumv)
	}
	for _, b := range p3v.Buttons {
		if b.StaticID == "UPDATE_STATUS" || b.StaticID == "EDIT" {
			t.Fatalf("viewer sees button %s", b.StaticID)
		}
	}
	for no, params := range map[int]map[string]string{4: {"P4_ID": "1"}, 5: {"P5_ID": "1"}} {
		_, err := d.eng.RenderPage(ctx, viewer, 100, no, params)
		if status, _, _ := runtime.UserError(err, false); !errors.Is(err, runtime.ErrForbidden) || status != http.StatusForbidden {
			t.Fatalf("viewer P%d: %v (%d)", no, err, status)
		}
	}

	// P5: gold weight 0 is refused by order_set_status and rolls back.
	if _, err := d.eng.RenderPage(ctx, admin, 100, 5, map[string]string{"P5_ID": "1"}); err != nil {
		t.Fatal(err)
	}
	logs := d.scalar("select count(*)::text from %s.order_status_log where order_id = 1")
	stones := `{"stones":[{"stone_type":"Diamond","carat":0.25,"pcs":3}]}`
	items := map[string]string{"P5_ID": "1", "P5_STATUS": "3", "P5_CRAFTSMAN": "1",
		"P5_GOLD_WT": "0", "P5_NOTE": "to casting", "P5_STONE_DATA": stones}
	res, err := d.eng.Submit(ctx, admin, 100, 5, runtime.SubmitRequest{Button: "SAVE", Items: items})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || !slices.Equal(res.PageErrors, []string{"Gold weight must be positive"}) {
		t.Fatalf("gold 0: %+v", res)
	}
	if got := d.scalar("select count(*)::text from %s.order_status_log where order_id = 1"); got != logs {
		t.Fatalf("log rows after refused submit %s, before %s", got, logs)
	}

	// With 1.5 the status log grows, the order moves, and stone data is saved.
	items["P5_GOLD_WT"] = "1.5"
	res, err = d.eng.Submit(ctx, admin, 100, 5, runtime.SubmitRequest{Button: "SAVE", Items: items})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || !res.CloseDialog || len(res.PageErrors) > 0 || len(res.Errors) > 0 {
		t.Fatalf("gold 1.5: %+v", res)
	}
	if got := d.scalar("select count(*)::text from %s.order_status_log where order_id = 1"); got != itoa(atoi(t, logs)+1) {
		t.Fatalf("log rows %s, before %s", got, logs)
	}
	if got := d.scalar(`select concat_ws('|', status_id, craftsman_id, gold_wt_issued, note, changed_by)
		from %s.order_status_log where order_id = 1 order by id desc limit 1`); got != "3|1|1.500|to casting|admin" {
		t.Fatalf("log row %s", got)
	}
	if got := d.scalar("select concat_ws('|', status_id, stone_data->'stones'->0->>'stone_type') from %s.orders where id = 1"); got != "3|Diamond" {
		t.Fatalf("order 1 %s", got)
	}

	// P4: delivery before order date is a field error; a valid create inserts.
	if _, err := d.eng.RenderPage(ctx, admin, 100, 4, map[string]string{"clear": "1"}); err != nil {
		t.Fatal(err)
	}
	form := map[string]string{"P4_CUSTOMER": "", "P4_TYPE": "1", "P4_ORDER_DATE": "2025-05-10",
		"P4_DELIVERY_DATE": "2025-05-01", "P4_PRICE": "250000", "P4_KARAT": "22"}
	res, err = d.eng.Submit(ctx, admin, 100, 4, runtime.SubmitRequest{Button: "CREATE", Items: form})
	if err != nil {
		t.Fatal(err)
	}
	var errItems []string
	for _, e := range res.Errors {
		errItems = append(errItems, e.Item)
	}
	slices.Sort(errItems)
	if res.OK || !slices.Equal(errItems, []string{"P4_CUSTOMER", "P4_DELIVERY_DATE"}) {
		t.Fatalf("P4 invalid: %+v", res)
	}
	form["P4_CUSTOMER"], form["P4_DELIVERY_DATE"] = "7", "2025-05-20"
	res, err = d.eng.Submit(ctx, admin, 100, 4, runtime.SubmitRequest{Button: "CREATE", Items: form})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || !res.CloseDialog || res.Items["P4_ID"] == "" {
		t.Fatalf("P4 create: %+v", res)
	}
	if got := d.scalar("select concat_ws('|', customer_id, status_id, estimate_price, gold_karat) from %s.orders where id = $1",
		atoi(t, res.Items["P4_ID"])); got != "7|1|250000.00|22" {
		t.Fatalf("new order %s", got)
	}

	// Print: the job card carries BS and AD dates, lakh price and stones.
	html, err := print.Render(ctx, d.eng, admin, 100, "job_card", map[string]string{"P3_ID": "1"}, staticfile.Bases{})
	if err != nil {
		t.Fatal(err)
	}
	ad := d.scalar("select order_date::text from %s.orders where id = 1")
	price := d.scalar("select estimate_price::text from %s.orders where id = 1")
	for _, want := range []string{print.BSDate(ad), ad, print.Lakh(price), "Diamond", "@page { size: A5"} {
		if !strings.Contains(string(html), want) {
			t.Errorf("job card lacks %q:\n%s", want, html)
		}
	}
	// It shows the price, so it needs CostPrice_View like the price columns.
	out, err := print.Render(ctx, d.eng, viewer, 100, "job_card", map[string]string{"P3_ID": "1"}, staticfile.Bases{})
	if status, _, _ := runtime.UserError(err, false); !errors.Is(err, runtime.ErrForbidden) || status != http.StatusForbidden || out != nil {
		t.Fatalf("viewer job card: %v (%d) %d bytes", err, status, len(out))
	}
}

// The demo app ships static files: static/app.css and static/img/logo.png are imported with the app,
// app.yaml loads app.css for every page and the home page shows the logo through the #APP_FILES# token.
func TestDemoStaticFiles(t *testing.T) {
	d := newDemo(t)
	ctx := context.Background()
	admin := d.login("admin", allPerms...)

	metas, err := staticfile.Metas(ctx, d.tdb.Admin, d.ws.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]staticfile.Meta{}
	for _, m := range metas {
		have[m.Path] = m
	}
	for _, p := range []string{"app.css", "img/logo.png"} {
		if _, ok := have[p]; !ok {
			t.Fatalf("static file %s not imported; have %v", p, metas)
		}
	}
	if m := have["img/logo.png"]; m.Mime != "image/png" || m.Size == 0 || m.Size > 2048 {
		t.Fatalf("logo %+v", m)
	}

	app, err := yamlio.ReadDir("app")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(app.CSSFiles, []string{"#APP_FILES#app.css"}) {
		t.Fatalf("app css_files %v", app.CSSFiles)
	}

	p1, err := d.eng.RenderPage(ctx, admin, 100, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	var tmpl string
	for _, r := range p1.Regions {
		if r.StaticID == "brand" {
			tmpl, _ = r.Settings["template"].(string)
		}
	}
	if !strings.Contains(tmpl, "#APP_FILES#img/logo.png") {
		t.Fatalf("home brand region template %q", tmpl)
	}
	bases := staticfile.Bases{App: staticfile.AppBase(d.ws.Name, 100, staticfile.Version(metas))}
	want := "/static/w/" + d.ws.Name + "/app/100/v" + staticfile.Version(metas) + "/img/logo.png"
	if got := bases.Resolve(tmpl); !strings.Contains(got, want) || strings.Contains(got, "#APP_FILES#") {
		t.Fatalf("resolved %q, want it to contain %q", got, want)
	}
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			t.Fatalf("not a number: %q", s)
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
