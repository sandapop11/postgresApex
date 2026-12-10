package runtime_test

import (
	"context"
	"errors"
	"testing"

	"apx/internal/meta"
	"apx/internal/runtime"
)

func (f *fixture) count(sql string) int {
	f.t.Helper()
	var n int
	if err := f.tdb.Admin.QueryRow(context.Background(), "select count(*) from "+f.ws.Schema+"."+sql).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestSubmitCreate(t *testing.T) {
	f := newFixture(t)
	s := f.login("clerk")
	ctx := context.Background()
	res, err := f.eng.Submit(ctx, s, 100, 5, runtime.SubmitRequest{Button: "CREATE",
		Items: map[string]string{"P5_NAME": "Ring", "P5_WEIGHT": "12.5", "P5_CODE": ""}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Items["P5_ID"] == "" {
		t.Fatalf("result %+v", res)
	}
	var name string
	var weight *string
	if err := f.tdb.Admin.QueryRow(ctx, "select name, weight::text from "+f.ws.Schema+".o where id = $1",
		res.Items["P5_ID"]).Scan(&name, &weight); err != nil || name != "Ring" || weight == nil || *weight != "12.5" {
		t.Fatalf("row %q %v %v", name, weight, err)
	}
	if res.Items["P5_STATUS"] != "ok" {
		t.Fatalf("items_to_return: %q", res.Items["P5_STATUS"])
	}
	if len(res.Messages) != 1 || res.Messages[0] != "Order saved" {
		t.Fatalf("messages %v", res.Messages)
	}
	if res.Redirect == nil || res.Redirect.Page != 4 || res.CloseDialog {
		t.Fatalf("redirect %+v close %v", res.Redirect, res.CloseDialog)
	}
	if st := f.sessionState(s); st["P5_ID"] != res.Items["P5_ID"] || st["P5_NAME"] != "Ring" {
		t.Fatalf("session state %v", st)
	}

	// update, then delete
	id := res.Items["P5_ID"]
	res, err = f.eng.Submit(ctx, s, 100, 5, runtime.SubmitRequest{Button: "SAVE",
		Items: map[string]string{"P5_ID": id, "P5_NAME": "Ring 2", "P5_WEIGHT": ""}})
	if err != nil || !res.OK || !res.CloseDialog {
		t.Fatalf("save: %+v %v", res, err)
	}
	if err := f.tdb.Admin.QueryRow(ctx, "select name, weight::text from "+f.ws.Schema+".o where id = $1", id).
		Scan(&name, &weight); err != nil || name != "Ring 2" || weight != nil {
		t.Fatalf("after save %q %v %v", name, weight, err)
	}
	if res, err = f.eng.Submit(ctx, s, 100, 5, runtime.SubmitRequest{Button: "DELETE",
		Items: map[string]string{"P5_ID": id, "P5_NAME": "Ring 2"}}); err != nil || !res.OK || f.count("o") != 0 {
		t.Fatalf("delete: %+v %v count %d", res, err, f.count("o"))
	}
}

func TestSubmitValidation(t *testing.T) {
	f := newFixture(t)
	s := f.login("clerk")
	ctx := context.Background()
	res, err := f.eng.Submit(ctx, s, 100, 5, runtime.SubmitRequest{Button: "CREATE",
		Items: map[string]string{"P5_NAME": "", "P5_CODE": "abc", "P5_WEIGHT": "-1"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || len(res.Errors) != 3 || res.Errors[0].Item != "P5_NAME" {
		t.Fatalf("errors %+v", res.Errors)
	}
	want := map[string]string{"P5_CODE": "Code must be two capital letters", "P5_WEIGHT": "Weight must not be negative"}
	for _, e := range res.Errors[1:] {
		if want[e.Item] != e.Message {
			t.Fatalf("error %+v", e)
		}
	}
	if f.count("o") != 0 {
		t.Fatal("row inserted despite validation errors")
	}

	f.asWorkspace(`insert into o(name) values ('Taken')`)
	res, err = f.eng.Submit(ctx, s, 100, 5, runtime.SubmitRequest{Button: "CREATE", Items: map[string]string{"P5_NAME": "Taken"}})
	if err != nil || res.OK || len(res.Errors) != 1 || res.Errors[0].Message != "Name already used" {
		t.Fatalf("sql_not_exists: %+v %v", res, err)
	}
}

func TestSubmitProcessErrorRollsBack(t *testing.T) {
	f := newFixture(t)
	s := f.login("clerk")
	res, err := f.eng.Submit(context.Background(), s, 100, 5, runtime.SubmitRequest{Button: "CREATE",
		Items: map[string]string{"P5_NAME": "Bangle", "P5_WEIGHT": "500"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || len(res.PageErrors) != 1 || res.PageErrors[0] != "Gold weight exceeds issued" {
		t.Fatalf("result %+v", res)
	}
	if f.count("o") != 0 {
		t.Fatal("insert not rolled back")
	}
	if _, ok := f.sessionState(s)["P5_NAME"]; ok {
		t.Fatal("session state saved for failed submit")
	}
}

func TestSubmitTamper(t *testing.T) {
	f := newFixture(t)
	s := f.login("clerk")
	ctx := context.Background()
	res, err := f.eng.Submit(ctx, s, 100, 5, runtime.SubmitRequest{Button: "CREATE", Items: map[string]string{
		"P5_NAME": "Chain", "P5_SECRET": "999", "P5_STATUS": "forged", "P5_NOTE": "hidden", "P7_X": "1"}})
	if err != nil || !res.OK {
		t.Fatalf("%+v %v", res, err)
	}
	var secret, note *string
	var status string
	if err := f.tdb.Admin.QueryRow(ctx, "select secret::text, note, coalesce(status, '') from "+f.ws.Schema+".o").
		Scan(&secret, &note, &status); err != nil {
		t.Fatal(err)
	}
	if secret != nil || note != nil || status != "" {
		t.Fatalf("tampered columns written: secret %v note %v status %q", secret, note, status)
	}
	st := f.sessionState(s)
	for _, k := range []string{"P7_X", "P5_SECRET"} {
		if _, ok := st[k]; ok {
			t.Fatalf("%s saved to session state", k)
		}
	}
	if _, ok := res.Items["P5_SECRET"]; ok {
		t.Fatal("P5_SECRET returned to non-admin")
	}

	for _, b := range []string{"NUKE", "NOPE"} {
		if _, err := f.eng.Submit(ctx, s, 100, 5, runtime.SubmitRequest{Button: b,
			Items: map[string]string{"P5_NAME": "x"}}); !errors.Is(err, runtime.ErrBadRequest) {
			t.Fatalf("button %s: %v", b, err)
		}
	}
}

func TestRunAjax(t *testing.T) {
	f := newFixture(t)
	s := f.login("clerk")
	ctx := context.Background()
	res, err := f.eng.RunAjax(ctx, s, 100, 5, "ping", map[string]string{"P5_NAME": "Ann"})
	if err != nil || !res.OK || res.Items["P5_STATUS"] != "pong Ann" {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := f.eng.RunAjax(ctx, s, 100, 5, "dml", nil); !errors.Is(err, meta.ErrNotFound) {
		t.Fatalf("non-ajax process: %v", err)
	}
}

// Minor: CREATE after editing a row must not re-insert the stale pk kept in
// session state (23505 → 500); only a pk sent with the request is used.
func TestCreateAfterEditIgnoresStalePK(t *testing.T) {
	f := newFixture(t)
	s := f.login("clerk")
	ctx := context.Background()
	res, err := f.eng.Submit(ctx, s, 100, 5, runtime.SubmitRequest{Button: "CREATE", Items: map[string]string{"P5_NAME": "One"}})
	if err != nil || !res.OK {
		t.Fatalf("create: %+v %v", res, err)
	}
	first := res.Items["P5_ID"]
	if res, err = f.eng.Submit(ctx, s, 100, 5, runtime.SubmitRequest{Button: "SAVE",
		Items: map[string]string{"P5_ID": first, "P5_NAME": "One b"}}); err != nil || !res.OK {
		t.Fatalf("save: %+v %v", res, err)
	}
	res, err = f.eng.Submit(ctx, s, 100, 5, runtime.SubmitRequest{Button: "CREATE", Items: map[string]string{"P5_NAME": "Two"}})
	if err != nil || !res.OK || res.Items["P5_ID"] == first || f.count("o") != 2 {
		t.Fatalf("second create: %+v %v (first id %s, rows %d)", res, err, first, f.count("o"))
	}
}
