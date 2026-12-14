// Package appdir owns the app directory served by `apx dev`. It serialises
// re-imports triggered by file changes and builder saves, and skips content it
// has already imported, so the watcher does not re-import what the builder
// just wrote.
package appdir

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"apx/internal/meta"
	"apx/internal/staticfile"
	"apx/internal/yamlio"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Dir is an app directory imported into one workspace.
type Dir struct {
	Path, Workspace string
	Admin           *pgxpool.Pool
	OnImport        func(appID int) // after a successful import
	OnError         func(err error) // after a failed Reimport

	mu   sync.Mutex
	last snap // digests of the last imported content
}

// snap is the digest of the YAML files and of static/ separately, so a YAML
// -only Update can record its own part without claiming static/ was imported.
type snap struct{ yaml, static [32]byte }

// FileChange is one file write (Data) or delete (Data nil). Path is relative
// to the app dir and slash-separated.
type FileChange struct {
	Path string
	Data []byte
}

// Reimport imports the directory (YAML and static/) unless its content equals
// what was last imported. A failure is reported to OnError and returned.
func (d *Dir) Reimport(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.reimport(ctx, true)
}

// reimport imports the disk state; with skip it does nothing when the digest
// equals the last import. Callers hold d.mu.
func (d *Dir) reimport(ctx context.Context, skip bool) error {
	sum, files, err := d.snapshot()
	if err == nil && skip && sum == d.last {
		return nil
	}
	var l *yamlio.Loaded
	if err == nil {
		l, err = yamlio.ReadFS(os.DirFS(d.Path))
	}
	if err == nil {
		err = yamlio.ImportAppFiles(ctx, d.Admin, d.Workspace, l.App, files)
	}
	if err != nil {
		if d.OnError != nil {
			d.OnError(err)
		}
		return err
	}
	d.last = sum
	if d.OnImport != nil {
		d.OnImport(l.App.ID)
	}
	return nil
}

// Update reads the directory, lets fn compute the changes and the resulting
// app, imports that app into the database and only then writes the files, so
// files and database never disagree. If the import fails nothing is written.
func (d *Dir) Update(ctx context.Context, fn func(l *yamlio.Loaded) ([]FileChange, *meta.App, error)) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	l, err := yamlio.ReadFS(os.DirFS(d.Path))
	if err != nil {
		return err
	}
	changes, app, err := fn(l)
	if err != nil {
		return err
	}
	targets := make([]string, len(changes))
	for i, c := range changes {
		if targets[i], err = d.resolve(c.Path); err != nil {
			return err
		}
	}
	if err := yamlio.ImportApp(ctx, d.Admin, d.Workspace, app); err != nil {
		return err
	}
	if err := applyChanges(changes, targets); err != nil {
		// The database already holds the new app; bring it back in step
		// with whatever is on disk.
		return errors.Join(err, d.restore(ctx))
	}
	sum, err := d.yamlDigest()
	if err != nil {
		return err
	}
	d.last.yaml = sum
	if d.OnImport != nil {
		d.OnImport(app.ID)
	}
	return nil
}

// restore imports what is on disk (YAML and static files) after a failed
// write, so the database matches the files again. Callers hold d.mu.
func (d *Dir) restore(ctx context.Context) error {
	return d.reimport(ctx, false)
}

// UpdateStatic applies changes to files below static/ (paths relative to
// static/): the new file set is validated and imported together with the
// current YAML app, and only then written to / deleted from disk. If the
// import fails nothing is written.
func (d *Dir) UpdateStatic(ctx context.Context, changes []FileChange) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	l, err := yamlio.ReadFS(os.DirFS(d.Path))
	if err != nil {
		return err
	}
	cur, err := staticfile.ReadDir(os.DirFS(d.Path), "static")
	if err != nil {
		return fmt.Errorf("static: %w", err)
	}
	files, err := mergeFiles(cur, changes)
	if err != nil {
		return err
	}
	targets := make([]string, len(changes))
	for i, c := range changes {
		if targets[i], err = d.resolve("static/" + c.Path); err != nil {
			return err
		}
	}
	if err := yamlio.ImportAppFiles(ctx, d.Admin, d.Workspace, l.App, files); err != nil {
		return err
	}
	if err := applyChanges(changes, targets); err != nil {
		return errors.Join(err, d.restore(ctx))
	}
	sum, _, err := d.snapshot()
	if err != nil {
		return err
	}
	d.last = sum
	if d.OnImport != nil {
		d.OnImport(l.App.ID)
	}
	return nil
}

// mergeFiles applies changes to cur. Writes are validated with
// staticfile.New, deletes with CheckPath.
func mergeFiles(cur []staticfile.File, changes []FileChange) ([]staticfile.File, error) {
	m := make(map[string]staticfile.File, len(cur)+len(changes))
	existing := make(map[string]string, len(cur)) // lower-case path -> path
	for _, f := range cur {
		m[f.Path] = f
		existing[strings.ToLower(f.Path)] = f.Path
	}
	seen := make(map[string]string, len(changes))
	for _, c := range changes {
		key := strings.ToLower(c.Path)
		if prev, dup := seen[key]; dup {
			if prev == c.Path {
				return nil, fmt.Errorf("file %q appears more than once in one change set", c.Path)
			}
			return nil, fmt.Errorf("files %q and %q differ only in case", prev, c.Path)
		}
		seen[key] = c.Path
		if c.Data == nil {
			if err := staticfile.CheckPath(c.Path); err != nil {
				return nil, err
			}
			delete(m, c.Path)
			continue
		}
		if prev, ok := existing[key]; ok && prev != c.Path {
			// On a case-insensitive disk the write would replace prev.
			return nil, fmt.Errorf("file %q differs only in case from existing file %q", c.Path, prev)
		}
		f, err := staticfile.New(c.Path, c.Data)
		if err != nil {
			return nil, err
		}
		m[c.Path] = f
	}
	out := make([]staticfile.File, 0, len(m))
	for _, f := range m {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// FilesDir is a workspace files directory imported into one workspace.
type FilesDir struct {
	Path, Workspace string
	Admin           *pgxpool.Pool
	OnImport        func()          // after a successful import
	OnError         func(err error) // after a failed Reimport

	mu   sync.Mutex
	last [32]byte
	have bool
}

func (f *FilesDir) read() ([32]byte, []staticfile.File, error) {
	files, err := staticfile.ReadDir(os.DirFS(f.Path), ".")
	if err != nil {
		return [32]byte{}, nil, err
	}
	return filesDigest(files), files, nil
}

// Reimport imports the directory unless its content equals what was last
// imported. A failure is reported to OnError and returned.
func (f *FilesDir) Reimport(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reimport(ctx, true)
}

func (f *FilesDir) reimport(ctx context.Context, skip bool) error {
	sum, files, err := f.read()
	if err == nil && skip && f.have && sum == f.last {
		return nil
	}
	if err == nil {
		err = staticfile.ImportWorkspace(ctx, f.Admin, f.Workspace, files)
	}
	if err != nil {
		if f.OnError != nil {
			f.OnError(err)
		}
		return err
	}
	f.last, f.have = sum, true
	if f.OnImport != nil {
		f.OnImport()
	}
	return nil
}

// Update imports the directory content with changes applied and only then
// writes the changes to disk; if the import fails nothing is written.
func (f *FilesDir) Update(ctx context.Context, changes []FileChange) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, err := staticfile.ReadDir(os.DirFS(f.Path), ".")
	if err != nil {
		return err
	}
	files, err := mergeFiles(cur, changes)
	if err != nil {
		return err
	}
	d := Dir{Path: f.Path}
	targets := make([]string, len(changes))
	for i, c := range changes {
		if targets[i], err = d.resolve(c.Path); err != nil {
			return err
		}
	}
	if err := staticfile.ImportWorkspace(ctx, f.Admin, f.Workspace, files); err != nil {
		return err
	}
	if err := applyChanges(changes, targets); err != nil {
		return errors.Join(err, f.reimport(ctx, false))
	}
	sum, _, err := f.read()
	if err != nil {
		return err
	}
	f.last, f.have = sum, true
	if f.OnImport != nil {
		f.OnImport()
	}
	return nil
}

func filesDigest(files []staticfile.File) [32]byte {
	h := sha256.New()
	for _, f := range files {
		h.Write([]byte(f.Path))
		h.Write([]byte{0})
		h.Write(f.SHA256[:])
	}
	var sum [32]byte
	h.Sum(sum[:0])
	return sum
}

// applyChanges writes all changes, then performs the deletes.
func applyChanges(changes []FileChange, targets []string) error {
	for i, c := range changes {
		if c.Data != nil {
			if err := writeAtomic(targets[i], c.Data); err != nil {
				return err
			}
		}
	}
	for i, c := range changes {
		if c.Data == nil {
			if err := os.Remove(targets[i]); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

// Hash returns the SHA-256 (hex) of the file rel as it is on disk now, or
// "" if it does not exist.
func (d *Dir) Hash(rel string) (string, error) {
	p, err := d.resolve(rel)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// resolve maps a relative slash path to a path inside the dir.
func (d *Dir) resolve(rel string) (string, error) {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, `\`) || filepath.IsAbs(filepath.FromSlash(rel)) || filepath.VolumeName(rel) != "" {
		return "", fmt.Errorf("invalid path %q", rel)
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." {
			return "", fmt.Errorf("invalid path %q", rel)
		}
	}
	return filepath.Join(d.Path, filepath.FromSlash(rel)), nil
}

// snapshot digests app.yaml, pages/*.yaml and static/** (names and bytes)
// and returns the static files it read.
func (d *Dir) snapshot() (snap, []staticfile.File, error) {
	y, err := d.yamlDigest()
	if err != nil {
		return snap{}, nil, err
	}
	static, err := staticfile.ReadDir(os.DirFS(d.Path), "static")
	if err != nil {
		return snap{}, nil, fmt.Errorf("static: %w", err)
	}
	return snap{y, filesDigest(static)}, static, nil
}

// yamlDigest hashes app.yaml and pages/*.yaml (names and bytes, sorted).
func (d *Dir) yamlDigest() ([32]byte, error) {
	fsys := os.DirFS(d.Path)
	files, err := fs.Glob(fsys, "pages/*.yaml")
	if err != nil {
		return [32]byte{}, err
	}
	rels := append([]string{"app.yaml"}, files...)
	sort.Strings(rels)
	h := sha256.New()
	for _, rel := range rels {
		b, err := fs.ReadFile(fsys, rel)
		if err != nil {
			return [32]byte{}, err
		}
		h.Write([]byte(rel))
		h.Write([]byte{0})
		h.Write(b)
		h.Write([]byte{0})
	}
	var sum [32]byte
	h.Sum(sum[:0])
	return sum, nil
}

// writeAtomic writes data to a temp file beside path and renames it over.
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".apx-*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}
