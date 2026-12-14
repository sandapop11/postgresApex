package builder_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"apx/internal/staticfile"
)

func TestStaticUploadSizeLimit(t *testing.T) {
	s := newSession(t)
	st, out := s.callRaw("PUT", "static/app/big.png", strings.Repeat("x", staticfile.MaxSize))
	if st != 200 {
		t.Fatalf("exactly 20 MB: status %d: %v", st, out)
	}
	st, out = s.callRaw("PUT", "static/app/bigger.png", strings.Repeat("x", staticfile.MaxSize+1))
	if st != 413 || out["error"] != "file is larger than 20 MB" {
		t.Fatalf("20 MB + 1: status %d: %v", st, out)
	}
	if s.exists("static/bigger.png") {
		t.Fatal("oversized file was written")
	}
}

func (s *session) putStatic(scope, path, body string) (int, map[string]any) {
	s.e.t.Helper()
	return s.callRaw("PUT", "static/"+scope+"/"+path, body)
}

func fileList(out map[string]any) []string {
	var paths []string
	for _, f := range out["files"].([]any) {
		paths = append(paths, f.(map[string]any)["path"].(string))
	}
	return paths
}

func TestStaticUploadListDelete(t *testing.T) {
	s := newSession(t)
	if st, out := s.putStatic("app", "img/logo.png", "PNGDATA"); st != 200 {
		t.Fatalf("put: %d %v", st, out)
	}
	if got := string(s.file("static/img/logo.png")); got != "PNGDATA" {
		t.Fatalf("on disk: %q", got)
	}
	out := s.mustCall("GET", "static?scope=app", nil)
	if out["configured"] != true || len(fileList(out)) != 1 || fileList(out)[0] != "img/logo.png" {
		t.Fatalf("list: %v", out)
	}
	f := out["files"].([]any)[0].(map[string]any)
	if f["mime"] != "image/png" || f["size"] != float64(7) || len(f["sha256"].(string)) != 64 {
		t.Fatalf("file info: %v", f)
	}
	if !strings.HasPrefix(out["base"].(string), "/static/w/") || !strings.HasSuffix(out["base"].(string), "/") {
		t.Fatalf("base: %v", out["base"])
	}
	s.mustCall("DELETE", "static/app/img/logo.png", nil)
	if s.exists("static/img/logo.png") {
		t.Fatal("file still on disk")
	}
	if out := s.mustCall("GET", "static?scope=app", nil); len(fileList(out)) != 0 {
		t.Fatalf("list after delete: %v", out)
	}
}

func TestStaticDeleteReferenced409(t *testing.T) {
	s := newSession(t)
	if st, out := s.putStatic("app", "app.css", "body{}"); st != 200 {
		t.Fatalf("put: %d %v", st, out)
	}
	app := s.mustCall("GET", "app", nil)
	s.mustCall("PUT", "app/assets", map[string]any{
		"css_files": []string{"#APP_FILES#app.css"}, "js_files": []string{}, "css": "", "js": "",
		"base_hash": app["app_hash"],
	})
	st, out := s.call("DELETE", "static/app/app.css", nil)
	refs, _ := out["references"].([]any)
	if st != 409 || len(refs) == 0 || refs[0].(map[string]any)["kind"] != "list" {
		t.Fatalf("delete: %d %v", st, out)
	}
	if !s.exists("static/app.css") {
		t.Fatal("file was deleted")
	}
	st, out = s.call("GET", "static-references/app?path=app.css", nil)
	refs, _ = out["references"].([]any)
	if st != 200 || len(refs) != 1 || refs[0].(map[string]any)["where"] != "app.yaml css_files" {
		t.Fatalf("references: %d %v", st, out)
	}
}

func TestStaticTextMentionDoesNotBlockDelete(t *testing.T) {
	s := newSession(t)
	s.putStatic("app", "logo.png", "x")
	app := s.mustCall("GET", "app", nil)
	s.mustCall("PUT", "app/assets", map[string]any{
		"css_files": []string{}, "js_files": []string{}, "css": ".a{background:url(#app_files#logo.png)}", "js": "",
		"base_hash": app["app_hash"],
	})
	_, out := s.call("GET", "static-references/app?path=logo.png", nil)
	refs := out["references"].([]any)
	if len(refs) != 1 || refs[0].(map[string]any)["kind"] != "text" {
		t.Fatalf("references: %v", out)
	}
	s.mustCall("DELETE", "static/app/logo.png", nil)
}

func TestStaticRejectsBadType(t *testing.T) {
	s := newSession(t)
	if st, out := s.putStatic("app", "x.html", "<b>"); st != 400 {
		t.Fatalf("x.html: %d %v", st, out)
	}
	if st, out := s.putStatic("app", "a%20b.png", "x"); st != 400 {
		t.Fatalf("bad name: %d %v", st, out)
	}
	if st, out := s.putStatic("nope", "a.png", "x"); st != 400 {
		t.Fatalf("bad scope: %d %v", st, out)
	}
	if s.exists("static/x.html") {
		t.Fatal("x.html written")
	}
}

func TestWorkspaceScopeUnconfigured(t *testing.T) {
	s := newSession(t)
	out := s.mustCall("GET", "static?scope=workspace", nil)
	if out["configured"] != false || len(fileList(out)) != 0 {
		t.Fatalf("get: %v", out)
	}
	if st, out := s.putStatic("workspace", "a.css", "x"); st != 409 {
		t.Fatalf("put: %d %v", st, out)
	}
}

func TestWorkspaceScopeConfigured(t *testing.T) {
	dir := t.TempDir()
	s := newSession(t, withWorkspaceFiles(dir))
	if st, out := s.putStatic("workspace", "shared/theme.css", "a{}"); st != 200 {
		t.Fatalf("put: %d %v", st, out)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "shared", "theme.css")); err != nil || string(b) != "a{}" {
		t.Fatalf("on disk: %q %v", b, err)
	}
	out := s.mustCall("GET", "static?scope=workspace", nil)
	if out["configured"] != true || len(fileList(out)) != 1 || !strings.Contains(out["base"].(string), "/files/v") {
		t.Fatalf("get: %v", out)
	}
	app := s.mustCall("GET", "app", nil)
	s.mustCall("PUT", "app/assets", map[string]any{
		"css_files": []string{"#WORKSPACE_FILES#shared/theme.css"}, "js_files": []string{}, "css": "", "js": "",
		"base_hash": app["app_hash"],
	})
	if st, out := s.call("DELETE", "static/workspace/shared/theme.css", nil); st != 409 {
		t.Fatalf("delete referenced: %d %v", st, out)
	}
}

func TestPutAppAssets(t *testing.T) {
	s := newSession(t)
	s.putStatic("app", "a.css", "a{}")
	s.putStatic("app", "a.js", "1")
	app := s.mustCall("GET", "app", nil)
	hash := app["app_hash"]
	body := map[string]any{
		"css_files": []string{"#APP_FILES#a.css", "https://example.com/x.css"}, "js_files": []string{"#APP_FILES#a.js"},
		"css": ".x{color:red}", "js": "console.log(1)", "base_hash": hash,
	}
	s.mustCall("PUT", "app/assets", body)
	yaml := string(s.file("app.yaml"))
	for _, want := range []string{"css_files", "#APP_FILES#a.css", "js_files", "#APP_FILES#a.js", "color:red", "console.log(1)"} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("app.yaml lacks %q:\n%s", want, yaml)
		}
	}
	assets := s.mustCall("GET", "app", nil)["assets"].(map[string]any)
	if assets["css"] != ".x{color:red}" || len(assets["css_files"].([]any)) != 2 {
		t.Fatalf("assets: %v", assets)
	}
	if st, out := s.call("PUT", "app/assets", body); st != 409 { // stale base_hash
		t.Fatalf("stale: %d %v", st, out)
	}
	body["base_hash"] = assets["css"] // wrong on purpose
	body["css_files"] = []string{"#APP_FILES#missing.css"}
	body["base_hash"] = s.mustCall("GET", "app", nil)["app_hash"]
	if st, out := s.call("PUT", "app/assets", body); st != 422 || !strings.Contains(out["error"].(string), "no such app file") {
		t.Fatalf("missing ref: %d %v", st, out)
	}
}
