package builder_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"apx/internal/appdir"
	"apx/internal/auth"
	"apx/internal/builder"
	"apx/internal/db/testdb"
	"apx/internal/files"
	"apx/internal/httpapi"
	"apx/internal/meta"
	"apx/internal/runtime"
	"apx/internal/workspace"
	"apx/internal/yamlio"
)

// Tests in this package must not use t.Parallel: Bootstrap creates the real
// workspace "builder" (cluster-global role ws_builder), which testdb drops
// again on cleanup, so only one test may hold it at a time.

// defaultAppDir is the app copied into the target workspace unless
// withAppDir says otherwise.
const defaultAppDir = "../runtime/testdata/app"

// env is a test database with a target workspace holding a temp copy of an
// app dir (imported), an appdir.Dir over it, an httptest server over
// httpapi.New, and helpers for builder users. Bootstrap is separate
// (bootstrap) so tests can choose.
type env struct {
	t      *testing.T
	tdb    *testdb.DB
	srv    *httptest.Server
	auth   *auth.Service
	api    *builder.API // nil without Deps.Builder
	dir    *appdir.Dir
	appDir string // temp copy of the app dir; dir.Path
	target workspace.Workspace
	appID  int // set once from the initial import; never written afterwards

	mu   sync.Mutex
	errs []error // appdir OnError reports; see importErrors
}

// importErrors returns the errors appdir reported through OnError so far.
// Tests that trigger failures on purpose inspect this instead of failing.
func (e *env) importErrors() []error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]error(nil), e.errs...)
}

type envOpts struct {
	srcDir    string
	noBuilder bool
	filesDir  string
}

type envOpt func(*envOpts)

// withAppDir copies this app dir instead of the default one.
func withAppDir(src string) envOpt { return func(o *envOpts) { o.srcDir = src } }

// withWorkspaceFiles configures the workspace files directory dir.
func withWorkspaceFiles(dir string) envOpt { return func(o *envOpts) { o.filesDir = dir } }

// withoutBuilderAPI leaves Deps.Builder nil.
func withoutBuilderAPI() envOpt { return func(o *envOpts) { o.noBuilder = true } }

func newEnv(t *testing.T, opts ...envOpt) *env {
	t.Helper()
	o := envOpts{srcDir: defaultAppDir}
	for _, f := range opts {
		f(&o)
	}
	ctx := context.Background()
	tdb := testdb.New(t)

	appDir := filepath.Join(t.TempDir(), "app")
	if err := os.CopyFS(appDir, os.DirFS(o.srcDir)); err != nil {
		t.Fatal(err)
	}
	target, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, tdb: tdb, auth: auth.NewService(tdb.Gateway, tdb.WS), appDir: appDir, target: target}
	cache := meta.NewCache(tdb.Gateway)
	e.dir = &appdir.Dir{Path: appDir, Workspace: target.Name, Admin: tdb.Admin,
		OnImport: cache.Invalidate,
		OnError: func(err error) {
			e.mu.Lock()
			defer e.mu.Unlock()
			e.errs = append(e.errs, err)
		},
	}
	if err := e.dir.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	initial, err := yamlio.ReadDir(appDir)
	if err != nil {
		t.Fatal(err)
	}
	e.appID = initial.ID

	deps := httpapi.Deps{
		Auth:   e.auth,
		Cache:  cache,
		Engine: runtime.NewEngine(tdb.Gateway, tdb.WS, cache, true),
		Files:  files.NewStore(tdb.Gateway, t.TempDir()),
		Dev:    true,
	}
	if !o.noBuilder {
		var fd *appdir.FilesDir
		if o.filesDir != "" {
			fd = &appdir.FilesDir{Path: o.filesDir, Workspace: target.Name, Admin: tdb.Admin, OnImport: func() {}}
		}
		e.api = builder.New(e.dir, fd, tdb.Gateway, tdb.WS)
		deps.Builder = e.api
	}
	e.srv = httptest.NewServer(httpapi.New(deps))
	t.Cleanup(e.srv.Close)
	return e
}

// bootstrap creates the builder workspace and imports the builder app.
func (e *env) bootstrap() {
	e.t.Helper()
	if err := builder.Bootstrap(context.Background(), e.tdb.Admin, testdb.WorkspaceSecret); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.tdb.Admin.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

// addUser creates user in workspace ws (by name) in a group of its own that
// holds perms.
func (e *env) addUser(ws, user, pw string, perms ...string) {
	e.t.Helper()
	hash, err := auth.HashPassword(pw)
	if err != nil {
		e.t.Fatal(err)
	}
	e.exec(`insert into apx.app_user(workspace_id, username, password_hash)
		select id, $2, $3 from apx.workspace where name = $1`, ws, user, hash)
	e.exec(`insert into apx.user_group(workspace_id, name) select id, $2 from apx.workspace where name = $1`, ws, user)
	e.exec(`insert into apx.group_member
		select g.id, u.id from apx.user_group g join apx.app_user u on u.workspace_id = g.workspace_id and u.username = g.name
		join apx.workspace w on w.id = g.workspace_id where w.name = $1 and g.name = $2`, ws, user)
	for _, p := range perms {
		e.exec(`insert into apx.group_permission select g.id, $3 from apx.user_group g
			join apx.workspace w on w.id = g.workspace_id where w.name = $1 and g.name = $2`, ws, user, p)
	}
}

// addBuilderUser creates a user in the builder workspace; withPermission
// grants the Builder permission. Call bootstrap first.
func (e *env) addBuilderUser(user, pw string, withPermission bool) {
	e.t.Helper()
	var perms []string
	if withPermission {
		perms = append(perms, builder.PermissionKey)
	}
	e.addUser("builder", user, pw, perms...)
}

// addTargetUser creates a user in the target workspace.
func (e *env) addTargetUser(user, pw string, perms ...string) {
	e.t.Helper()
	e.addUser(e.target.Name, user, pw, perms...)
}

// do sends a request with the CSRF header (X-APX-Request: 1) and a JSON
// content type.
func (e *env) do(method, path, body string, cookie *http.Cookie) *http.Response {
	e.t.Helper()
	return e.send(method, path, body, cookie, true)
}

// doNoCSRF is do without the CSRF header.
func (e *env) doNoCSRF(method, path, body string, cookie *http.Cookie) *http.Response {
	e.t.Helper()
	return e.send(method, path, body, cookie, false)
}

func (e *env) send(method, path, body string, cookie *http.Cookie, csrf bool) *http.Response {
	e.t.Helper()
	req, err := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	if err != nil {
		e.t.Fatal(err)
	}
	if csrf {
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

// login returns the session cookie of user in workspace ws.
func (e *env) login(ws, user, pw string) *http.Cookie {
	e.t.Helper()
	res := e.do("POST", "/api/w/"+ws+"/login", `{"username":"`+user+`","password":"`+pw+`"}`, nil)
	if res.StatusCode != 200 {
		b, _ := io.ReadAll(res.Body)
		e.t.Fatalf("login %s/%s: status %d: %s", ws, user, res.StatusCode, b)
	}
	for _, c := range res.Cookies() {
		if c.Name == "apx_session" {
			return c
		}
	}
	e.t.Fatal("no apx_session cookie")
	return nil
}
