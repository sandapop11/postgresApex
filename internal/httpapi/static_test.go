package httpapi_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"apx/internal/db/testdb"
	"apx/internal/staticfile"
	"apx/internal/workspace"
	"apx/internal/yamlio"
)

const cssBody = "body{color:red}"

// staticApp imports the runtime test app with static/app.css and a
// workspace-scope logo.svg; it returns the workspace name.
func (e *env) staticApp(css string) string {
	e.t.Helper()
	ws, err := workspace.Create(context.Background(), e.tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		e.t.Fatal(err)
	}
	dir := e.t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../runtime/testdata/app")); err != nil {
		e.t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(dir, "static", "css"), 0o755)
	os.WriteFile(filepath.Join(dir, "static", "css", "app.css"), []byte(css), 0o644)
	if _, err := yamlio.ImportDir(context.Background(), e.tdb.Admin, ws.Name, dir); err != nil {
		e.t.Fatal(err)
	}
	f, _ := staticfile.New("logo.svg", []byte("<svg/>"))
	if err := staticfile.ImportWorkspace(context.Background(), e.tdb.Admin, ws.Name, []staticfile.File{f}); err != nil {
		e.t.Fatal(err)
	}
	return ws.Name
}

func (e *env) get(path string, hdr ...string) *http.Response {
	e.t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { res.Body.Close() })
	return res
}

func (e *env) appBase(ws string) string {
	b, err := e.static.Bases(context.Background(), ws, 100)
	if err != nil {
		e.t.Fatal(err)
	}
	return b.App
}

func TestStaticServeCurrentVersion(t *testing.T) {
	e := newEnv(t)
	ws := e.staticApp(cssBody)
	res := e.get(e.appBase(ws) + "css/app.css")
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || string(body) != cssBody {
		t.Fatalf("status %d body %q", res.StatusCode, body)
	}
	sum := sha256.Sum256([]byte(cssBody))
	want := map[string]string{
		"Content-Type":           "text/css; charset=utf-8",
		"Cache-Control":          "public, max-age=31536000, immutable",
		"X-Content-Type-Options": "nosniff",
		"ETag":                   `"` + hex.EncodeToString(sum[:]) + `"`,
	}
	for k, v := range want {
		if got := res.Header.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if res.Header.Get("Content-Disposition") != "" {
		t.Error("unexpected Content-Disposition")
	}
	// workspace scope
	b, _ := e.static.Bases(context.Background(), ws, 100)
	res = e.get(b.Workspace + "logo.svg")
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("workspace file: %d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
}

func TestStaticServeStaleVersion(t *testing.T) {
	e := newEnv(t)
	ws := e.staticApp(cssBody)
	res := e.get("/static/w/" + ws + "/app/100/v0000000000/css/app.css")
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || string(body) != cssBody || res.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("status %d cc %q body %q", res.StatusCode, res.Header.Get("Cache-Control"), body)
	}
}

func TestStaticIfNoneMatch(t *testing.T) {
	e := newEnv(t)
	ws := e.staticApp(cssBody)
	sum := sha256.Sum256([]byte(cssBody))
	res := e.get(e.appBase(ws)+"css/app.css", "If-None-Match", `"`+hex.EncodeToString(sum[:])+`"`)
	if res.StatusCode != 304 {
		t.Fatalf("status %d", res.StatusCode)
	}
}

func TestStaticCrossWorkspace404(t *testing.T) {
	e := newEnv(t)
	ws := e.staticApp(cssBody)
	other, err := workspace.Create(context.Background(), e.tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := e.static.Bases(context.Background(), ws, 100)
	_ = b
	if res := e.get("/static/w/" + other.Name + "/app/100/v0000000000/css/app.css"); res.StatusCode != 404 {
		t.Errorf("app cross-ws: %d", res.StatusCode)
	}
	if res := e.get("/static/w/" + other.Name + "/files/v0000000000/logo.svg"); res.StatusCode != 404 {
		t.Errorf("ws cross-ws: %d", res.StatusCode)
	}
	if res := e.get("/static/w/nonexistent/files/v0000000000/logo.svg"); res.StatusCode != 404 {
		t.Errorf("unknown ws: %d", res.StatusCode)
	}
}

func TestStaticMissingAnd404Path(t *testing.T) {
	e := newEnv(t)
	ws := e.staticApp(cssBody)
	base := e.appBase(ws)
	for _, p := range []string{"nope.css", "css/../app.css", "../x.css", "css/", "a%2f..%2fb.css", "bad name.css"} {
		if res := e.get(base + p); res.StatusCode != 404 {
			t.Errorf("%q: %d", p, res.StatusCode)
		}
	}
}

func TestStaticInvalidatedOnImport(t *testing.T) {
	e := newEnv(t)
	ws := e.staticApp(cssBody)
	old := e.appBase(ws)
	if res := e.get(old + "css/app.css"); res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	dir := t.TempDir()
	os.CopyFS(dir, os.DirFS("../runtime/testdata/app"))
	os.MkdirAll(filepath.Join(dir, "static", "css"), 0o755)
	os.WriteFile(filepath.Join(dir, "static", "css", "app.css"), []byte("body{color:blue}"), 0o644)
	if _, err := yamlio.ImportDir(context.Background(), e.tdb.Admin, ws, dir); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	var cur string
	for time.Now().Before(deadline) {
		cur = e.appBase(ws)
		if cur != old {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if cur == old {
		t.Fatal("version did not change within 2s")
	}
	res := e.get(cur + "css/app.css")
	body, _ := io.ReadAll(res.Body)
	if string(body) != "body{color:blue}" {
		t.Fatalf("body %q", body)
	}
}
