package print_test

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"apx/internal/auth"
	"apx/internal/db/testdb"
	"apx/internal/meta"
	"apx/internal/print"
	"apx/internal/runtime"
	"apx/internal/staticfile"
	"apx/internal/workspace"
	"apx/internal/yamlio"
)

func TestRender(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	ws, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := auth.HashPassword("pw")
	if _, err := tdb.Admin.Exec(ctx, `insert into apx.app_user(workspace_id, username, password_hash) values ($1, 'ram', $2)`,
		ws.ID, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, ws.Name, "../runtime/testdata/app"); err != nil {
		t.Fatal(err)
	}
	_, s, err := auth.NewService(tdb.Gateway, tdb.WS).Login(ctx, ws.Name, "ram", "pw", netip.MustParseAddr("127.0.0.1"), http.Header{})
	if err != nil {
		t.Fatal(err)
	}
	eng := runtime.NewEngine(tdb.Gateway, tdb.WS, meta.NewCache(tdb.Gateway), true)

	out, err := print.Render(ctx, eng, s, 100, "card", map[string]string{"P_X": "7"}, staticfile.Bases{})
	if err != nil {
		t.Fatal(err)
	}
	html := string(out)
	for _, want := range []string{
		"&lt;b&gt;x&lt;/b&gt; 12,34,567.50 2081-01-01",
		"by ram x=7 n=1",
		"<!DOCTYPE html>", "@page { size: A5", "window.print()",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
	if _, err := print.Render(ctx, eng, s, 100, "nope", nil, staticfile.Bases{}); !errors.Is(err, meta.ErrNotFound) {
		t.Fatalf("unknown template: %v", err)
	}

	// A template's auth_key is checked like a page's.
	if out, err := print.Render(ctx, eng, s, 100, "secret_card", nil, staticfile.Bases{}); !errors.Is(err, runtime.ErrForbidden) || out != nil {
		t.Fatalf("secret_card without Admin: %q %v", out, err)
	}
	s.Permissions = map[string]bool{"Admin": true}
	if out, err := print.Render(ctx, eng, s, 100, "secret_card", nil, staticfile.Bases{}); err != nil || !strings.Contains(string(out), "top secret") {
		t.Fatalf("secret_card with Admin: %q %v", out, err)
	}
}

func TestLakh(t *testing.T) {
	for in, want := range map[any]string{
		1234567.5: "12,34,567.50", "1234567.5": "12,34,567.50", 0: "0.00", "-1234.5": "-1,234.50",
		-0.001: "0.00", "-0.004": "0.00", "-0.005": "-0.01",
		999: "999.00", 100000: "1,00,000.00", nil: "", "abc": "abc", "123456789012.345": "1,23,45,67,89,012.35",
	} {
		if got := print.Lakh(in); got != want {
			t.Errorf("Lakh(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestBSDate(t *testing.T) {
	for in, want := range map[any]string{
		"2024-04-13":          "2081-01-01",
		"1943-04-14":          "2000-01-01", // first day of the table
		"1944-01-01":          "2000-09-17", // table reference
		"2024-04-12":          "2080-12-30",
		"2024-04-13 10:30:00": "2081-01-01",
		"1900-01-01":          "1900-01-01", // out of range: unchanged
		"":                    "",
		nil:                   "",
	} {
		if got := print.BSDate(in); got != want {
			t.Errorf("BSDate(%v) = %q, want %q", in, got, want)
		}
	}
}

// TestBSDateAnchors checks well-known Baisakh 1 dates and that every day of
// BS 2000-2100 converts to a valid, strictly increasing BS date.
func TestBSDateAnchors(t *testing.T) {
	for ad, bs := range map[string]string{
		"2013-04-14": "2070-01-01", "2020-04-13": "2077-01-01", "2021-04-14": "2078-01-01",
		"2022-04-14": "2079-01-01", "2023-04-14": "2080-01-01", "2025-04-14": "2082-01-01",
	} {
		if got := print.BSDate(ad); got != bs {
			t.Errorf("BSDate(%s) = %s, want %s", ad, got, bs)
		}
	}
	prev := ""
	n := 0
	for d := time.Date(1943, 4, 14, 0, 0, 0, 0, time.UTC); ; d = d.AddDate(0, 0, 1) {
		got := print.BSDate(d)
		if got == d.Format("2006-01-02") {
			break // past BS 2100: unchanged
		}
		if got <= prev || got[:4] < "2000" || got[:4] > "2100" || got[5:7] > "12" || got[8:] > "32" {
			t.Fatalf("%s -> %s after %s", d.Format("2006-01-02"), got, prev)
		}
		prev = got
		n++
	}
	if prev != "2100-12-30" || n < 36880 || n > 36900 {
		t.Fatalf("last %s after %d days", prev, n)
	}
}

func TestParamsCannotOverrideSessionItems(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	ws, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := auth.HashPassword("pw")
	if _, err := tdb.Admin.Exec(ctx, `insert into apx.app_user(workspace_id, username, password_hash) values ($1, 'ram', $2)`, ws.ID, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, ws.Name, "../runtime/testdata/app"); err != nil {
		t.Fatal(err)
	}
	_, s, err := auth.NewService(tdb.Gateway, tdb.WS).Login(ctx, ws.Name, "ram", "pw", netip.MustParseAddr("127.0.0.1"), http.Header{})
	if err != nil {
		t.Fatal(err)
	}
	s.AppItems = map[string]string{"G_STORE": "MINE"}
	eng := runtime.NewEngine(tdb.Gateway, tdb.WS, meta.NewCache(tdb.Gateway), true)

	for _, k := range []string{"G_STORE", "g_store", "APP_USER", "app_user"} {
		rows, err := eng.QueryRows(ctx, s, 100, "select :G_STORE as g", map[string]string{k: "OTHER"}, 100)
		if !errors.Is(err, runtime.ErrBadRequest) || rows != nil {
			t.Errorf("param %q: rows %v err %v", k, rows, err)
		}
		if _, err := print.Render(ctx, eng, s, 100, "card", map[string]string{k: "OTHER"}, staticfile.Bases{}); !errors.Is(err, runtime.ErrBadRequest) {
			t.Errorf("render param %q: %v", k, err)
		}
	}
	rows, err := eng.QueryRows(ctx, s, 100, "select :G_STORE as g, :P_Y as y", map[string]string{"P_Y": "ok"}, 100)
	if err != nil || len(rows) != 1 || rows[0]["g"] != "MINE" || rows[0]["y"] != "ok" {
		t.Fatalf("normal param: %v %v", rows, err)
	}
}

func TestPrintAppFile(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	ws, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := auth.HashPassword("pw")
	if _, err := tdb.Admin.Exec(ctx, `insert into apx.app_user(workspace_id, username, password_hash) values ($1, 'ram', $2)`,
		ws.ID, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := yamlio.ImportDir(ctx, tdb.Admin, ws.Name, "../runtime/testdata/app"); err != nil {
		t.Fatal(err)
	}
	_, s, err := auth.NewService(tdb.Gateway, tdb.WS).Login(ctx, ws.Name, "ram", "pw", netip.MustParseAddr("127.0.0.1"), http.Header{})
	if err != nil {
		t.Fatal(err)
	}
	eng := runtime.NewEngine(tdb.Gateway, tdb.WS, meta.NewCache(tdb.Gateway), true)
	bases := staticfile.Bases{App: "/static/w/x/app/100/vabc/", Workspace: "/static/w/x/files/vdef/"}
	out, err := print.Render(ctx, eng, s, 100, "logo", nil, bases)
	if err != nil {
		t.Fatal(err)
	}
	want := `<img src="/static/w/x/app/100/vabc/logo.png"><img src="/static/w/x/files/vdef/w.svg">`
	if !strings.Contains(string(out), want) {
		t.Errorf("missing %q in:\n%s", want, out)
	}
	// #APP_FILES# / #WORKSPACE_FILES# tokens (any case) in the template HTML resolve too.
	want = `<img src="/static/w/x/app/100/vabc/t.png"><img src="/static/w/x/files/vdef/t.svg">`
	if !strings.Contains(string(out), want) {
		t.Errorf("tokens not resolved: missing %q in:\n%s", want, out)
	}
}
