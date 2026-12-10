package httpapi_test

import (
	"context"
	"encoding/json"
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
