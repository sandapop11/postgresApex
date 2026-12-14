package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"apx/internal/auth"
	"apx/internal/db/testdb"
	"apx/internal/files"
	"apx/internal/httpapi"
	"apx/internal/meta"
	"apx/internal/runtime"
	"apx/internal/staticfile"
	"apx/internal/workspace"
)

type env struct {
	t      *testing.T
	tdb    *testdb.DB
	srv    *httptest.Server
	auth   *auth.Service
	static *staticfile.Server
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWith(t, nil)
}

// newEnvWith is newEnv with a dev-mode event hub (nil: none).
func newEnvWith(t *testing.T, hub *httpapi.DevEvents) *env {
	t.Helper()
	tdb := testdb.New(t)
	cache := meta.NewCache(tdb.Gateway)
	svc := auth.NewService(tdb.Gateway, tdb.WS)
	static := staticfile.NewServer(tdb.Gateway)
	lctx, lcancel := context.WithCancel(context.Background())
	t.Cleanup(lcancel)
	go static.Listen(lctx)
	h := httpapi.New(httpapi.Deps{
		Static:    static,
		Auth:      svc,
		Cache:     cache,
		Engine:    runtime.NewEngine(tdb.Gateway, tdb.WS, cache, true),
		Files:     files.NewStore(tdb.Gateway, t.TempDir()),
		Dev:       true,
		DevEvents: hub,
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &env{t: t, tdb: tdb, srv: srv, auth: svc, static: static}
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.tdb.Admin.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

// workspaceWithUser creates a workspace and a user in a group with perms.
func (e *env) workspaceWithUser(user, pw string, perms ...string) workspace.Workspace {
	e.t.Helper()
	ws, err := workspace.Create(context.Background(), e.tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		e.t.Fatal(err)
	}
	hash, _ := auth.HashPassword(pw)
	e.exec(`insert into apx.app_user(workspace_id, username, password_hash) values ($1, $2, $3)`, ws.ID, user, hash)
	e.exec(`insert into apx.user_group(workspace_id, name) values ($1, 'g')`, ws.ID)
	e.exec(`insert into apx.group_member select g.id, u.id from apx.user_group g, apx.app_user u
		where g.workspace_id = $1 and u.workspace_id = $1`, ws.ID)
	for _, p := range perms {
		e.exec(`insert into apx.group_permission select id, $2 from apx.user_group where workspace_id = $1`, ws.ID, p)
	}
	return ws
}

// do sends a request with the CSRF header unless noCSRF.
func (e *env) do(method, path, body string, cookie *http.Cookie, noCSRF bool) *http.Response {
	e.t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	if !noCSRF {
		req.Header.Set("X-APX-Request", "1")
	}
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { res.Body.Close() })
	return res
}

func (e *env) login(ws, user, pw string) *http.Cookie {
	e.t.Helper()
	res := e.do("POST", "/api/w/"+ws+"/login", `{"username":"`+user+`","password":"`+pw+`"}`, nil, false)
	if res.StatusCode != 200 {
		e.t.Fatalf("login status %d", res.StatusCode)
	}
	for _, c := range res.Cookies() {
		if c.Name == "apx_session" {
			return c
		}
	}
	e.t.Fatal("no apx_session cookie")
	return nil
}

func TestLoginSetsCookie(t *testing.T) {
	e := newEnv(t)
	ws := e.workspaceWithUser("alice", "pw", "Order_View")

	res := e.do("POST", "/api/w/"+ws.Name+"/login", `{"username":"alice","password":"pw"}`, nil, false)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	var c *http.Cookie
	for _, ck := range res.Cookies() {
		if ck.Name == "apx_session" {
			c = ck
		}
	}
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie %+v", c)
	}
	var body struct {
		Username    string   `json:"username"`
		Permissions []string `json:"permissions"`
	}
	_ = json.NewDecoder(res.Body).Decode(&body)
	if body.Username != "alice" || len(body.Permissions) != 1 || body.Permissions[0] != "Order_View" {
		t.Fatalf("body %+v", body)
	}

	if res := e.do("POST", "/api/w/"+ws.Name+"/login", `{"username":"alice","password":"bad"}`, nil, false); res.StatusCode != 401 {
		t.Fatalf("bad password status %d", res.StatusCode)
	}

	if res := e.do("GET", "/api/w/"+ws.Name+"/me", "", c, false); res.StatusCode != 200 {
		t.Fatalf("me status %d", res.StatusCode)
	}
	if res := e.do("POST", "/api/w/"+ws.Name+"/logout", "", c, false); res.StatusCode != 200 {
		t.Fatalf("logout status %d", res.StatusCode)
	}
	if res := e.do("GET", "/api/w/"+ws.Name+"/me", "", c, false); res.StatusCode != 401 {
		t.Fatalf("me after logout status %d", res.StatusCode)
	}
}

// /me (and the login response) lists the workspace's apps the user may
// open, with their home pages, so the SPA can land after login.
func TestMeListsApps(t *testing.T) {
	e := newEnv(t)
	ws := e.workspaceWithUser("alice", "pw", "Order_View")
	other := e.workspaceWithUser("bob", "pw")
	e.exec(`insert into apx.app(id, workspace_id, name, home_page) values (100, $1, 'Demo', 3)`, ws.ID)
	e.exec(`insert into apx.app(id, workspace_id, name, auth_key) values (101, $1, 'Admin app', 'Admin')`, ws.ID)
	e.exec(`insert into apx.app(id, workspace_id, name) values (102, $1, 'Elsewhere')`, other.ID)

	type appInfo struct {
		ID       int    `json:"id"`
		Name     string `json:"name"`
		HomePage int    `json:"home_page"`
	}
	var body struct {
		Apps []appInfo `json:"apps"`
	}
	res := e.do("POST", "/api/w/"+ws.Name+"/login", `{"username":"alice","password":"pw"}`, nil, false)
	if res.StatusCode != 200 {
		t.Fatalf("login status %d", res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Apps) != 1 || body.Apps[0] != (appInfo{100, "Demo", 3}) {
		t.Fatalf("login apps %+v", body.Apps)
	}
	var c *http.Cookie
	for _, ck := range res.Cookies() {
		if ck.Name == "apx_session" {
			c = ck
		}
	}
	res = e.do("GET", "/api/w/"+ws.Name+"/me", "", c, false)
	body.Apps = nil
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Apps) != 1 || body.Apps[0].ID != 100 {
		t.Fatalf("me apps %+v", body.Apps)
	}
}

func TestCSRFHeaderRequired(t *testing.T) {
	e := newEnv(t)
	ws := e.workspaceWithUser("alice", "pw")
	res := e.do("POST", "/api/w/"+ws.Name+"/login", `{"username":"alice","password":"pw"}`, nil, true)
	if res.StatusCode != 403 {
		t.Fatalf("status %d, want 403", res.StatusCode)
	}
}

func TestSessionBoundToWorkspace(t *testing.T) {
	e := newEnv(t)
	a := e.workspaceWithUser("alice", "pw")
	b := e.workspaceWithUser("bob", "pw")
	c := e.login(a.Name, "alice", "pw")
	if res := e.do("GET", "/api/w/"+b.Name+"/me", "", c, false); res.StatusCode != 401 {
		t.Fatalf("cross-workspace session status %d, want 401", res.StatusCode)
	}
}

func TestNavFilteredByPermission(t *testing.T) {
	e := newEnv(t)
	ws := e.workspaceWithUser("alice", "pw", "Order_View")
	e.exec(`insert into apx.app(id, workspace_id, name) values (100, $1, 'Demo')`, ws.ID)
	e.exec(`insert into apx.nav_entry(app_id, static_id, parent_static_id, seq, label, target, auth_key) values
		(100, 'home', '', 10, 'Home', '{"page":1}', ''),
		(100, 'orders', '', 20, 'Orders', '{"page":2}', 'Order_View'),
		(100, 'admin', '', 30, 'Admin', '{"page":9}', 'Admin'),
		(100, 'order_new', 'orders', 10, 'New order', '{"page":4}', ''),
		(100, 'users', 'admin', 10, 'Users', '{"page":10}', '')`)
	c := e.login(ws.Name, "alice", "pw")

	res := e.do("GET", "/api/w/"+ws.Name+"/app/100/nav", "", c, false)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	var nav []struct {
		StaticID string `json:"static_id"`
		Children []struct {
			StaticID string `json:"static_id"`
		} `json:"children"`
	}
	if err := json.NewDecoder(res.Body).Decode(&nav); err != nil {
		t.Fatal(err)
	}
	if len(nav) != 2 || nav[0].StaticID != "home" || nav[1].StaticID != "orders" {
		t.Fatalf("nav %+v", nav)
	}
	if len(nav[1].Children) != 1 || nav[1].Children[0].StaticID != "order_new" {
		t.Fatalf("children %+v", nav[1].Children)
	}
}

// I5: too many failed logins → 429 with Retry-After.
func TestLoginThrottled429(t *testing.T) {
	e := newEnv(t)
	ws := e.workspaceWithUser("alice", "pw")
	e.auth.Throttle = auth.NewThrottle(time.Minute, 100, 2)
	for range 2 {
		if res := e.do("POST", "/api/w/"+ws.Name+"/login", `{"username":"alice","password":"bad"}`, nil, false); res.StatusCode != 401 {
			t.Fatalf("bad password: %d", res.StatusCode)
		}
	}
	res := e.do("POST", "/api/w/"+ws.Name+"/login", `{"username":"alice","password":"pw"}`, nil, false)
	if res.StatusCode != 429 || res.Header.Get("Retry-After") != "60" {
		t.Fatalf("throttled login: %d Retry-After=%q", res.StatusCode, res.Header.Get("Retry-After"))
	}
}

// The builder and the app preview live in different workspaces but one
// browser: each login's cookie is scoped to its own workspace path.
func TestCookiePerWorkspace(t *testing.T) {
	e := newEnv(t)
	a := e.workspaceWithUser("alice", "pw")
	b := e.workspaceWithUser("bob", "pw")
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	send := func(method, path, body string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
		req.Header.Set("X-APX-Request", "1")
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
	sessionCookie := func(res *http.Response) *http.Cookie {
		for _, c := range res.Cookies() {
			if c.Name == "apx_session" {
				return c
			}
		}
		return nil
	}
	for _, c := range []struct{ ws, user string }{{a.Name, "alice"}, {b.Name, "bob"}} {
		res := send("POST", "/api/w/"+c.ws+"/login", `{"username":"`+c.user+`","password":"pw"}`)
		if res.StatusCode != 200 {
			t.Fatalf("login %s: %d", c.user, res.StatusCode)
		}
		if ck := sessionCookie(res); ck == nil || ck.Path != "/api/w/"+c.ws+"/" {
			t.Fatalf("login cookie %+v", ck)
		}
	}
	for _, c := range []struct{ ws, user string }{{a.Name, "alice"}, {b.Name, "bob"}} {
		res := send("GET", "/api/w/"+c.ws+"/me", "")
		if res.StatusCode != 200 {
			t.Fatalf("me %s: %d", c.user, res.StatusCode)
		}
		var body struct {
			Username string `json:"username"`
		}
		_ = json.NewDecoder(res.Body).Decode(&body)
		if body.Username != c.user {
			t.Fatalf("me in %s: %q, want %s", c.ws, body.Username, c.user)
		}
	}
	res := send("POST", "/api/w/"+a.Name+"/logout", "")
	if ck := sessionCookie(res); ck == nil || ck.Path != "/api/w/"+a.Name+"/" || ck.MaxAge >= 0 {
		t.Fatalf("logout cookie %+v", ck)
	}
	if res := send("GET", "/api/w/"+b.Name+"/me", ""); res.StatusCode != 200 {
		t.Fatalf("bob after alice logout: %d", res.StatusCode)
	}
}

// A browser from before per-workspace cookies may still hold a Path=/
// apx_session next to the new one: logout ends both sessions and clears both
// cookies, so the legacy one cannot keep the browser signed in.
func TestLogoutEndsLegacyRootCookie(t *testing.T) {
	e := newEnv(t)
	ws := e.workspaceWithUser("alice", "pw")
	current := e.login(ws.Name, "alice", "pw")
	legacy := e.login(ws.Name, "alice", "pw")

	req, _ := http.NewRequest("POST", e.srv.URL+"/api/w/"+ws.Name+"/logout", nil)
	req.Header.Set("X-APX-Request", "1")
	req.AddCookie(&http.Cookie{Name: "apx_session", Value: current.Value})
	req.AddCookie(&http.Cookie{Name: "apx_session", Value: legacy.Value})
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("logout status %d", res.StatusCode)
	}
	cleared := map[string]bool{}
	for _, c := range res.Cookies() {
		if c.Name == "apx_session" && c.MaxAge < 0 {
			cleared[c.Path] = true
		}
	}
	if !cleared["/api/w/"+ws.Name+"/"] || !cleared["/"] {
		t.Fatalf("cleared cookie paths %v", cleared)
	}
	for name, c := range map[string]*http.Cookie{"current": current, "legacy": legacy} {
		if res := e.do("GET", "/api/w/"+ws.Name+"/me", "", c, false); res.StatusCode != 401 {
			t.Fatalf("%s session after logout: %d", name, res.StatusCode)
		}
	}
}
