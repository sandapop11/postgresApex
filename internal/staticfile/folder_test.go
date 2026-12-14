package staticfile

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestReadDirSkipsHiddenAndTemp(t *testing.T) {
	fsys := fstest.MapFS{
		"static/a.css":      {Data: []byte("a")},
		"static/.a.css.swp": {Data: []byte("x")},
		"static/~$b.png":    {Data: []byte("x")},
		"static/c.png~":     {Data: []byte("x")},
		"static/.DS_Store":  {Data: []byte("x")},
		"static/.git/x.css": {Data: []byte("x")},
	}
	files, err := ReadDir(fsys, "static")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "a.css" {
		t.Fatalf("%+v", files)
	}
}

func TestReadDirRejectsBadName(t *testing.T) {
	fsys := fstest.MapFS{"static/My Logo.png": {Data: []byte("x")}}
	_, err := ReadDir(fsys, "static")
	if err == nil || !bytes.Contains([]byte(err.Error()), []byte("My Logo.png")) {
		t.Fatalf("%v", err)
	}
}

func TestReadDirMissingRoot(t *testing.T) {
	files, err := ReadDir(fstest.MapFS{"x": {}}, "static")
	if files != nil || err != nil {
		t.Fatal(files, err)
	}
}

func TestReadDirSortedNested(t *testing.T) {
	fsys := fstest.MapFS{"s/z.css": {Data: []byte("z")}, "s/img/b.png": {Data: []byte("b")}, "s/a.js": {Data: []byte("a")}}
	files, err := ReadDir(fsys, "s")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range files {
		got = append(got, f.Path)
	}
	want := []string{"a.js", "img/b.png", "z.css"}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("%v", got)
	}
}

func TestWriteDirReplaces(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "static")
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "old.css"), []byte("o"), 0o644)
	os.WriteFile(filepath.Join(dir, "sub", "old.png"), []byte("o"), 0o644)
	os.WriteFile(filepath.Join(dir, "keep.css"), []byte("same"), 0o644)
	var files []File
	for p, d := range map[string]string{"keep.css": "same", "new.js": "n", "img/l.png": "png"} {
		f, err := New(p, []byte(d))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	if err := WriteDir(dir, files); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"old.css", "sub/old.png", "sub"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); !os.IsNotExist(err) {
			t.Errorf("%s still exists", gone)
		}
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.Path)))
		if err != nil || !bytes.Equal(b, f.Data) {
			t.Errorf("%s: %v", f.Path, err)
		}
	}
	// empty list on missing dir creates nothing harmful
	if err := WriteDir(filepath.Join(t.TempDir(), "none"), nil); err != nil {
		t.Fatal(err)
	}
}

func TestWriteDirKeepsHiddenAndTemp(t *testing.T) {
	dir := t.TempDir()
	keep := []string{".gitkeep", "sub/.a.css.swp", "~$b.png", "c.png~"}
	for _, k := range keep {
		p := filepath.Join(dir, filepath.FromSlash(k))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "old.css"), []byte("o"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteDir(dir, nil); err != nil {
		t.Fatal(err)
	}
	for _, k := range keep {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(k))); err != nil {
			t.Fatalf("%s removed: %v", k, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "old.css")); err == nil {
		t.Fatal("old.css kept")
	}
}
