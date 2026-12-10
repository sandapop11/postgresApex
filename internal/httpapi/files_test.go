package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"apx/internal/yamlio"
)

func (e *env) upload(ws string, c *http.Cookie, name, mime string, data []byte) *http.Response {
	e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := make(map[string][]string)
	h["Content-Disposition"] = []string{`form-data; name="file"; filename="` + name + `"`}
	h["Content-Type"] = []string{mime}
	pw, _ := mw.CreatePart(h)
	pw.Write(data)
	mw.Close()
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/w/"+ws+"/files", &buf)
	req.Header.Set("X-APX-Request", "1")
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(c)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { res.Body.Close() })
	return res
}

func TestFileRoutes(t *testing.T) {
	e := newEnv(t)
	a := e.workspaceWithUser("alice", "pw")
	b := e.workspaceWithUser("bob", "pw")
	ca, cb := e.login(a.Name, "alice", "pw"), e.login(b.Name, "bob", "pw")

	data := []byte("hello file")
	res := e.upload(a.Name, ca, "../x.txt", "text/plain", data)
	var up struct{ ID string }
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&up) != nil || up.ID == "" {
		t.Fatalf("upload status %d id %q", res.StatusCode, up.ID)
	}
	res = e.do("GET", "/api/w/"+a.Name+"/files/"+up.ID, "", ca, true) // navigation: no CSRF header
	got, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !bytes.Equal(got, data) ||
		!strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") ||
		res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("download %d %q %v", res.StatusCode, got, res.Header)
	}
	if res := e.do("GET", "/api/w/"+b.Name+"/files/"+up.ID, "", cb, false); res.StatusCode != 404 {
		t.Errorf("cross-workspace: %d", res.StatusCode)
	}
	if res := e.do("GET", "/api/w/"+a.Name+"/files/"+up.ID, "", cb, false); res.StatusCode != 401 {
		t.Errorf("foreign cookie: %d", res.StatusCode)
	}
	if res := e.do("GET", "/api/w/"+a.Name+"/files/"+up.ID, "", nil, false); res.StatusCode != 401 {
		t.Errorf("no cookie: %d", res.StatusCode)
	}
	if res := e.do("GET", "/api/w/"+a.Name+"/files/nope", "", ca, false); res.StatusCode != 404 {
		t.Errorf("bad id: %d", res.StatusCode)
	}
	if res := e.upload(a.Name, ca, "big", "application/octet-stream", make([]byte, 21<<20)); res.StatusCode != 413 {
		t.Errorf("too large: %d", res.StatusCode)
	}
	if res := e.do("POST", "/api/w/"+a.Name+"/files", "x", ca, true); res.StatusCode != 403 {
		t.Errorf("no csrf: %d", res.StatusCode)
	}
}

func TestPrintRoute(t *testing.T) {
	e := newEnv(t)
	ws := e.workspaceWithUser("alice", "pw")
	if _, err := yamlio.ImportDir(context.Background(), e.tdb.Admin, ws.Name, "../runtime/testdata/app"); err != nil {
		t.Fatal(err)
	}
	c := e.login(ws.Name, "alice", "pw")
	res := e.do("GET", "/api/w/"+ws.Name+"/app/100/print/card?P_X=9", "", c, false)
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") ||
		!strings.Contains(string(body), "12,34,567.50 2081-01-01 by alice x=9") {
		t.Fatalf("print %d %v\n%s", res.StatusCode, res.Header, body)
	}
	for path, want := range map[string]int{"/app/100/print/nope": 404, "/app/999/print/card": 404, "/app/x/print/card": 400,
		"/app/100/print/secret_card": 403} {
		if res := e.do("GET", "/api/w/"+ws.Name+path, "", c, false); res.StatusCode != want {
			t.Errorf("%s: %d want %d", path, res.StatusCode, want)
		}
	}
	if res := e.do("GET", "/api/w/"+ws.Name+"/app/100/print/card", "", nil, false); res.StatusCode != 401 {
		t.Errorf("no cookie: %d", res.StatusCode)
	}
}
