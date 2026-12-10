package runtime_test

import (
	"context"
	"errors"
	"testing"

	"apx/internal/meta"
	"apx/internal/runtime"
)

func TestLOVCascade(t *testing.T) {
	f := newFixture(t)
	s := f.login("clerk")
	ctx := context.Background()
	r, err := f.eng.LOV(ctx, s, 100, 5, "P5_CITY", runtime.LOVRequest{Items: map[string]string{"P5_STATE": "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Rows) != 3 || r.Rows[0].Display != "Bhaktapur" || r.Rows[0].Return != "3" || r.More {
		t.Fatalf("rows %+v more %v", r.Rows, r.More)
	}
	r, err = f.eng.LOV(ctx, s, 100, 5, "P5_CITY", runtime.LOVRequest{Items: map[string]string{"P5_STATE": "1"}, Search: "kat"})
	if err != nil || len(r.Rows) != 1 || r.Rows[0].Display != "Kathmandu" {
		t.Fatalf("search: %+v %v", r, err)
	}
	r, err = f.eng.LOV(ctx, s, 100, 5, "P5_CITY", runtime.LOVRequest{Items: map[string]string{"P5_STATE": "1"}, Limit: 2})
	if err != nil || len(r.Rows) != 2 || !r.More {
		t.Fatalf("limit: %+v %v", r, err)
	}
	r, err = f.eng.LOV(ctx, s, 100, 5, "P5_CITY", runtime.LOVRequest{})
	if err != nil || len(r.Rows) != 0 {
		t.Fatalf("no parent: %+v %v", r, err)
	}
}

func TestLOVStaticAndErrors(t *testing.T) {
	f := newFixture(t)
	s := f.login("clerk")
	ctx := context.Background()
	r, err := f.eng.LOV(ctx, s, 100, 2, "P2_KARAT", runtime.LOVRequest{Search: "24"})
	if err != nil || len(r.Rows) != 1 || r.Rows[0].Return != "24" {
		t.Fatalf("static: %+v %v", r, err)
	}
	for _, item := range []string{"P5_NAME", "P9_X", "P5_SECRET"} {
		if _, err := f.eng.LOV(ctx, s, 100, 5, item, runtime.LOVRequest{}); !errors.Is(err, meta.ErrNotFound) {
			t.Errorf("%s: %v", item, err)
		}
	}
}
