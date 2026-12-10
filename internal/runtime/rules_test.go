package runtime_test

import (
	"context"
	"errors"
	"testing"

	"apx/internal/meta"
	"apx/internal/runtime"
)

// I2: a computation whose condition is false must not stop later ones.
func TestComputationConditionSkipsOnlyItself(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	ctx := context.Background()
	p, err := f.eng.RenderPage(ctx, s, 100, 6, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Values["P6_B"] != "loaded" || p.Values["P6_A"] != "" {
		t.Fatalf("load computations: A=%q B=%q", p.Values["P6_A"], p.Values["P6_B"])
	}
	res, err := f.eng.Submit(ctx, s, 100, 6, runtime.SubmitRequest{})
	if err != nil || !res.OK {
		t.Fatalf("submit %+v %v", res, err)
	}
	if res.Items["P6_B"] != "submitted" || res.Items["P6_A"] != "" {
		t.Fatalf("submit computations: A=%q B=%q", res.Items["P6_A"], res.Items["P6_B"])
	}
}

// forged are values a client may not set on page 6: a display_only item, an
// item hidden by its condition (P6_SHOWN is not "yes" in session state) and
// an item behind a permission the user lacks.
var forged = map[string]string{"P6_RO": "forged", "P6_COND": "planted", "P6_SECRET": "stolen"}

func withForged(extra map[string]string) map[string]string {
	m := map[string]string{}
	for k, v := range forged {
		m[k] = v
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

// I3 / Review Focus 4: page-load URL params obey the submit acceptance rule
// and rejected params are neither used nor saved to session state.
func TestRenderAcceptanceRule(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	ctx := context.Background()
	p, err := f.eng.RenderPage(ctx, s, 100, 6, withForged(map[string]string{"P6_SHOWN": "a"}))
	if err != nil {
		t.Fatal(err)
	}
	if p.Values["P6_SHOWN"] != "a" || p.Values["P6_RO"] != "" {
		t.Fatalf("values %v", p.Values)
	}
	st := f.sessionState(s)
	for k, v := range forged {
		if st[k] == v {
			t.Errorf("%s=%q saved to session state", k, v)
		}
	}
	// The planted values must not reach later binds either.
	res, err := f.eng.RunAjax(ctx, s, 100, 6, "echo", nil)
	if err != nil || res.Items["P6_OUT"] != "||" {
		t.Fatalf("echo after render: %+v %v", res, err)
	}

	// Once P6_SHOWN=yes is in session state, P6_COND is visible and accepted.
	if _, err := f.eng.RenderPage(ctx, s, 100, 6, map[string]string{"P6_SHOWN": "yes"}); err != nil {
		t.Fatal(err)
	}
	p, err = f.eng.RenderPage(ctx, s, 100, 6, map[string]string{"P6_COND": "ok"})
	if err != nil || p.Values["P6_COND"] != "ok" {
		t.Fatalf("visible conditional item: %v %v", p.Values, err)
	}
}

// I3: region data requests obey the same rule; region conditions are
// evaluated on session state before client items are applied.
func TestRegionDataAcceptanceRule(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	ctx := context.Background()
	d, err := f.eng.RegionData(ctx, s, 100, 6, "echo", runtime.RegionDataRequest{Items: withForged(map[string]string{"P6_SHOWN": "s"})})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Rows) != 1 || d.Rows[0]["ro"] != nil || d.Rows[0]["cond"] != nil || d.Rows[0]["secret"] != nil || d.Rows[0]["shown"] != "s" {
		t.Fatalf("rows %v", d.Rows)
	}
	if _, err := f.eng.RegionData(ctx, s, 100, 6, "when_yes",
		runtime.RegionDataRequest{Items: map[string]string{"P6_SHOWN": "yes"}}); !errors.Is(err, meta.ErrNotFound) {
		t.Fatalf("region shown by a client-supplied item: %v", err)
	}
	if _, ok := f.sessionState(s)["P6_SHOWN"]; ok {
		t.Fatal("region data request saved session state")
	}
}

// I3: LOV and AJAX requests obey the same rule.
func TestLOVAndAjaxAcceptanceRule(t *testing.T) {
	f := newFixture(t)
	s := f.login("viewer")
	ctx := context.Background()
	r, err := f.eng.LOV(ctx, s, 100, 6, "P6_PICK", runtime.LOVRequest{Items: withForged(nil)})
	if err != nil || len(r.Rows) != 1 || r.Rows[0].Display != "||" {
		t.Fatalf("lov %+v %v", r, err)
	}
	res, err := f.eng.RunAjax(ctx, s, 100, 6, "echo", withForged(nil))
	if err != nil || res.Items["P6_OUT"] != "||" {
		t.Fatalf("ajax %+v %v", res, err)
	}
}
