package httpapi_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"apx/internal/yamlio"
)

func TestPageRoute(t *testing.T) {
	e := newEnv(t)
	ws := e.workspaceWithUser("alice", "pw")
	if _, err := yamlio.ImportDir(context.Background(), e.tdb.Admin, ws.Name, "../runtime/testdata/app"); err != nil {
		t.Fatal(err)
	}
	c := e.login(ws.Name, "alice", "pw")

	res := e.do("GET", "/api/w/"+ws.Name+"/app/100/page/1", "", c, false)
	if res.StatusCode != 200 {
		t.Fatalf("page 1 status %d", res.StatusCode)
	}
	var p struct {
		Title   string `json:"title"`
		Regions []struct {
			StaticID string `json:"static_id"`
		} `json:"regions"`
	}
	if err := json.NewDecoder(res.Body).Decode(&p); err != nil || p.Title != "Home" || len(p.Regions) != 1 {
		t.Fatalf("page 1 body %+v (%v)", p, err)
	}

	for path, want := range map[string]int{
		"/app/100/page/3":  403, // auth_key Admin
		"/app/100/page/99": 404,
		"/app/100/page/x":  400,
		"/app/999/page/1":  404,
	} {
		if res := e.do("GET", "/api/w/"+ws.Name+path, "", c, false); res.StatusCode != want {
			t.Errorf("%s: status %d, want %d", path, res.StatusCode, want)
		}
	}
	if res := e.do("GET", "/api/w/"+ws.Name+"/app/100/page/1", "", nil, false); res.StatusCode != 401 {
		t.Errorf("no cookie: status %d", res.StatusCode)
	}
}

func TestRegionDataRoute(t *testing.T) {
	e := newEnv(t)
	ws := e.workspaceWithUser("alice", "pw")
	if _, err := yamlio.ImportDir(context.Background(), e.tdb.Admin, ws.Name, "../runtime/testdata/app"); err != nil {
		t.Fatal(err)
	}
	c := e.login(ws.Name, "alice", "pw")
	base := "/api/w/" + ws.Name + "/app/100/page/4/region/"

	res := e.do("POST", base+"many/data", `{"limit":5,"offset":2,"sort":[{"column":"n","desc":true}]}`, c, false)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	var d struct {
		Rows  []map[string]any `json:"rows"`
		Total int              `json:"total"`
	}
	if err := json.NewDecoder(res.Body).Decode(&d); err != nil || len(d.Rows) != 5 || d.Total != 30 || d.Rows[0]["n"] != float64(28) {
		t.Fatalf("body %+v (%v)", d, err)
	}
	for body, want := range map[string]int{
		`{"sort":[{"column":"x; drop"}]}`: 400,
		`not json`:                        400,
	} {
		if res := e.do("POST", base+"many/data", body, c, false); res.StatusCode != want {
			t.Errorf("%s: status %d want %d", body, res.StatusCode, want)
		}
	}
	if res := e.do("POST", base+"nope/data", `{}`, c, false); res.StatusCode != 404 {
		t.Errorf("unknown region: status %d", res.StatusCode)
	}
}

func TestSubmitRoutes(t *testing.T) {
	e := newEnv(t)
	ws := e.workspaceWithUser("alice", "pw")
	e.exec("set role " + ws.Schema + "; create table " + ws.Schema + `.o (id serial primary key, name text not null,
		weight numeric, secret numeric, note text, status text);
		create table ` + ws.Schema + `.city (id int, state_id int, name text);
		insert into ` + ws.Schema + `.city values (1, 1, 'Kathmandu'), (2, 2, 'Pokhara');
		create function ` + ws.Schema + `.fail_if_heavy(w numeric) returns void language sql as 'select null';
		reset role`)
	if _, err := yamlio.ImportDir(context.Background(), e.tdb.Admin, ws.Name, "../runtime/testdata/app"); err != nil {
		t.Fatal(err)
	}
	c := e.login(ws.Name, "alice", "pw")
	base := "/api/w/" + ws.Name + "/app/100/page/5/"

	var res struct {
		OK     bool              `json:"ok"`
		Items  map[string]string `json:"items"`
		Errors []struct {
			Item string `json:"item"`
		} `json:"errors"`
		Rows []struct {
			Display string `json:"display"`
		} `json:"rows"`
	}
	post := func(path, body string, want int) {
		t.Helper()
		r := e.do("POST", base+path, body, c, false)
		if r.StatusCode != want {
			t.Fatalf("%s: status %d want %d", path, r.StatusCode, want)
		}
		res = struct {
			OK     bool              `json:"ok"`
			Items  map[string]string `json:"items"`
			Errors []struct {
				Item string `json:"item"`
			} `json:"errors"`
			Rows []struct {
				Display string `json:"display"`
			} `json:"rows"`
		}{}
		_ = json.NewDecoder(r.Body).Decode(&res)
	}

	post("submit", `{"button":"CREATE","items":{"P5_NAME":"Ring"}}`, 200)
	if !res.OK || res.Items["P5_ID"] == "" {
		t.Fatalf("create %+v", res)
	}
	post("submit", `{"button":"CREATE","items":{"P5_NAME":""}}`, 200)
	if res.OK || len(res.Errors) == 0 || res.Errors[0].Item != "P5_NAME" {
		t.Fatalf("required %+v", res)
	}
	post("submit", `{"button":"NOPE"}`, 400)
	post("process/ping", `{"items":{"P5_NAME":"Ann"}}`, 200)
	if res.Items["P5_STATUS"] != "pong Ann" {
		t.Fatalf("ajax %+v", res)
	}
	post("process/nope", `{}`, 404)
	post("lov/P5_CITY", `{"items":{"P5_STATE":"2"}}`, 200)
	if len(res.Rows) != 1 || res.Rows[0].Display != "Pokhara" {
		t.Fatalf("lov %+v", res)
	}
	if r := e.do("POST", base+"submit", `{}`, c, true); r.StatusCode != 403 {
		t.Fatalf("submit without CSRF header: %d", r.StatusCode)
	}
}

// I3: JSON GET routes need X-APX-Request (a cross-site <img>/<script> GET
// must not render pages or change session state); file download and print
// are navigations and stay exempt.
func TestCSRFOnJSONGets(t *testing.T) {
	e := newEnv(t)
	ws := e.workspaceWithUser("alice", "pw")
	if _, err := yamlio.ImportDir(context.Background(), e.tdb.Admin, ws.Name, "../runtime/testdata/app"); err != nil {
		t.Fatal(err)
	}
	c := e.login(ws.Name, "alice", "pw")
	base := "/api/w/" + ws.Name
	for _, path := range []string{"/me", "/app/100/nav", "/app/100/page/1", "/app/100/page/6?P6_SHOWN=x"} {
		if res := e.do("GET", base+path, "", c, true); res.StatusCode != 403 {
			t.Errorf("%s without header: status %d, want 403", path, res.StatusCode)
		}
		if res := e.do("GET", base+path, "", c, false); res.StatusCode != 200 {
			t.Errorf("%s with header: status %d, want 200", path, res.StatusCode)
		}
	}
	if res := e.do("GET", base+"/app/100/print/card", "", c, true); res.StatusCode != 200 {
		t.Errorf("print without header: status %d, want 200", res.StatusCode)
	}
}

func TestJSONFormSchemaRoute(t *testing.T) {
	e := newEnv(t)
	ws := e.workspaceWithUser("alice", "pw")
	if _, err := yamlio.ImportDir(context.Background(), e.tdb.Admin, ws.Name, "../runtime/testdata/app"); err != nil {
		t.Fatal(err)
	}
	c := e.login(ws.Name, "alice", "pw")
	base := "/api/w/" + ws.Name + "/app/100/page/9/region/"
	res := e.do("POST", base+"jf/schema", `{"items":{"P9_TITLE":"T"}}`, c, false)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	var d struct {
		Schema   map[string]any `json:"schema"`
		UISchema map[string]any `json:"ui_schema"`
	}
	if err := json.NewDecoder(res.Body).Decode(&d); err != nil || d.Schema["title"] != "T" || d.UISchema["name"] == nil {
		t.Fatalf("body %+v (%v)", d, err)
	}
	for path, want := range map[string]int{"jf_hidden/schema": 404, "nope/schema": 404, "jf_nosql/schema": 400, "jf_empty/schema": 404} {
		if res := e.do("POST", base+path, `{}`, c, false); res.StatusCode != want {
			t.Errorf("%s: status %d want %d", path, res.StatusCode, want)
		}
	}
	if res := e.do("POST", base+"jf/schema", `{}`, nil, false); res.StatusCode != 401 {
		t.Errorf("no cookie: %d", res.StatusCode)
	}
}

// assetsApp imports the runtime test app with asset settings on the app
// and on page 1, plus static/app.css.
func (e *env) assetsApp(authKey string) (ws string) {
	e.t.Helper()
	w := e.workspaceWithUser("alice", "pw")
	dir := e.t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../runtime/testdata/app")); err != nil {
		e.t.Fatal(err)
	}
	appYAML := filepath.Join(dir, "app.yaml")
	b, err := os.ReadFile(appYAML)
	if err != nil {
		e.t.Fatal(err)
	}
	extra := "css_files:\n  - \"#APP_FILES#app.css\"\n  - \"https://cdn.example/x.css\"\n" +
		"css: \"body{background:url(#APP_FILES#bg.png)}\"\njs: \"var a='#app_files#a.js';\"\n"
	if authKey != "" {
		extra += "auth_key: " + authKey + "\n"
	}
	if err := os.WriteFile(appYAML, append(b, []byte("\n"+extra)...), 0o644); err != nil {
		e.t.Fatal(err)
	}
	p1 := filepath.Join(dir, "pages", "p00001-home.yaml")
	b, err = os.ReadFile(p1)
	if err != nil {
		e.t.Fatal(err)
	}
	pextra := "\njs_files:\n  - \"#APP_FILES#app.css\"\ncss: \"i{background:url(#WORKSPACE_FILES#w.png)}\"\n" +
		"js_onload: \"load('#APP_FILES#app.css');\"\n"
	if err := os.WriteFile(p1, append(b, []byte(pextra)...), 0o644); err != nil {
		e.t.Fatal(err)
	}
	writeStatic(e.t, dir, "app.css", []byte("body{}"))
	if _, err := yamlio.ImportDir(context.Background(), e.tdb.Admin, w.Name, dir); err != nil {
		e.t.Fatal(err)
	}
	return w.Name
}

func TestAppAssetsResolved(t *testing.T) {
	e := newEnv(t)
	ws := e.assetsApp("Admin")
	c := e.login(ws, "alice", "pw")
	if res := e.do("GET", "/api/w/"+ws+"/app/100/assets", "", c, false); res.StatusCode != 403 {
		t.Fatalf("no app auth key: status %d, want 403", res.StatusCode)
	}
	e.exec(`insert into apx.group_permission select id, 'Admin' from apx.user_group where workspace_id = (select id from apx.workspace where name = $1)`, ws)
	c = e.login(ws, "alice", "pw")
	res := e.do("GET", "/api/w/"+ws+"/app/100/assets", "", c, false)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	var a struct {
		CSSFiles []string `json:"css_files"`
		JSFiles  []string `json:"js_files"`
		CSS      string   `json:"css"`
		JS       string   `json:"js"`
		Files    struct {
			App       string `json:"app"`
			Workspace string `json:"workspace"`
		} `json:"files"`
	}
	if err := json.NewDecoder(res.Body).Decode(&a); err != nil {
		t.Fatal(err)
	}
	prefix := "/static/w/" + ws + "/app/100/v"
	if len(a.CSSFiles) != 2 || !strings.HasPrefix(a.CSSFiles[0], prefix) || !strings.HasSuffix(a.CSSFiles[0], "/app.css") ||
		a.CSSFiles[1] != "https://cdn.example/x.css" {
		t.Errorf("css_files %v", a.CSSFiles)
	}
	if !strings.HasPrefix(a.Files.App, prefix) || !strings.HasSuffix(a.Files.App, "/") {
		t.Errorf("files.app %q", a.Files.App)
	}
	if want := "body{background:url(" + a.Files.App + "bg.png)}"; a.CSS != want {
		t.Errorf("css %q want %q", a.CSS, want)
	}
	if want := "var a='" + a.Files.App + "a.js';"; a.JS != want {
		t.Errorf("js %q want %q", a.JS, want)
	}
	if a.JSFiles == nil {
		t.Errorf("js_files should be [] not null")
	}
}

func TestPageFilesResolved(t *testing.T) {
	e := newEnv(t)
	ws := e.assetsApp("")
	c := e.login(ws, "alice", "pw")
	res := e.do("GET", "/api/w/"+ws+"/app/100/page/1", "", c, false)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	var p struct {
		JSFiles  []string `json:"js_files"`
		CSS      string   `json:"css"`
		JSOnload string   `json:"js_onload"`
		Files    struct {
			App       string `json:"app"`
			Workspace string `json:"workspace"`
		} `json:"files"`
	}
	if err := json.NewDecoder(res.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p.Files.App, "/static/w/"+ws+"/app/100/v") || !strings.HasPrefix(p.Files.Workspace, "/static/w/"+ws+"/files/v") {
		t.Fatalf("files %+v", p.Files)
	}
	if want := "load('" + p.Files.App + "app.css');"; p.JSOnload != want {
		t.Errorf("js_onload %q want %q", p.JSOnload, want)
	}
	if want := "i{background:url(" + p.Files.Workspace + "w.png)}"; p.CSS != want {
		t.Errorf("css %q want %q", p.CSS, want)
	}
	if len(p.JSFiles) != 1 || p.JSFiles[0] != p.Files.App+"app.css" {
		t.Errorf("js_files %v", p.JSFiles)
	}
}

func TestAppThemeResolved(t *testing.T) {
	e := newEnv(t)
	ws := e.assetsApp("Admin")
	e.exec(`update apx.app set name = 'Acme', theme = '{"primary_color":"teal","header":{"logo":"#APP_FILES#app.css"},"nav":{"layout":"top"}}' where id = 100`)
	c := e.login(ws, "alice", "pw")
	if res := e.do("GET", "/api/w/"+ws+"/app/100/theme", "", c, false); res.StatusCode != 403 {
		t.Fatalf("no app auth key: status %d, want 403", res.StatusCode)
	}
	e.exec(`insert into apx.group_permission select id, 'Admin' from apx.user_group where workspace_id = (select id from apx.workspace where name = $1)`, ws)
	c = e.login(ws, "alice", "pw")
	res := e.do("GET", "/api/w/"+ws+"/app/100/theme", "", c, false)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	var a struct {
		Name  string `json:"name"`
		Theme struct {
			PrimaryColor string `json:"primary_color"`
			Header       struct {
				Logo string `json:"logo"`
			} `json:"header"`
			Nav struct {
				Layout string `json:"layout"`
			} `json:"nav"`
		} `json:"theme"`
	}
	if err := json.NewDecoder(res.Body).Decode(&a); err != nil {
		t.Fatal(err)
	}
	if a.Name != "Acme" || a.Theme.PrimaryColor != "teal" || a.Theme.Nav.Layout != "top" {
		t.Errorf("theme %+v", a)
	}
	prefix := "/static/w/" + ws + "/app/100/v"
	if !strings.HasPrefix(a.Theme.Header.Logo, prefix) || !strings.HasSuffix(a.Theme.Header.Logo, "/app.css") {
		t.Errorf("logo %q", a.Theme.Header.Logo)
	}
	if res := e.do("GET", "/api/w/"+ws+"/app/100/theme", "", nil, false); res.StatusCode != 401 {
		t.Errorf("no session: status %d, want 401", res.StatusCode)
	}
}
