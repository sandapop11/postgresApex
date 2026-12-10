package runtime_test

import (
	"context"
	"errors"
	"testing"

	"apx/internal/meta"
	"apx/internal/runtime"
)

// I4: a form's scope predicate limits which rows form_fetch / form_dml may
// touch; a row outside the scope is "not found", an insert outside it is
// forbidden and rolled back.
func TestFormScope(t *testing.T) {
	f := newFixture(t)
	f.asWorkspace(`create table so (id serial primary key, store text not null default 'KTM', name text);
		insert into so(store, name) values ('KTM', 'k1'), ('PKR', 'p1')`)
	ctx := context.Background()
	ktm := f.login("ktm")
	ktm.AppItems = map[string]string{"G_STORE": "KTM"}
	name := func(id int) string {
		t.Helper()
		var n string
		if err := f.tdb.Admin.QueryRow(ctx, "select coalesce(name, '') from "+f.ws.Schema+".so where id = $1", id).Scan(&n); err != nil {
			t.Fatalf("row %d: %v", id, err)
		}
		return n
	}

	p, err := f.eng.RenderPage(ctx, ktm, 100, 7, map[string]string{"P7_ID": "1"})
	if err != nil || p.Values["P7_NAME"] != "k1" {
		t.Fatalf("in-scope fetch: %v %v", p, err)
	}
	if _, err := f.eng.RenderPage(ctx, ktm, 100, 7, map[string]string{"P7_ID": "2"}); !errors.Is(err, meta.ErrNotFound) {
		t.Fatalf("out-of-scope fetch: %v", err)
	}
	for _, b := range []string{"SAVE", "DELETE"} {
		_, err := f.eng.Submit(ctx, ktm, 100, 7, runtime.SubmitRequest{Button: b,
			Items: map[string]string{"P7_ID": "2", "P7_NAME": "hijacked"}})
		if !errors.Is(err, meta.ErrNotFound) {
			t.Fatalf("out-of-scope %s: %v", b, err)
		}
	}
	if name(2) != "p1" {
		t.Fatalf("out-of-scope row changed: %q", name(2))
	}
	res, err := f.eng.Submit(ctx, ktm, 100, 7, runtime.SubmitRequest{Button: "SAVE",
		Items: map[string]string{"P7_ID": "1", "P7_NAME": "k1b"}})
	if err != nil || !res.OK || name(1) != "k1b" {
		t.Fatalf("in-scope save: %+v %v %q", res, err, name(1))
	}

	// New rows default to store KTM: inside KTM's scope, outside PKR's.
	res, err = f.eng.Submit(ctx, ktm, 100, 7, runtime.SubmitRequest{Button: "CREATE",
		Items: map[string]string{"P7_NAME": "k2"}})
	if err != nil || !res.OK {
		t.Fatalf("in-scope create: %+v %v", res, err)
	}
	pkr := f.login("pkr")
	pkr.AppItems = map[string]string{"G_STORE": "PKR"}
	if _, err := f.eng.Submit(ctx, pkr, 100, 7, runtime.SubmitRequest{Button: "CREATE",
		Items: map[string]string{"P7_NAME": "sneaky"}}); !errors.Is(err, runtime.ErrForbidden) {
		t.Fatalf("out-of-scope create: %v", err)
	}
	if f.count("so where name = 'sneaky'") != 0 {
		t.Fatal("out-of-scope insert not rolled back")
	}
	res, err = f.eng.Submit(ctx, ktm, 100, 7, runtime.SubmitRequest{Button: "DELETE",
		Items: map[string]string{"P7_ID": "1"}})
	if err != nil || !res.OK || f.count("so where id = 1") != 0 {
		t.Fatalf("in-scope delete: %+v %v", res, err)
	}
}
