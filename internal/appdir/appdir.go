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
	last [32]byte // digest of the last imported content
}

// FileChange is one file write (Data) or delete (Data nil). Path is relative
// to the app dir and slash-separated.
type FileChange struct {
	Path string
	Data []byte
}

// Reimport imports the directory unless its content equals what was last
// imported. A failure is reported to OnError and returned.
func (d *Dir) Reimport(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	sum, err := d.digest()
	if err == nil && sum == d.last {
		return nil
	}
	var l *yamlio.Loaded
	if err == nil {
		l, err = yamlio.ReadFS(os.DirFS(d.Path))
	}
	if err == nil {
		err = yamlio.ImportApp(ctx, d.Admin, d.Workspace, l.App)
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
	sum, err := d.digest()
	if err != nil {
		return err
	}
	d.last = sum
	if d.OnImport != nil {
		d.OnImport(app.ID)
	}
	return nil
}

// restore imports what is on disk after a failed write, so the database
// matches the files again. Callers hold d.mu.
func (d *Dir) restore(ctx context.Context) error {
	sum, err := d.digest()
	var l *yamlio.Loaded
	if err == nil {
		l, err = yamlio.ReadFS(os.DirFS(d.Path))
	}
	if err == nil {
		err = yamlio.ImportApp(ctx, d.Admin, d.Workspace, l.App)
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

// digest hashes app.yaml and pages/*.yaml (names and bytes, sorted by name).
func (d *Dir) digest() ([32]byte, error) {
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
