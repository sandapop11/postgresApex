package builder_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"apx/internal/yamlio"
)

const demoApp = "../../demo/app"

// session is a logged-in builder user with helpers for the builder routes.
type session struct {
	e      *env
	cookie *http.Cookie
}

func newSession(t *testing.T, opts ...envOpt) *session {
	t.Helper()
	e := newEnv(t, opts...)
	e.bootstrap()
	e.addBuilderUser("dev", "pw", true)
	return &session{e: e, cookie: e.login("builder", "dev", "pw")}
}

// call sends method to builder route path with a JSON body (nil = none) and
// returns the status and decoded JSON object.
func (s *session) call(method, path string, body any) (int, map[string]any) {
	s.e.t.Helper()
	var b string
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			s.e.t.Fatal(err)
		}
		b = string(raw)
	}
	return s.callRaw(method, path, b)
}

func (s *session) callRaw(method, path, body string) (int, map[string]any) {
	s.e.t.Helper()
	res := s.e.do(method, "/api/w/builder/builder/"+path, body, s.cookie)
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		s.e.t.Fatal(err)
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		s.e.t.Fatalf("%s %s: status %d, body not JSON: %s", method, path, res.StatusCode, raw)
	}
	return res.StatusCode, out
}

func (s *session) mustCall(method, path string, body any) map[string]any {
	s.e.t.Helper()
	st, out := s.call(method, path, body)
	if st != 200 {
		s.e.t.Fatalf("%s %s: status %d: %v", method, path, st, out)
	}
	return out
}

func (s *session) file(rel string) []byte {
	s.e.t.Helper()
	b, err := os.ReadFile(filepath.Join(s.e.appDir, filepath.FromSlash(rel)))
	if err != nil {
		s.e.t.Fatal(err)
	}
	return b
}

func (s *session) exists(rel string) bool {
	_, err := os.Stat(filepath.Join(s.e.appDir, filepath.FromSlash(rel)))
	return err == nil
}

// snapshot maps every file under the app dir (slash paths) to its bytes.
func (s *session) snapshot() map[string]string {
	s.e.t.Helper()
	out := map[string]string{}
	root := s.e.appDir
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(root, p)
		out[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		s.e.t.Fatal(err)
	}
	return out
}

func (s *session) dbTitle(app, no int) string {
	s.e.t.Helper()
	var title string
	if err := s.e.tdb.Admin.QueryRow(context.Background(),
		"select title from apx.page where app_id = $1 and page_no = $2", app, no).Scan(&title); err != nil {
		s.e.t.Fatal(err)
	}
	return title
}

func (s *session) dbPageCount(app, no int) int {
	s.e.t.Helper()
	var n int
	if err := s.e.tdb.Admin.QueryRow(context.Background(),
		"select count(*) from apx.page where app_id = $1 and page_no = $2", app, no).Scan(&n); err != nil {
		s.e.t.Fatal(err)
	}
	return n
}

func pageOf(out map[string]any) map[string]any { return out["page"].(map[string]any) }

func TestPageRoundTrip(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	got := s.mustCall("GET", "page/1", nil)
	page := pageOf(got)
	page["title"] = "Home renamed"
	out := s.mustCall("PUT", "page/1", map[string]any{"page": page, "base_hash": got["hash"]})
	if out["file"] != "pages/p00001-home.yaml" {
		t.Fatalf("file = %v", out["file"])
	}

	again := s.mustCall("GET", "page/1", nil)
	if pageOf(again)["title"] != "Home renamed" {
		t.Fatalf("title = %v", pageOf(again)["title"])
	}
	if again["hash"] != out["hash"] {
		t.Fatalf("hash %v != PUT hash %v", again["hash"], out["hash"])
	}
	if s.dbTitle(s.e.appID, 1) != "Home renamed" {
		t.Fatal("database not updated")
	}

	// The file on disk is exactly the encoder's output for the page read back
	// from it, and that page is what GET returned.
	l, err := yamlio.ReadFS(os.DirFS(s.e.appDir))
	if err != nil {
		t.Fatal(err)
	}
	want, err := yamlio.EncodePage(l.App.Pages[1])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(s.file("pages/p00001-home.yaml"), want) {
		t.Fatal("file on disk is not EncodePage output")
	}
	raw, _ := json.Marshal(l.App.Pages[1])
	var fromDisk map[string]any
	if err := json.Unmarshal(raw, &fromDisk); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromDisk, pageOf(again)) {
		t.Fatalf("page on disk differs from GET page:\n%v\n%v", fromDisk, pageOf(again))
	}
	if errs := s.e.importErrors(); len(errs) != 0 {
		t.Fatalf("import errors: %v", errs)
	}
}

func TestSaveConflict(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	got := s.mustCall("GET", "page/1", nil)
	file := filepath.Join(s.e.appDir, "pages", "p00001-home.yaml")
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, append(b, []byte("# hand edit\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	st, out := s.call("PUT", "page/1", map[string]any{"page": got["page"], "base_hash": got["hash"]})
	if st != 409 {
		t.Fatalf("status %d: %v", st, out)
	}
	cur, err := s.e.dir.Hash("pages/p00001-home.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if out["current_hash"] != cur || cur == "" || out["error"] == nil {
		t.Fatalf("body = %v, current hash %s", out, cur)
	}
	if !strings.HasSuffix(string(s.file("pages/p00001-home.yaml")), "# hand edit\n") {
		t.Fatal("hand edit was overwritten")
	}
}

func TestSaveInvalidWritesNothing(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	got := s.mustCall("GET", "page/4", nil)
	before := s.snapshot()
	titleBefore := s.dbTitle(s.e.appID, 4)

	clone := func() map[string]any {
		raw, _ := json.Marshal(got["page"])
		var p map[string]any
		_ = json.Unmarshal(raw, &p)
		p["title"] = "changed"
		return p
	}
	dupRegion := clone()
	regions := dupRegion["regions"].([]any)
	dupRegion["regions"] = append(regions, regions[0])
	badSpan := clone()
	badSpan["items"].([]any)[0].(map[string]any)["col_span"] = 13
	unknown := clone()
	unknown["colour"] = "red"

	cases := []struct {
		name string
		page map[string]any
		want int
	}{
		{"duplicate region static id", dupRegion, 422},
		{"col_span 13", badSpan, 422},
		{"unknown field", unknown, 400},
	}
	for _, c := range cases {
		st, out := s.call("PUT", "page/4", map[string]any{"page": c.page, "base_hash": got["hash"]})
		if st != c.want || out["error"] == nil {
			t.Errorf("%s: status %d, want %d: %v", c.name, st, c.want, out)
		}
	}
	if !reflect.DeepEqual(before, s.snapshot()) {
		t.Error("files changed")
	}
	if s.dbTitle(s.e.appID, 4) != titleBefore {
		t.Error("database title changed")
	}
}

func TestRenumberAndRename(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	got := s.mustCall("GET", "page/4", nil)
	before := s.snapshot()

	page := pageOf(got)
	page["no"] = 9
	page["alias"] = "x"
	out := s.mustCall("PUT", "page/4", map[string]any{"page": page, "base_hash": got["hash"]})
	if out["file"] != "pages/p00009-x.yaml" {
		t.Fatalf("file = %v", out["file"])
	}
	if !s.exists("pages/p00009-x.yaml") || s.exists("pages/p00004-order-form.yaml") {
		t.Fatal("expected new file present and old file gone")
	}
	after := s.snapshot()
	for name, content := range before {
		if name == "pages/p00004-order-form.yaml" {
			continue
		}
		if after[name] != content {
			t.Errorf("%s changed", name)
		}
	}
	if len(after) != len(before) {
		t.Errorf("file count %d, want %d", len(after), len(before))
	}
	if s.dbPageCount(s.e.appID, 4) != 0 || s.dbPageCount(s.e.appID, 9) != 1 {
		t.Error("database not renumbered")
	}
	// Item names are left alone.
	moved := s.mustCall("GET", "page/9", nil)
	items := pageOf(moved)["items"].([]any)
	if items[0].(map[string]any)["name"] != "P4_ID" {
		t.Fatalf("item renamed: %v", items[0])
	}
	l, err := yamlio.ReadFS(os.DirFS(s.e.appDir))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := yamlio.EncodePage(l.App.Pages[9])
	if !bytes.Equal(s.file("pages/p00009-x.yaml"), want) || l.App.Pages[9].Alias != "x" {
		t.Fatal("renumbered file is not canonical EncodePage output")
	}

	// Renumber onto an existing page is refused and writes nothing.
	snap := s.snapshot()
	p1 := s.mustCall("GET", "page/1", nil)
	pg := pageOf(p1)
	pg["no"] = 2
	st, res := s.call("PUT", "page/1", map[string]any{"page": pg, "base_hash": p1["hash"]})
	if st != 422 {
		t.Fatalf("status %d: %v", st, res)
	}
	if !reflect.DeepEqual(snap, s.snapshot()) {
		t.Fatal("files changed by refused renumber")
	}
}

func TestHandNamedFileKept(t *testing.T) {
	e := newEnv(t, withAppDir(demoApp))
	hand := filepath.Join(e.appDir, "pages", "p00004-order form.yaml")
	if err := os.Rename(filepath.Join(e.appDir, "pages", "p00004-order-form.yaml"), hand); err != nil {
		t.Fatal(err)
	}
	if err := e.dir.Reimport(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.bootstrap()
	e.addBuilderUser("dev", "pw", true)
	s := &session{e: e, cookie: e.login("builder", "dev", "pw")}

	got := s.mustCall("GET", "page/4", nil)
	if got["file"] != "pages/p00004-order form.yaml" {
		t.Fatalf("file = %v", got["file"])
	}
	page := pageOf(got)
	page["title"] = "Order (edited)"
	out := s.mustCall("PUT", "page/4", map[string]any{"page": page, "base_hash": got["hash"]})
	if out["file"] != "pages/p00004-order form.yaml" {
		t.Fatalf("file after save = %v", out["file"])
	}
	if s.exists("pages/p00004-order-form.yaml") {
		t.Fatal("a second file was created")
	}
	if !strings.Contains(string(s.file("pages/p00004-order form.yaml")), "Order (edited)") {
		t.Fatal("hand-named file not updated")
	}
}

func TestDeleteNeedsConfirm(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	got := s.mustCall("GET", "page/2", nil)
	hash := got["hash"].(string)
	q := func(confirm bool) string {
		v := url.Values{"base_hash": {hash}}
		if confirm {
			v.Set("confirm", "1")
		}
		return "page/2?" + v.Encode()
	}

	st, out := s.call("DELETE", q(false), nil)
	if st != 409 {
		t.Fatalf("status %d: %v", st, out)
	}
	refs, _ := out["references"].([]any)
	foundNav := false
	for _, r := range refs {
		if r.(map[string]any)["file"] == "app.yaml" {
			foundNav = true
		}
	}
	if !foundNav || len(refs) < 2 {
		t.Fatalf("references = %v", refs)
	}
	if !s.exists("pages/p00002-orders.yaml") || s.dbPageCount(s.e.appID, 2) != 1 {
		t.Fatal("page deleted without confirmation")
	}

	s.mustCall("DELETE", q(true), nil)
	if s.exists("pages/p00002-orders.yaml") || s.dbPageCount(s.e.appID, 2) != 0 {
		t.Fatal("page not deleted")
	}
	// References are never rewritten: the nav entry still points at page 2.
	if !strings.Contains(string(s.file("app.yaml")), "page: 2") {
		t.Fatal("app.yaml was rewritten")
	}
	if st, _ := s.call("GET", "page/2", nil); st != 404 {
		t.Fatalf("GET deleted page: %d", st)
	}
}

func TestDeleteConflict(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	st, out := s.call("DELETE", "page/5?confirm=1&base_hash=stale", nil)
	if st != 409 || out["current_hash"] == nil {
		t.Fatalf("status %d: %v", st, out)
	}
}

func TestFilePathRejected(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	before := s.snapshot()
	parent := filepath.Dir(s.e.appDir)
	parentBefore, _ := os.ReadDir(parent)

	bad := []string{
		"", "pages/", "pages", "pages/x.yml", "app.yml", "other.yaml", "app.yaml/", "/app.yaml",
		"../app.yaml", "../x.yaml", "pages/../app.yaml", "pages/../../x.yaml", "pages/..x.yaml", "pages/x..yaml",
		"pages/a/b.yaml", "pages//x.yaml", `pages\x.yaml`, `pages/..\x.yaml`, `..\x.yaml`,
		"/etc/passwd", "APP.YAML", "App.yaml", "C:/x.yaml", `C:\x.yaml`, "pages/.yaml/..", "app.yaml/../x.yaml", "pages/x.yaml\x00",
	}
	for _, p := range bad {
		q := "file?path=" + url.QueryEscape(p)
		if st, out := s.call("GET", q, nil); st != 400 {
			t.Errorf("GET %q: status %d: %v", p, st, out)
		}
		if st, out := s.call("PUT", "file", map[string]any{"path": p, "content": "x: 1\n", "base_hash": ""}); st != 400 {
			t.Errorf("PUT %q: status %d: %v", p, st, out)
		}
	}
	if !reflect.DeepEqual(before, s.snapshot()) {
		t.Error("app dir changed")
	}
	parentAfter, _ := os.ReadDir(parent)
	if len(parentAfter) != len(parentBefore) {
		t.Error("file created outside the app dir")
	}
}

func TestRawFileSave(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	got := s.mustCall("GET", "file?path=app.yaml", nil)
	content := got["content"].(string)
	if got["path"] != "app.yaml" || content == "" {
		t.Fatalf("GET file = %v", got)
	}
	content = strings.Replace(content, "lovs:\n", "lovs:\n  extra_lov:\n    type: static\n    static_values:\n      - {display: A, return: a}\n", 1)
	out := s.mustCall("PUT", "file", map[string]any{"path": "app.yaml", "content": content, "base_hash": got["hash"]})
	if out["hash"] == nil || out["hash"] == got["hash"] {
		t.Fatalf("hash = %v", out["hash"])
	}
	if string(s.file("app.yaml")) != content {
		t.Fatal("raw content not written verbatim")
	}
	app := s.mustCall("GET", "app", nil)
	if _, ok := app["lovs"].(map[string]any)["extra_lov"]; !ok {
		t.Fatalf("lovs = %v", app["lovs"])
	}

	// Stale base hash.
	st, res := s.call("PUT", "file", map[string]any{"path": "app.yaml", "content": content, "base_hash": got["hash"]})
	if st != 409 || res["current_hash"] != out["hash"] {
		t.Fatalf("status %d: %v", st, res)
	}
	// Broken YAML and unknown fields are 422 and write nothing.
	snap := s.snapshot()
	for _, bad := range []string{"id: [", "id: 100\ncolour: red\n", ""} {
		st, res := s.call("PUT", "file", map[string]any{"path": "app.yaml", "content": bad, "base_hash": out["hash"]})
		if st != 422 {
			t.Errorf("%q: status %d: %v", bad, st, res)
		}
	}
	if !reflect.DeepEqual(snap, s.snapshot()) {
		t.Error("files changed by invalid raw saves")
	}
}

func TestRawPageFileSave(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	got := s.mustCall("GET", "file?path=pages/p00001-home.yaml", nil)
	content := strings.Replace(got["content"].(string), "title: Home", "title: Raw Home", 1)
	s.mustCall("PUT", "file", map[string]any{"path": "pages/p00001-home.yaml", "content": content, "base_hash": got["hash"]})
	if s.dbTitle(s.e.appID, 1) != "Raw Home" {
		t.Fatal("database not updated")
	}
	// A new page file with an empty base hash is created.
	newPage := "no: 7\nalias: seven\ntitle: Seven\n"
	s.mustCall("PUT", "file", map[string]any{"path": "pages/p00007-seven.yaml", "content": newPage, "base_hash": ""})
	if s.dbTitle(s.e.appID, 7) != "Seven" {
		t.Fatal("new page not imported")
	}
	// The same page number in a second file is refused.
	st, out := s.call("PUT", "file", map[string]any{"path": "pages/p00007-dup.yaml", "content": newPage, "base_hash": ""})
	if st != 422 {
		t.Fatalf("status %d: %v", st, out)
	}
	if s.exists("pages/p00007-dup.yaml") {
		t.Fatal("duplicate file written")
	}
}

func TestPageNotFoundAndBadNumber(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	if st, _ := s.call("GET", "page/99", nil); st != 404 {
		t.Errorf("GET page/99: %d", st)
	}
	if st, _ := s.call("GET", "page/abc", nil); st != 400 {
		t.Errorf("GET page/abc: %d", st)
	}
	if st, _ := s.call("PUT", "page/99", map[string]any{"page": map[string]any{"no": 99}, "base_hash": ""}); st != 404 {
		t.Errorf("PUT page/99: %d", st)
	}
	if st, _ := s.call("GET", "page/99/references", nil); st != 404 {
		t.Errorf("references of page/99: %d", st)
	}
}

func TestAppSummary(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	app := s.mustCall("GET", "app", nil)
	if int(app["app_id"].(float64)) != s.e.appID || app["alias"] != "demo" || app["workspace"] != s.e.target.Name ||
		app["schema"] != s.e.target.Schema || app["home_page"].(float64) != 1 || app["app_hash"] == "" {
		t.Fatalf("summary = %v", app)
	}
	pages := app["pages"].([]any)
	if len(pages) != 5 {
		t.Fatalf("pages = %v", pages)
	}
	first := pages[0].(map[string]any)
	if first["no"].(float64) != 1 || first["file"] != "pages/p00001-home.yaml" || first["hash"] == "" || first["title"] != "Home" {
		t.Fatalf("first page = %v", first)
	}
	keys := app["auth_keys"].([]any)
	got := make([]string, len(keys))
	for i, k := range keys {
		got[i] = k.(string)
	}
	for _, want := range []string{"CostPrice_View", "Order_Edit", "Order_View"} {
		found := false
		for _, g := range got {
			found = found || g == want
		}
		if !found {
			t.Errorf("auth_keys %v lack %s", got, want)
		}
	}
	for i := 1; i < len(got); i++ {
		if got[i-1] >= got[i] || got[i] == "" || strings.HasPrefix(got[i], "!") {
			t.Fatalf("auth_keys not sorted/distinct/clean: %v", got)
		}
	}
}

func TestSaveLOVsAndNav(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	app := s.mustCall("GET", "app", nil)

	lovs := app["lovs"].(map[string]any)
	lovs["extra"] = map[string]any{"type": "static", "static_values": []any{map[string]any{"display": "A", "return": "a"}}}
	out := s.mustCall("PUT", "app/lovs", map[string]any{"lovs": lovs, "base_hash": app["app_hash"]})
	app2 := s.mustCall("GET", "app", nil)
	if out["hash"] != app2["app_hash"] {
		t.Fatalf("hash %v != %v", out["hash"], app2["app_hash"])
	}
	if _, ok := app2["lovs"].(map[string]any)["extra"]; !ok {
		t.Fatal("LOV not saved")
	}
	// Pages are untouched by an app.yaml save.
	if len(app2["pages"].([]any)) != 5 {
		t.Fatal("pages lost")
	}
	l, err := yamlio.ReadFS(os.DirFS(s.e.appDir))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := l.App.LOVs["extra"]; !ok || len(l.App.Pages) != 5 {
		t.Fatal("app dir does not hold the saved LOV")
	}

	nav := app2["nav"].([]any)
	nav = append(nav, map[string]any{"static_id": "new", "label": "New", "target": map[string]any{"page": 3}})
	s.mustCall("PUT", "app/nav", map[string]any{"nav": nav, "base_hash": out["hash"]})
	app3 := s.mustCall("GET", "app", nil)
	if len(app3["nav"].([]any)) != 3 {
		t.Fatalf("nav = %v", app3["nav"])
	}

	// Stale hash -> 409; an unknown LOV field -> 400.
	st, res := s.call("PUT", "app/nav", map[string]any{"nav": nav, "base_hash": app["app_hash"]})
	if st != 409 || res["current_hash"] != app3["app_hash"] {
		t.Fatalf("status %d: %v", st, res)
	}
	st, _ = s.call("PUT", "app/lovs", map[string]any{"lovs": map[string]any{"x": map[string]any{"colour": 1}}, "base_hash": app3["app_hash"]})
	if st != 400 {
		t.Fatalf("unknown LOV field: status %d", st)
	}
}

func TestReferencesRoute(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	out := s.mustCall("GET", "page/2/references", nil)
	refs := out["references"].([]any)
	if len(refs) == 0 {
		t.Fatal("no references to page 2")
	}
	for _, r := range refs {
		m := r.(map[string]any)
		if m["file"] == "" || m["where"] == "" {
			t.Fatalf("reference %v", m)
		}
		if f := m["file"].(string); f != "app.yaml" && !s.exists(f) {
			t.Fatalf("reference file %q does not exist", f)
		}
	}
}

func TestCaseOnlyAliasChange(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	got := s.mustCall("GET", "page/4", nil)
	page := pageOf(got)
	page["alias"] = "Order-Form"
	out := s.mustCall("PUT", "page/4", map[string]any{"page": page, "base_hash": got["hash"]})
	if !strings.EqualFold(out["file"].(string), "pages/p00004-order-form.yaml") {
		t.Fatalf("file = %v", out["file"])
	}
	l, err := yamlio.ReadFS(os.DirFS(s.e.appDir))
	if err != nil {
		t.Fatal(err)
	}
	if l.App.Pages[4] == nil || l.App.Pages[4].Alias != "Order-Form" || len(l.App.Pages) != 5 {
		t.Fatalf("pages on disk: %v", l.PageFiles)
	}
	if len(s.snapshot()) != 6 {
		t.Fatalf("files = %d, want 6", len(s.snapshot()))
	}
}

func TestRenumberOntoOtherPagesFile(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	// Page 4's file becomes page 12 but keeps its name.
	raw := s.mustCall("GET", "file?path=pages/p00004-order-form.yaml", nil)
	content := strings.Replace(raw["content"].(string), "no: 4", "no: 12", 1)
	s.mustCall("PUT", "file", map[string]any{"path": "pages/p00004-order-form.yaml", "content": content, "base_hash": raw["hash"]})

	got := s.mustCall("GET", "page/1", nil)
	page := pageOf(got)
	page["no"] = 4
	page["alias"] = "order-form"
	snap := s.snapshot()
	st, out := s.call("PUT", "page/1", map[string]any{"page": page, "base_hash": got["hash"]})
	if st != 422 {
		t.Fatalf("status %d: %v", st, out)
	}
	if !reflect.DeepEqual(snap, s.snapshot()) {
		t.Error("files changed")
	}
	if s.dbPageCount(s.e.appID, 12) != 1 || s.dbPageCount(s.e.appID, 1) != 1 || s.dbPageCount(s.e.appID, 4) != 0 {
		t.Error("database changed")
	}
}

func TestRawFileCaseVariantAndIDChange(t *testing.T) {
	s := newSession(t, withAppDir(demoApp))
	snap := s.snapshot()
	st, out := s.call("PUT", "file", map[string]any{"path": "pages/P00004-ORDER-FORM.yaml", "content": "no: 12\n", "base_hash": ""})
	if st != 400 {
		t.Fatalf("case variant: status %d: %v", st, out)
	}

	raw := s.mustCall("GET", "file?path=app.yaml", nil)
	content := strings.Replace(raw["content"].(string), "id: 100", "id: 101", 1)
	st, out = s.call("PUT", "file", map[string]any{"path": "app.yaml", "content": content, "base_hash": raw["hash"]})
	if st != 422 {
		t.Fatalf("id change: status %d: %v", st, out)
	}
	if !reflect.DeepEqual(snap, s.snapshot()) {
		t.Error("files changed")
	}
	var n int
	if err := s.e.tdb.Admin.QueryRow(context.Background(), "select count(*) from apx.app where id = 101").Scan(&n); err != nil || n != 0 {
		t.Errorf("app 101 rows = %d, err %v", n, err)
	}
}
