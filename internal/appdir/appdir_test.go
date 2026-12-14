package appdir_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"apx/internal/appdir"
	"apx/internal/db/testdb"
	"apx/internal/meta"
	"apx/internal/yamlio"
)

func setup(t *testing.T) (*appdir.Dir, *testdb.DB, *int32) {
	t.Helper()
	tdb := testdb.New(t)
	if _, err := tdb.Admin.Exec(context.Background(),
		"insert into apx.workspace(name, schema_name) values ('demo', 'ws_demo')"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	copyTree(t, "../runtime/testdata/app", dir)
	var n int32
	d := &appdir.Dir{Path: dir, Workspace: "demo", Admin: tdb.Admin,
		OnImport: func(int) { atomic.AddInt32(&n, 1) }}
	return d, tdb, &n
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func dbTitle(t *testing.T, tdb *testdb.DB, no int) string {
	t.Helper()
	var title string
	if err := tdb.Admin.QueryRow(context.Background(),
		"select title from apx.page where app_id = 100 and page_no = $1", no).Scan(&title); err != nil {
		t.Fatal(err)
	}
	return title
}

func TestReimportSkipsUnchanged(t *testing.T) {
	d, _, n := setup(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := d.Reimport(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if *n != 1 {
		t.Fatalf("OnImport called %d times, want 1", *n)
	}
}

func setTitle(l *yamlio.Loaded, title string) ([]appdir.FileChange, *meta.App, error) {
	p := l.App.Pages[1]
	p.Title = title
	b, err := yamlio.EncodePage(p)
	if err != nil {
		return nil, nil, err
	}
	return []appdir.FileChange{{Path: l.PageFiles[1], Data: b}}, l.App, nil
}

func TestUpdateImportsThenWrites(t *testing.T) {
	d, tdb, n := setup(t)
	ctx := context.Background()
	if err := d.Reimport(ctx); err != nil { // startup import, as in apx dev
		t.Fatal(err)
	}
	err := d.Update(ctx, func(l *yamlio.Loaded) ([]appdir.FileChange, *meta.App, error) {
		return setTitle(l, "Changed")
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := dbTitle(t, tdb, 1); got != "Changed" {
		t.Fatalf("db title = %q", got)
	}
	l, err := yamlio.ReadFS(os.DirFS(d.Path))
	if err != nil {
		t.Fatal(err)
	}
	if l.App.Pages[1].Title != "Changed" {
		t.Fatalf("file title = %q", l.App.Pages[1].Title)
	}
	before := *n
	if err := d.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	if *n != before {
		t.Fatalf("Reimport re-imported our own write")
	}
}

func TestUpdateImportFailureWritesNothing(t *testing.T) {
	d, tdb, _ := setup(t)
	ctx := context.Background()
	if err := d.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	orig := dbTitle(t, tdb, 1)
	file := filepath.Join(d.Path, "pages", "p00001-home.yaml")
	before, _ := os.ReadFile(file)
	err := d.Update(ctx, func(l *yamlio.Loaded) ([]appdir.FileChange, *meta.App, error) {
		p := l.App.Pages[1]
		p.Title = "Bad"
		p.Regions = append(p.Regions, meta.Region{StaticID: "hello", Type: "static"})
		b, err := yamlio.EncodePage(p)
		return []appdir.FileChange{{Path: l.PageFiles[1], Data: b}}, l.App, err
	})
	if err == nil {
		t.Fatal("expected error")
	}
	after, _ := os.ReadFile(file)
	if string(before) != string(after) {
		t.Fatal("file changed")
	}
	if got := dbTitle(t, tdb, 1); got != orig {
		t.Fatalf("db title = %q, want %q", got, orig)
	}
}

func TestUpdateRejectsEscapingPath(t *testing.T) {
	d, _, _ := setup(t)
	for _, p := range []string{"../x.yaml", "pages/../../x.yaml", "/abs.yaml"} {
		err := d.Update(context.Background(), func(l *yamlio.Loaded) ([]appdir.FileChange, *meta.App, error) {
			return []appdir.FileChange{{Path: p, Data: []byte("x")}}, l.App, nil
		})
		if err == nil {
			t.Fatalf("path %q accepted", p)
		}
	}
}

func TestUpdateSerialised(t *testing.T) {
	d, _, _ := setup(t)
	ctx := context.Background()
	const n = 10
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs <- d.Update(ctx, func(l *yamlio.Loaded) ([]appdir.FileChange, *meta.App, error) {
				p := l.App.Pages[1]
				p.Regions = append(p.Regions, meta.Region{StaticID: "extra" + strconv.Itoa(i), Type: "static"})
				b, err := yamlio.EncodePage(p)
				return []appdir.FileChange{{Path: l.PageFiles[1], Data: b}}, l.App, err
			})
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	l, err := yamlio.ReadFS(os.DirFS(d.Path))
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, r := range l.App.Pages[1].Regions {
		have[r.StaticID] = true
	}
	for i := 0; i < n; i++ {
		if !have["extra"+strconv.Itoa(i)] {
			t.Fatalf("region extra%d lost", i)
		}
	}
}

func TestUpdateWriteFailureRestoresDB(t *testing.T) {
	d, tdb, n := setup(t)
	ctx := context.Background()
	if err := d.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	orig := dbTitle(t, tdb, 1)
	before := atomic.LoadInt32(n)
	err := d.Update(ctx, func(l *yamlio.Loaded) ([]appdir.FileChange, *meta.App, error) {
		l.App.Pages[1].Title = "Lost"
		// the parent "component" is a regular file, so the write fails
		return []appdir.FileChange{{Path: l.PageFiles[1] + "/x.yaml", Data: []byte("x")}}, l.App, nil
	})
	if err == nil {
		t.Fatal("expected write error")
	}
	if got := dbTitle(t, tdb, 1); got != orig {
		t.Fatalf("db title = %q, want %q (restored from disk)", got, orig)
	}
	if atomic.LoadInt32(n) != before+1 {
		t.Fatalf("OnImport not called after restore")
	}
	if err := d.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(n) != before+1 {
		t.Fatal("Reimport after restore re-imported")
	}
}

func TestReimportGlobMetacharactersInPath(t *testing.T) {
	d, tdb, n := setup(t)
	dir := filepath.Join(t.TempDir(), "app[1]")
	copyTree(t, d.Path, dir)
	d.Path = dir
	ctx := context.Background()
	if err := d.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "pages", "p00001-home.yaml")
	b, _ := os.ReadFile(file)
	if err := os.WriteFile(file, bytes.Replace(b, []byte("title: Home"), []byte("title: Edited"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	before := atomic.LoadInt32(n)
	if err := d.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(n) != before+1 {
		t.Fatal("hand edit not re-imported")
	}
	if got := dbTitle(t, tdb, 1); got != "Edited" {
		t.Fatalf("db title = %q", got)
	}
}

func countFiles(t *testing.T, tdb *testdb.DB, query string) int {
	t.Helper()
	var n int
	if err := tdb.Admin.QueryRow(context.Background(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

const appFilesQ = "select count(*) from apx.static_file where app_id = 100"

func TestUpdateStaticWritesAfterImport(t *testing.T) {
	d, tdb, _ := setup(t)
	ctx := context.Background()
	if err := d.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	png := []byte("\x89PNG")
	if err := d.UpdateStatic(ctx, []appdir.FileChange{{Path: "img/a.png", Data: png}, {Path: "a.css", Data: []byte("a{}")}}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(d.Path, "static", "img", "a.png"))
	if err != nil || !bytes.Equal(got, png) {
		t.Fatalf("file on disk: %q, %v", got, err)
	}
	if n := countFiles(t, tdb, appFilesQ); n != 2 {
		t.Fatalf("db rows = %d, want 2", n)
	}

	// Reference a.css, then try to delete it: refused, disk and DB unchanged.
	app, err := os.ReadFile(filepath.Join(d.Path, "app.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d.Path, "app.yaml"), append([]byte("css_files:\n  - \"#APP_FILES#a.css\"\n"), app...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateStatic(ctx, []appdir.FileChange{{Path: "a.css"}}); err == nil {
		t.Fatal("deleting a referenced file succeeded")
	}
	if _, err := os.Stat(filepath.Join(d.Path, "static", "a.css")); err != nil {
		t.Fatalf("file removed despite failed import: %v", err)
	}
	if n := countFiles(t, tdb, appFilesQ); n != 2 {
		t.Fatalf("db rows = %d, want 2", n)
	}
	// Bad paths are rejected.
	for _, p := range []string{"../x.css", "my file.css", "x.exe"} {
		if err := d.UpdateStatic(ctx, []appdir.FileChange{{Path: p, Data: []byte("x")}}); err == nil {
			t.Fatalf("path %q accepted", p)
		}
	}
	if err := d.UpdateStatic(ctx, []appdir.FileChange{{Path: "../x.css"}}); err == nil {
		t.Fatal("delete of bad path accepted")
	}
}

func TestReimportSkipsUnchangedStatic(t *testing.T) {
	d, tdb, n := setup(t)
	ctx := context.Background()
	if err := os.MkdirAll(filepath.Join(d.Path, "static"), 0o755); err != nil {
		t.Fatal(err)
	}
	css := filepath.Join(d.Path, "static", "a.css")
	if err := os.WriteFile(css, []byte("a{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := d.Reimport(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if *n != 1 {
		t.Fatalf("OnImport called %d times, want 1", *n)
	}
	if c := countFiles(t, tdb, appFilesQ); c != 1 {
		t.Fatalf("db rows = %d, want 1", c)
	}
	if err := os.WriteFile(css, []byte("a{color:red}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	if *n != 2 {
		t.Fatalf("changed static: OnImport called %d times, want 2", *n)
	}
}

func TestFilesDirUpdate(t *testing.T) {
	tdb := testdb.New(t)
	ctx := context.Background()
	if _, err := tdb.Admin.Exec(ctx, "insert into apx.workspace(name, schema_name) values ('demo', 'ws_demo')"); err != nil {
		t.Fatal(err)
	}
	var calls int32
	f := &appdir.FilesDir{Path: t.TempDir(), Workspace: "demo", Admin: tdb.Admin,
		OnImport: func() { atomic.AddInt32(&calls, 1) }}
	q := "select count(*) from apx.static_file where app_id is null"
	if err := f.Update(ctx, []appdir.FileChange{{Path: "lib/x.js", Data: []byte("1")}, {Path: "y.css", Data: []byte("b{}")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.Path, "lib", "x.js")); err != nil {
		t.Fatal(err)
	}
	if n := countFiles(t, tdb, q); n != 2 {
		t.Fatalf("rows = %d, want 2", n)
	}
	if err := f.Update(ctx, []appdir.FileChange{{Path: "lib/x.js"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.Path, "lib", "x.js")); !os.IsNotExist(err) {
		t.Fatalf("x.js still on disk: %v", err)
	}
	if n := countFiles(t, tdb, q); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	before := atomic.LoadInt32(&calls)
	if err := f.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&calls) != before {
		t.Fatal("Reimport of unchanged dir imported")
	}
	if err := os.WriteFile(filepath.Join(f.Path, "z.txt"), []byte("z"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	if n := countFiles(t, tdb, q); n != 2 {
		t.Fatalf("rows = %d, want 2", n)
	}
	if err := f.Update(ctx, []appdir.FileChange{{Path: "bad name.css", Data: []byte("x")}}); err == nil {
		t.Fatal("bad name accepted")
	}
}

func TestUpdateStaticRejectsSkippedAndDuplicates(t *testing.T) {
	d, _, _ := setup(t)
	ctx := context.Background()
	for _, p := range []string{".x.css", "img/.cache/a.png", "a.css~"} {
		if err := d.UpdateStatic(ctx, []appdir.FileChange{{Path: p, Data: []byte("x")}}); err == nil {
			t.Fatalf("path %q accepted", p)
		}
	}
	for _, ch := range [][]appdir.FileChange{
		{{Path: "a.css", Data: []byte("1")}, {Path: "a.css", Data: []byte("2")}},
		{{Path: "a.css", Data: []byte("1")}, {Path: "A.css", Data: []byte("2")}},
	} {
		if err := d.UpdateStatic(ctx, ch); err == nil {
			t.Fatalf("duplicate changes %v accepted", ch)
		}
	}
	f := &appdir.FilesDir{Path: t.TempDir(), Workspace: "demo", Admin: d.Admin}
	if err := f.Update(ctx, []appdir.FileChange{{Path: ".hidden.css", Data: []byte("x")}}); err == nil {
		t.Fatal("hidden workspace file accepted")
	}
}

// A failed startup Reimport must not let a YAML-only Update hide static files.
func TestUpdateAfterFailedReimportStillImportsStatic(t *testing.T) {
	d, tdb, _ := setup(t)
	ctx := context.Background()
	if err := os.MkdirAll(filepath.Join(d.Path, "static"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d.Path, "static", "a.css"), []byte("a{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	appPath := filepath.Join(d.Path, "app.yaml")
	good, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	// css_files entry naming a missing file makes the import fail.
	if err := os.WriteFile(appPath, append([]byte("css_files:\n  - \"#APP_FILES#missing.css\"\n"), good...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.Reimport(ctx); err == nil {
		t.Fatal("expected failing Reimport")
	}
	if err := os.WriteFile(appPath, good, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.Update(ctx, setTitle2); err != nil {
		t.Fatal(err)
	}
	if err := d.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	if n := countFiles(t, tdb, appFilesQ); n != 1 {
		t.Fatalf("db static rows = %d, want 1", n)
	}
}

func setTitle2(l *yamlio.Loaded) ([]appdir.FileChange, *meta.App, error) {
	return setTitle(l, "Changed")
}

// An upload whose path differs from an existing file's only in case is
// refused (on a case-insensitive disk it would overwrite that file while
// the database kept two rows); replacing the exact path still works.
func TestUpdateRejectsCaseOnlyClash(t *testing.T) {
	d, tdb, _ := setup(t)
	ctx := context.Background()
	if err := d.UpdateStatic(ctx, []appdir.FileChange{{Path: "img/logo.png", Data: []byte("one")}}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"img/Logo.png", "IMG/logo.png"} {
		if err := d.UpdateStatic(ctx, []appdir.FileChange{{Path: p, Data: []byte("two")}}); err == nil {
			t.Errorf("app: %q accepted next to img/logo.png", p)
		}
	}
	if b, err := os.ReadFile(filepath.Join(d.Path, "static", "img", "logo.png")); err != nil || string(b) != "one" {
		t.Fatalf("logo.png on disk: %q %v", b, err)
	}
	if n := countFiles(t, tdb, appFilesQ); n != 1 {
		t.Fatalf("app rows = %d, want 1", n)
	}
	if err := d.UpdateStatic(ctx, []appdir.FileChange{{Path: "img/logo.png", Data: []byte("three")}}); err != nil {
		t.Fatalf("exact replace: %v", err)
	}

	f := &appdir.FilesDir{Path: t.TempDir(), Workspace: "demo", Admin: d.Admin}
	if err := f.Update(ctx, []appdir.FileChange{{Path: "brand/a.css", Data: []byte("a{}")}}); err != nil {
		t.Fatal(err)
	}
	if err := f.Update(ctx, []appdir.FileChange{{Path: "brand/A.css", Data: []byte("b{}")}}); err == nil {
		t.Error("workspace: brand/A.css accepted next to brand/a.css")
	}
	if n := countFiles(t, tdb, "select count(*) from apx.static_file where app_id is null"); n != 1 {
		t.Fatalf("workspace rows = %d, want 1", n)
	}
	if b, err := os.ReadFile(filepath.Join(f.Path, "brand", "a.css")); err != nil || string(b) != "a{}" {
		t.Fatalf("a.css on disk: %q %v", b, err)
	}
}
