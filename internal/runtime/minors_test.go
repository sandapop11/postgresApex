package runtime_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"apx/internal/runtime"

	"github.com/jackc/pgx/v5/pgconn"
)

// Minor: built-ins and session app items take precedence over page values
// and session state in binds (an app item from the login hook cannot be
// shadowed by a same-named page item the client sets).
func TestSessionItemsWinOverPageValues(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	s.AppItems = map[string]string{"P6_SHOWN": "from-hook"}
	d, err := f.eng.RegionData(context.Background(), s, 100, 6, "echo",
		runtime.RegionDataRequest{Items: map[string]string{"P6_SHOWN": "from-client"}})
	if err != nil {
		t.Fatal(err)
	}
	if d.Rows[0]["shown"] != "from-hook" {
		t.Fatalf("shown = %v", d.Rows[0]["shown"])
	}
}

// Minor: client values of the wrong type (filters, form binds) are 400s.
func TestTypeErrorsAreBadRequests(t *testing.T) {
	f := newFixture(t)
	s := f.login("clerk")
	ctx := context.Background()
	_, err := f.eng.RegionData(ctx, s, 100, 4, "names", runtime.RegionDataRequest{
		Filters: []runtime.Filter{{Column: "id", Op: "eq", Value: "abc"}}})
	if status, _, _ := runtime.UserError(err, false); status != http.StatusBadRequest {
		t.Fatalf("filter type error: %d (%v)", status, err)
	}
	_, err = f.eng.Submit(ctx, s, 100, 5, runtime.SubmitRequest{Button: "SAVE",
		Items: map[string]string{"P5_ID": "abc", "P5_NAME": "x"}})
	if status, _, _ := runtime.UserError(err, false); status != http.StatusBadRequest {
		t.Fatalf("form pk type error: %d (%v)", status, err)
	}
	for _, code := range []string{"22P02", "22007", "22008", "22003"} {
		if status, _, _ := runtime.UserError(&pgconn.PgError{Code: code, Message: "bad value"}, false); status != http.StatusBadRequest {
			t.Errorf("%s: %d", code, status)
		}
	}
}

// Minor: LOV pages come in a deterministic order (display, return) even
// when the LOV SQL has no ORDER BY.
func TestLOVDeterministicOrder(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	ctx := context.Background()
	var got []string
	for off := 0; off < 4; off++ {
		r, err := f.eng.LOV(ctx, s, 100, 6, "P6_CITY", runtime.LOVRequest{Offset: off, Limit: 1})
		if err != nil || len(r.Rows) != 1 {
			t.Fatalf("offset %d: %+v %v", off, r, err)
		}
		got = append(got, r.Rows[0].Display)
	}
	want := []string{"Bhaktapur", "Kathmandu", "Lalitpur", "Pokhara"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order %v, want %v", got, want)
		}
	}
}

// Minor: the breadcrumb omits parent pages the user may not open.
func TestBreadcrumbHidesForbiddenParents(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	p, err := f.eng.RenderPage(context.Background(), s, 100, 8, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range p.Breadcrumb {
		if c.PageNo == 3 || c.Title == "Admin" {
			t.Fatalf("breadcrumb shows forbidden page: %+v", p.Breadcrumb)
		}
	}
	if len(p.Breadcrumb) != 1 || p.Breadcrumb[0].PageNo != 8 {
		t.Fatalf("breadcrumb %+v", p.Breadcrumb)
	}
}

// Minor: QueryRows stops reading at the row limit.
func TestQueryRowsLimit(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	rows, err := f.eng.QueryRows(context.Background(), s, 100, "select g from generate_series(1, 50) g", nil, 10)
	if err != nil || len(rows) != 10 {
		t.Fatalf("rows %d err %v", len(rows), err)
	}
	if _, err := f.eng.QueryRows(context.Background(), s, 100, "select 1", map[string]string{"APP_USER": "x"}, 10); !errors.Is(err, runtime.ErrBadRequest) {
		t.Fatalf("reserved param: %v", err)
	}
}
