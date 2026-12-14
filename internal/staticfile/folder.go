package staticfile

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Skip reports whether a file or directory name is hidden or an editor temp
// name (.x, ~x, x~) that static folders ignore.
func Skip(n string) bool {
	return strings.HasPrefix(n, ".") || strings.HasPrefix(n, "~") || strings.HasSuffix(n, "~")
}

// ReadDir reads every static file below root in fsys. A missing root yields
// nil, nil. Hidden and editor temp files/dirs are skipped; any other invalid
// file fails the read, naming the file.
func ReadDir(fsys fs.FS, root string) ([]File, error) {
	if _, err := fs.Stat(fsys, root); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []File
	err := fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		if Skip(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(p, strings.TrimSuffix(root, "/")+"/")
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		f, err := New(rel, data)
		if err != nil {
			return err
		}
		out = append(out, f)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// WriteDir makes dir hold exactly files: changed files are written, all other
// files are removed (except hidden/editor-temp names that ReadDir skips), and subdirectories left empty are removed.
func WriteDir(dir string, files []File) error {
	want := make(map[string]File, len(files))
	for _, f := range files {
		if err := CheckPath(f.Path); err != nil {
			return err
		}
		want[f.Path] = f
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Remove files not wanted.
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != dir && Skip(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if _, ok := want[filepath.ToSlash(rel)]; !ok {
			return os.Remove(p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, f := range files {
		full := filepath.Join(dir, filepath.FromSlash(f.Path))
		if cur, err := os.ReadFile(full); err == nil && bytes.Equal(cur, f.Data) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, f.Data, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", f.Path, err)
		}
	}
	return removeEmptyDirs(dir, true)
}

func removeEmptyDirs(dir string, isRoot bool) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if e.IsDir() {
			if err := removeEmptyDirs(path.Join(filepath.ToSlash(dir), e.Name()), false); err != nil {
				return err
			}
		}
	}
	if isRoot {
		return nil
	}
	ents, err = os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(ents) == 0 {
		return os.Remove(dir)
	}
	return nil
}
