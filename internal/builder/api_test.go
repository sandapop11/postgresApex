package builder_test

import (
	"context"
	"testing"

	"apx/internal/builder"
	"apx/internal/db/testdb"
)

func TestBuilderRoutesGuarded(t *testing.T) {
	e := newEnv(t)
	e.bootstrap()
	e.addBuilderUser("dev", "pw", true)
	e.addBuilderUser("intern", "pw", false)
	e.addTargetUser("bob", "pw", "Builder")

	ping := "/api/w/builder/builder/ping"
	own := "/api/w/" + e.target.Name + "/builder/ping"
	dev := e.login("builder", "dev", "pw")
	intern := e.login("builder", "intern", "pw")
	bob := e.login(e.target.Name, "bob", "pw")

	cases := []struct {
		name string
		do   func() int
		want int
	}{
		{"no cookie", func() int { return e.do("GET", ping, "", nil).StatusCode }, 401},
		{"other workspace session", func() int { return e.do("GET", ping, "", bob).StatusCode }, 401},
		{"other workspace, own path", func() int { return e.do("GET", own, "", bob).StatusCode }, 401},
		{"builder session, other path", func() int { return e.do("GET", own, "", dev).StatusCode }, 401},
		{"without Builder", func() int { return e.do("GET", ping, "", intern).StatusCode }, 403},
		{"no CSRF header", func() int { return e.doNoCSRF("GET", ping, "", dev).StatusCode }, 403},
		{"builder user", func() int { return e.do("GET", ping, "", dev).StatusCode }, 200},
	}
	for _, c := range cases {
		if got := c.do(); got != c.want {
			t.Errorf("%s: status %d, want %d", c.name, got, c.want)
		}
	}
}

func TestBuilderRoutesAbsentWithoutBuilder(t *testing.T) {
	e := newEnv(t, withoutBuilderAPI())
	e.bootstrap()
	e.addBuilderUser("dev", "pw", true)
	dev := e.login("builder", "dev", "pw")
	if got := e.do("GET", "/api/w/builder/builder/ping", "", dev).StatusCode; got != 404 {
		t.Fatalf("status %d, want 404", got)
	}
}

func TestBootstrapIdempotent(t *testing.T) {
	e := newEnv(t)
	e.bootstrap()
	if err := builder.Bootstrap(context.Background(), e.tdb.Admin, testdb.WorkspaceSecret); err != nil {
		t.Fatal(err)
	}
	var workspaces, pages int
	if err := e.tdb.Admin.QueryRow(context.Background(),
		`select (select count(*) from apx.workspace where name = 'builder'),
		        (select count(*) from apx.page where app_id = 999999)`).Scan(&workspaces, &pages); err != nil {
		t.Fatal(err)
	}
	if workspaces != 1 || pages != 6 {
		t.Fatalf("workspaces %d pages %d, want 1 and 6", workspaces, pages)
	}
}

// The role ws_builder is cluster-global; a second test must bootstrap again.
func TestBootstrapAfterCleanup(t *testing.T) {
	e := newEnv(t)
	e.bootstrap()
}
