package httpapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"apx/internal/httpapi"
)

func TestSPAFallback(t *testing.T) {
	h := httpapi.New(httpapi.Deps{Web: fstest.MapFS{
		"index.html":  {Data: []byte("<html>app</html>")},
		"assets/a.js": {Data: []byte("console.log(1)")},
	}})
	get := func(p string) (int, string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		b, _ := io.ReadAll(rec.Body)
		return rec.Code, string(b)
	}
	for p, want := range map[string]string{
		"/": "<html>app</html>", "/w/demo/login": "<html>app</html>",
		"/w/demo/app/1/page/2": "<html>app</html>", "/assets/a.js": "console.log(1)",
	} {
		if code, body := get(p); code != http.StatusOK || body != want {
			t.Errorf("%s: %d %q", p, code, body)
		}
	}
	if code, body := get("/api/nope"); code != http.StatusNotFound || body == "<html>app</html>" {
		t.Errorf("/api/nope: %d %q", code, body)
	}
}
