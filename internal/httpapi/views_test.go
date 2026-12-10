package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"apx/internal/auth"
	"apx/internal/yamlio"
)

type viewRow struct {
	Name   string         `json:"name"`
	Config map[string]any `json:"config"`
}

func TestSavedViews(t *testing.T) {
	e := newEnv(t)
	ws := e.workspaceWithUser("alice", "pw")
	hash, _ := auth.HashPassword("pw")
	e.exec(`insert into apx.app_user(workspace_id, username, password_hash) values ($1, 'bob', $2)`, ws.ID, hash)
	e.exec(`insert into apx.group_member select g.id, u.id from apx.user_group g, apx.app_user u
		where g.workspace_id = $1 and u.workspace_id = $1 and u.username = 'bob'`, ws.ID)
	if _, err := yamlio.ImportDir(context.Background(), e.tdb.Admin, ws.Name, "../runtime/testdata/app"); err != nil {
		t.Fatal(err)
	}
	ca, cb := e.login(ws.Name, "alice", "pw"), e.login(ws.Name, "bob", "pw")
	base := "/api/w/" + ws.Name + "/app/100/page/4/region/names/views"

	list := func(path string, c *http.Cookie) []viewRow {
		t.Helper()
		res := e.do("GET", path, "", c, false)
		var raw json.RawMessage
		if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&raw) != nil {
			t.Fatalf("GET %s: %d", path, res.StatusCode)
		}
		if strings.TrimSpace(string(raw)) == "null" {
			t.Fatal("got null, want []")
		}
		var rows []viewRow
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	status := func(method, path, body string, c *http.Cookie) int {
		t.Helper()
		return e.do(method, path, body, c, false).StatusCode
	}

	if got := list(base, ca); len(got) != 0 {
		t.Fatalf("initial %v", got)
	}
	cfg := `{"sort":[{"column":"name","desc":true}],"filters":[],"hidden_columns":["x"]}`
	if s := status("PUT", base+"/zeta", cfg, ca); s != 200 {
		t.Fatalf("PUT %d", s)
	}
	if s := status("PUT", base+"/alpha", `{"sort":[]}`, ca); s != 200 {
		t.Fatalf("PUT %d", s)
	}
	got := list(base, ca)
	if len(got) != 2 || got[0].Name != "alpha" || got[1].Name != "zeta" || got[1].Config["hidden_columns"] == nil {
		t.Fatalf("list %+v", got)
	}
	// upsert
	if s := status("PUT", base+"/zeta", `{"sort":[]}`, ca); s != 200 {
		t.Fatalf("upsert %d", s)
	}
	if got := list(base, ca); len(got) != 2 || got[1].Config["hidden_columns"] != nil {
		t.Fatalf("upsert %+v", got)
	}
	// user B isolation
	if got := list(base, cb); len(got) != 0 {
		t.Fatalf("bob sees %+v", got)
	}
	if s := status("DELETE", base+"/alpha", "", cb); s != 404 {
		t.Errorf("bob delete alice's: %d", s)
	}
	if s := status("DELETE", base+"/alpha", "", ca); s != 200 {
		t.Errorf("delete %d", s)
	}
	if s := status("DELETE", base+"/alpha", "", ca); s != 404 {
		t.Errorf("delete missing %d", s)
	}
	// validation
	long := strings.Repeat("a", 101)
	for name, c := range map[string]struct{ path, body string }{
		"blank":    {base + "/%20%20", `{}`},
		"long":     {base + "/" + long, `{}`},
		"array":    {base + "/v", `[]`},
		"string":   {base + "/v", `"x"`},
		"null":     {base + "/v", `null`},
		"notjson":  {base + "/v", `nope`},
		"toolarge": {base + "/v", `{"a":"` + strings.Repeat("x", 65<<10) + `"}`},
	} {
		if s := status("PUT", c.path, c.body, ca); s != 400 {
			t.Errorf("%s: %d want 400", name, s)
		}
	}
	// existence / visibility -> 404
	pre := "/api/w/" + ws.Name
	for _, p := range []string{
		pre + "/app/999/page/4/region/names/views",
		pre + "/app/100/page/99/region/names/views",
		pre + "/app/100/page/4/region/nope/views",
		pre + "/app/100/page/4/region/hidden_region/views", // auth_key Admin
		pre + "/app/100/page/3/region/anything/views",      // page needs Admin
	} {
		if s := status("GET", p, "", ca); s != 404 {
			t.Errorf("GET %s: %d want 404", p, s)
		}
		if s := status("PUT", p+"/v", `{}`, ca); s != 404 {
			t.Errorf("PUT %s: %d want 404", p, s)
		}
	}
	// CSRF / auth
	if res := e.do("PUT", base+"/v", `{}`, ca, true); res.StatusCode != 403 {
		t.Errorf("put no csrf %d", res.StatusCode)
	}
	if res := e.do("GET", base, "", ca, true); res.StatusCode != 403 {
		t.Errorf("get no csrf %d", res.StatusCode)
	}
	if s := status("GET", base, "", nil); s != 401 {
		t.Errorf("no cookie %d", s)
	}
}
