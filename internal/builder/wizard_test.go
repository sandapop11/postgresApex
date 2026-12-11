package builder_test

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"apx/internal/builder"
	"apx/internal/meta"
	"apx/internal/yamlio"
)

var update = flag.Bool("update", false, "rewrite the wizard golden files")

var wizardCols = []builder.Column{
	{Name: "id", Type: "integer", PK: true},
	{Name: "customer_id", Type: "integer", Nullable: true, FKTable: "customers", FKColumn: "id"},
	{Name: "title", Type: "character varying(100)"},
	{Name: "price", Type: "numeric(12,2)", Nullable: true},
	{Name: "qty", Type: "integer", Nullable: true},
	{Name: "due", Type: "date", Nullable: true},
	{Name: "created_at", Type: "timestamp with time zone", Nullable: true},
	{Name: "active", Type: "boolean"},
	{Name: "notes", Type: "text", Nullable: true},
}

var wizardFK = map[string][]builder.Column{
	"customers": {{Name: "id", Type: "integer", PK: true}, {Name: "name", Type: "text"}},
}

func wizardReq(template string) builder.WizardRequest {
	return builder.WizardRequest{Template: template, No: 20, Alias: "orders", Title: "Orders", Table: "orders",
		FormNo: 21, FormAlias: "order-form", CreateLOVs: true}
}

// generated renders the pages of one template. list_form has two pages: they
// are concatenated into one golden file as YAML documents separated by "---".
func generated(t *testing.T, template string) []byte {
	t.Helper()
	pages, _, err := builder.Generate(wizardReq(template), wizardCols, wizardFK, &meta.App{})
	if err != nil {
		t.Fatal(err)
	}
	// the route writes normalized pages, so the goldens are normalized too
	app := &meta.App{Pages: map[int]*meta.Page{}}
	for _, p := range pages {
		app.Pages[p.No] = p
	}
	yamlio.Normalize(app)
	var out [][]byte
	for _, p := range pages {
		b, err := yamlio.EncodePage(p)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, b)
	}
	return bytes.Join(out, []byte("---\n"))
}

func TestGenerateGolden(t *testing.T) {
	for _, tpl := range []string{"blank", "report", "grid", "form", "list_form"} {
		t.Run(tpl, func(t *testing.T) {
			got := generated(t, tpl)
			file := filepath.Join("testdata", "wizard", tpl+".yaml")
			if *update {
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("%s differs from golden (run with -update to rewrite):\n%s", tpl, got)
			}
		})
	}
}

func TestGenerateLOVs(t *testing.T) {
	_, lovs, err := builder.Generate(wizardReq("form"), wizardCols, wizardFK, &meta.App{})
	if err != nil {
		t.Fatal(err)
	}
	if got := lovs["customers"]; got == nil || got.SQL != `select "name" d, "id" r from "customers" order by 1` {
		t.Fatalf("customers LOV = %+v", got)
	}
	if got := lovs["yes_no_bool"]; got == nil || got.Type != "static" || len(got.StaticValues) != 2 {
		t.Fatalf("yes_no_bool LOV = %+v", got)
	}
	// existing LOVs are kept; create_lovs=false creates none
	_, lovs, _ = builder.Generate(wizardReq("form"), wizardCols, wizardFK,
		&meta.App{LOVs: map[string]*meta.LOV{"customers": {}}})
	if lovs["customers"] != nil || lovs["yes_no_bool"] == nil {
		t.Fatalf("lovs = %v", lovs)
	}
	req := wizardReq("form")
	req.CreateLOVs = false
	if _, lovs, _ = builder.Generate(req, wizardCols, wizardFK, &meta.App{}); len(lovs) != 0 {
		t.Fatalf("lovs = %v", lovs)
	}
}

func TestGenerateRejects(t *testing.T) {
	bad := map[string]func(r *builder.WizardRequest){
		"template": func(r *builder.WizardRequest) { r.Template = "nope" },
		"no":       func(r *builder.WizardRequest) { r.No = 0 },
		"alias":    func(r *builder.WizardRequest) { r.Alias = "a b" },
		"mode":     func(r *builder.WizardRequest) { r.Mode = "popup" },
		"formno":   func(r *builder.WizardRequest) { r.FormNo = r.No },
	}
	for name, mut := range bad {
		r := wizardReq("list_form")
		mut(&r)
		if _, _, err := builder.Generate(r, wizardCols, wizardFK, &meta.App{}); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	nopk := []builder.Column{{Name: "a", Type: "text"}}
	if _, _, err := builder.Generate(wizardReq("form"), nopk, nil, &meta.App{}); err == nil {
		t.Error("form without pk: want error")
	}
	if _, _, err := builder.Generate(wizardReq("report"), nopk, nil, &meta.App{}); err != nil {
		t.Errorf("report without pk: %v", err)
	}
}

func TestWizardPagesImport(t *testing.T) {
	e := newEnv(t)
	app, err := yamlio.ReadDir(e.appDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, tpl := range []string{"blank", "report", "grid", "form", "list_form"} {
		req := wizardReq(tpl)
		req.No = 40
		req.FormNo = 41
		pages, lovs, err := builder.Generate(req, wizardCols, wizardFK, app)
		if err != nil {
			t.Fatal(err)
		}
		for n, l := range lovs {
			app.LOVs[n] = l
		}
		for _, p := range pages {
			app.Pages[p.No] = p
		}
		if err := yamlio.ImportApp(context.Background(), e.tdb.Admin, e.target.Name, app); err != nil {
			t.Fatalf("%s: %v", tpl, err)
		}
		for _, p := range pages {
			delete(app.Pages, p.No)
		}
	}
}

func TestWizardRoute(t *testing.T) {
	s := newSession(t)
	sc := s.e.target.Schema
	s.e.exec("set role " + sc + `; create table customers (id int primary key, name text not null);
		create table orders (id int primary key, customer_id int references customers(id), title text not null, active boolean not null);
		reset role`)

	body := map[string]any{"template": "list_form", "no": 20, "alias": "orders", "title": "Orders",
		"table": "orders", "form_no": 21, "form_alias": "order-form", "create_lovs": true}
	out := s.mustCall("POST", "page", body)
	nos, _ := out["pages"].([]any)
	if len(nos) != 2 || nos[0] != float64(20) || nos[1] != float64(21) {
		t.Fatalf("pages = %v", out)
	}
	if !s.exists("pages/p00020-orders.yaml") || !s.exists("pages/p00021-order-form.yaml") {
		t.Fatalf("files = %v", s.snapshot())
	}
	app := string(s.file("app.yaml"))
	if !strings.Contains(app, "customers:") || !strings.Contains(app, "yes_no_bool:") {
		t.Fatalf("app.yaml lacks LOVs:\n%s", app)
	}
	if st, out := s.call("POST", "page", body); st != 422 {
		t.Fatalf("existing page: status %d %v", st, out)
	}
	body["no"], body["form_no"], body["alias"], body["form_alias"] = 22, 20, "o2", "o2-form"
	if st, _ := s.call("POST", "page", body); st != 422 {
		t.Fatalf("existing form page: status %d", st)
	}
	if s.exists("pages/p00022-o2.yaml") {
		t.Fatal("partial write")
	}
	body["table"] = "nope"
	if st, _ := s.call("POST", "page", body); st != 404 {
		t.Fatalf("unknown table: status %d", st)
	}
	// files are canonical: equal to the encoding of the page as imported
	l, err := yamlio.ReadFS(os.DirFS(s.e.appDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, no := range []int{20, 21} {
		want, err := yamlio.EncodePage(l.App.Pages[no])
		if err != nil {
			t.Fatal(err)
		}
		if got := s.file(l.PageFiles[no]); !bytes.Equal(got, want) {
			t.Fatalf("page %d file is not canonical:\n%s\nwant:\n%s", no, got, want)
		}
	}
	if errs := s.e.importErrors(); len(errs) != 0 {
		t.Fatalf("import errors: %v", errs)
	}
}

func TestGenerateQuotesLOVIdentifiers(t *testing.T) {
	cols := []builder.Column{{Name: "id", Type: "integer", PK: true},
		{Name: "item", Type: "integer", Nullable: true, FKTable: "Order Items", FKColumn: "Id"}}
	fk := map[string][]builder.Column{"Order Items": {{Name: "Id", Type: "integer", PK: true}, {Name: "Name", Type: "text"}}}
	_, lovs, err := builder.Generate(wizardReq("form"), cols, fk, &meta.App{})
	if err != nil {
		t.Fatal(err)
	}
	want := `select "Name" d, "Id" r from "Order Items" order by 1`
	if got := lovs["Order Items"]; got == nil || got.SQL != want {
		t.Fatalf("LOV = %+v, want SQL %s", got, want)
	}
}

func TestWizardQuotedLOVValidates(t *testing.T) {
	s := newSession(t)
	s.e.exec("set role " + s.e.target.Schema + `; create table "Order Items" ("Id" int primary key, "Name" text not null);
		create table orders (id int primary key, item int references "Order Items"("Id"));
		reset role`)
	s.mustCall("POST", "page", map[string]any{"template": "form", "no": 30, "alias": "o", "title": "O",
		"table": "orders", "create_lovs": true})
	lovs := s.mustCall("GET", "app", nil)["lovs"].(map[string]any)
	lov, ok := lovs["Order Items"].(map[string]any)
	if !ok {
		t.Fatalf("lovs = %v", lovs)
	}
	if out := s.validate(lov["sql"].(string)); out["ok"] != true {
		t.Fatalf("LOV sql %v does not validate: %v", lov["sql"], out)
	}
}
