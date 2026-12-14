package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"apx/internal/db/testdb"
	"apx/internal/staticfile"
	"apx/internal/workspace"
)

// filesEnv is a workspace holding a.css and b.js in its workspace scope.
func filesEnv(t *testing.T) (*testdb.DB, string) {
	t.Helper()
	ctx := context.Background()
	tdb := testdb.New(t)
	ws, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	var files []staticfile.File
	for p, d := range map[string]string{"a.css": "a{}", "b.js": "var b"} {
		f, err := staticfile.New(p, []byte(d))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	if err := staticfile.ImportWorkspace(ctx, tdb.Admin, ws.Name, files); err != nil {
		t.Fatal(err)
	}
	return tdb, ws.Name
}

func wsPaths(t *testing.T, tdb *testdb.DB, ws string) []string {
	t.Helper()
	rows, err := tdb.Admin.Query(context.Background(), `select f.path from apx.static_file f
		join apx.workspace w on w.id = f.workspace_id where w.name = $1 and f.app_id is null order by f.path`, ws)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

func TestFilesImportRefusesMissingOrNonDir(t *testing.T) {
	tdb, ws := filesEnv(t)
	ctx := context.Background()
	notDir := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Join(t.TempDir(), "missing"), notDir} {
		var out bytes.Buffer
		err := filesCmd(ctx, tdb.Admin, "import", ws, dir, &out)
		if err == nil || !strings.Contains(err.Error(), "not a directory") {
			t.Errorf("%s: err = %v", dir, err)
		}
		if got := wsPaths(t, tdb, ws); strings.Join(got, ",") != "a.css,b.js" {
			t.Errorf("%s: files changed to %v", dir, got)
		}
	}
}

func TestFilesImportReportsCounts(t *testing.T) {
	tdb, ws := filesEnv(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.css"), []byte("a{}"), 0o644)      // unchanged
	os.WriteFile(filepath.Join(dir, "b.js"), []byte("var b = 2"), 0o644) // changed
	os.WriteFile(filepath.Join(dir, "c.svg"), []byte("<svg/>"), 0o644)   // added
	os.WriteFile(filepath.Join(dir, "d.png"), []byte("png"), 0o644)      // added
	var out bytes.Buffer
	if err := filesCmd(context.Background(), tdb.Admin, "import", ws, dir, &out); err != nil {
		t.Fatal(err)
	}
	if want := "imported 4 workspace files into " + ws + ": 2 added, 1 changed, 0 deleted"; !strings.Contains(out.String(), want) {
		t.Errorf("output %q, want %q", out.String(), want)
	}
	os.Remove(filepath.Join(dir, "c.svg"))
	os.Remove(filepath.Join(dir, "d.png"))
	out.Reset()
	if err := filesCmd(context.Background(), tdb.Admin, "import", ws, dir, &out); err != nil {
		t.Fatal(err)
	}
	if want := "imported 2 workspace files into " + ws + ": 0 added, 0 changed, 2 deleted"; !strings.Contains(out.String(), want) {
		t.Errorf("output %q, want %q", out.String(), want)
	}
}

func TestFilesExportRefusesNonEmptyDir(t *testing.T) {
	tdb, ws := filesEnv(t)
	ctx := context.Background()
	for name, entry := range map[string]func(dir string) error{
		"file":   func(dir string) error { return os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("mine"), 0o644) },
		"hidden": func(dir string) error { return os.WriteFile(filepath.Join(dir, ".git"), []byte("x"), 0o644) },
		"subdir": func(dir string) error { return os.Mkdir(filepath.Join(dir, "sub"), 0o755) },
	} {
		dir := t.TempDir()
		if err := entry(dir); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadDir(dir)
		var out bytes.Buffer
		err := filesCmd(ctx, tdb.Admin, "export", ws, dir, &out)
		if err == nil || !strings.Contains(err.Error(), "not empty") {
			t.Errorf("%s: err = %v", name, err)
		}
		after, _ := os.ReadDir(dir)
		if len(after) != len(before) {
			t.Errorf("%s: dir changed: %v", name, after)
		}
	}
	notDir := filepath.Join(t.TempDir(), "file.txt")
	os.WriteFile(notDir, []byte("x"), 0o644)
	if err := filesCmd(ctx, tdb.Admin, "export", ws, notDir, &bytes.Buffer{}); err == nil {
		t.Error("export into a file: no error")
	}
}

func TestFilesExportNewOrEmptyDir(t *testing.T) {
	tdb, ws := filesEnv(t)
	ctx := context.Background()
	for _, dir := range []string{t.TempDir(), filepath.Join(t.TempDir(), "new", "dir")} {
		if err := filesCmd(ctx, tdb.Admin, "export", ws, dir, &bytes.Buffer{}); err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		for p, want := range map[string]string{"a.css": "a{}", "b.js": "var b"} {
			if b, err := os.ReadFile(filepath.Join(dir, p)); err != nil || string(b) != want {
				t.Errorf("%s/%s: %q %v", dir, p, b, err)
			}
		}
	}
}
