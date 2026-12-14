package staticfile

import "testing"

func TestResolve(t *testing.T) {
	b := Bases{App: "/static/w/demo/app/100/vabc/", Workspace: "/static/w/demo/files/vdef/"}
	got := b.Resolve("url(#app_files#bg.png) #WORKSPACE_FILES#x.css")
	want := "url(/static/w/demo/app/100/vabc/bg.png) /static/w/demo/files/vdef/x.css"
	if got != want {
		t.Fatalf("%q", got)
	}
	u := b.URLs([]string{"#APP_FILES#a.css", "https://x/y.js"})
	if len(u) != 2 || u[0] != "/static/w/demo/app/100/vabc/a.css" || u[1] != "https://x/y.js" {
		t.Fatalf("%v", u)
	}
}

func TestBases(t *testing.T) {
	if got := AppBase("my ws", 100, "abc"); got != "/static/w/my%20ws/app/100/vabc/" {
		t.Fatal(got)
	}
	if got := WorkspaceBase("demo", "def"); got != "/static/w/demo/files/vdef/" {
		t.Fatal(got)
	}
}

func TestParseRef(t *testing.T) {
	r, err := ParseRef("#APP_FILES#img/a.png")
	if err != nil || r != (Ref{Scope: "app", Path: "img/a.png"}) {
		t.Fatal(r, err)
	}
	r, err = ParseRef("#WORKSPACE_FILES#b.css")
	if err != nil || r != (Ref{Scope: "workspace", Path: "b.css"}) {
		t.Fatal(r, err)
	}
	r, err = ParseRef("https://cdn.x/y.js")
	if err != nil || r != (Ref{Scope: "external", URL: "https://cdn.x/y.js"}) {
		t.Fatal(r, err)
	}
	for _, bad := range []string{"http://x/y.js", "app.css", "#APP_FILES#../a.css", "#app_files#a.css", "#APP_FILES#", "https://"} {
		if _, err := ParseRef(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
