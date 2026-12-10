package runtime_test

import (
	"context"
	"errors"
	"testing"

	"apx/internal/meta"
	"apx/internal/runtime"
)

func TestRegionPaging(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	ctx := context.Background()
	d, err := f.eng.RegionData(ctx, s, 100, 4, "many", runtime.RegionDataRequest{Limit: 10, Offset: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Rows) != 10 || d.Total != 30 {
		t.Fatalf("rows %d total %d", len(d.Rows), d.Total)
	}
	if n, _ := d.Rows[0]["n"]; n == nil || d.Rows[0]["label"] != "row 21" {
		t.Fatalf("first row %v", d.Rows[0])
	}
	if len(d.Columns) != 2 || d.Columns[0].Name != "n" || d.Columns[1].Heading == "" {
		t.Fatalf("columns %+v", d.Columns)
	}
	// default limit = region page_size
	d, err = f.eng.RegionData(ctx, s, 100, 4, "many", runtime.RegionDataRequest{})
	if err != nil || len(d.Rows) != 7 {
		t.Fatalf("default page size: %d rows, %v", len(d.Rows), err)
	}
	// offset past the end still reports the total
	d, err = f.eng.RegionData(ctx, s, 100, 4, "many", runtime.RegionDataRequest{Offset: 100})
	if err != nil || len(d.Rows) != 0 || d.Total != 30 {
		t.Fatalf("past end: %d rows total %d, %v", len(d.Rows), d.Total, err)
	}
}

func TestRegionTypedBind(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	ctx := context.Background()
	d, err := f.eng.RegionData(ctx, s, 100, 4, "byid", runtime.RegionDataRequest{Items: map[string]string{"P4_ID": "3"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Rows) != 1 || d.Rows[0]["name"] != "Gamma" {
		t.Fatalf("rows %v", d.Rows)
	}
	d, err = f.eng.RegionData(ctx, s, 100, 4, "byid", runtime.RegionDataRequest{Items: map[string]string{"P4_ID": ""}})
	if err != nil || len(d.Rows) != 0 {
		t.Fatalf("empty item: rows %v err %v", d.Rows, err)
	}
}

func TestRegionSortFilter(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	ctx := context.Background()
	d, err := f.eng.RegionData(ctx, s, 100, 4, "names", runtime.RegionDataRequest{
		Sort: []runtime.SortSpec{{Column: "name", Desc: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Rows) != 3 || d.Rows[0]["name"] != "Gamma" || d.Rows[2]["name"] != "Alpha" {
		t.Fatalf("sorted rows %v", d.Rows)
	}
	for _, r := range d.Rows {
		if _, ok := r["secret"]; ok {
			t.Fatal("viewer receives secret column")
		}
	}
	for _, c := range d.Columns {
		if c.Name == "secret" {
			t.Fatal("viewer receives secret column info")
		}
	}
	d, err = f.eng.RegionData(ctx, s, 100, 4, "names", runtime.RegionDataRequest{
		Filters: []runtime.Filter{{Column: "name", Op: "contains", Value: "lph"}}})
	if err != nil || len(d.Rows) != 1 || d.Rows[0]["name"] != "Alpha" || d.Total != 1 {
		t.Fatalf("contains: rows %v total %d err %v", d.Rows, d.Total, err)
	}
	for _, flt := range []runtime.Filter{
		{Column: "id", Op: "eq", Value: "2"},
		{Column: "id", Op: "in", Values: []string{"2", "9"}},
		{Column: "id", Op: "gte", Value: "2"},
		{Column: "d", Op: "not_null"},
	} {
		d, err = f.eng.RegionData(ctx, s, 100, 4, "names", runtime.RegionDataRequest{Filters: []runtime.Filter{flt}})
		if err != nil || len(d.Rows) == 0 || len(d.Rows) == 3 {
			t.Fatalf("%+v: rows %v err %v", flt, d.Rows, err)
		}
	}
}

func TestRegionRejects(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	ctx := context.Background()
	cases := []struct {
		name   string
		region string
		req    runtime.RegionDataRequest
		want   error
	}{
		{"injected sort", "names", runtime.RegionDataRequest{Sort: []runtime.SortSpec{{Column: "name; drop table t"}}}, runtime.ErrBadRequest},
		{"filter on permission-hidden column", "names", runtime.RegionDataRequest{Filters: []runtime.Filter{{Column: "secret", Op: "eq", Value: "1"}}}, runtime.ErrBadRequest},
		{"unknown op", "names", runtime.RegionDataRequest{Filters: []runtime.Filter{{Column: "name", Op: "like", Value: "x"}}}, runtime.ErrBadRequest},
		{"unknown region", "nope", runtime.RegionDataRequest{}, meta.ErrNotFound},
		{"region hidden by permission", "hidden_region", runtime.RegionDataRequest{}, meta.ErrNotFound},
	}
	for _, c := range cases {
		if _, err := f.eng.RegionData(ctx, s, 100, 4, c.region, c.req); !errors.Is(err, c.want) {
			t.Errorf("%s: err %v, want %v", c.name, err, c.want)
		}
	}
	if _, err := f.eng.RegionData(ctx, s, 100, 4, "names", runtime.RegionDataRequest{}); err != nil {
		t.Fatalf("table t dropped? %v", err)
	}
}

func TestRegionLimitCap(t *testing.T) {
	f := newFixture(t)
	f.asWorkspace(`insert into t select g, 'n' || g from generate_series(10, 1200) g`)
	s := f.login("viewer")
	d, err := f.eng.RegionData(context.Background(), s, 100, 4, "names", runtime.RegionDataRequest{Limit: 5000})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Rows) != 1000 || d.Total != 1194 {
		t.Fatalf("rows %d total %d", len(d.Rows), d.Total)
	}
}
