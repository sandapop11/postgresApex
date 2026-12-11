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
