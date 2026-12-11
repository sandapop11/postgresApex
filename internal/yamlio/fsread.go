package yamlio

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"

	"apx/internal/meta"

	"gopkg.in/yaml.v3"
)

// Loaded is an app parsed from a file tree. PageFiles maps each page number
// to its slash path relative to the app dir, e.g. "pages/p00007-form.yaml".
type Loaded struct {
	App       *meta.App
	PageFiles map[int]string
}

// ReadDir parses an app directory and applies the same defaults the database
// applies, so a parsed directory compares equal to its own export.
func ReadDir(dir string) (*meta.App, error) {
	l, err := ReadFS(os.DirFS(dir))
	if err != nil {
		return nil, err
	}
	return l.App, nil
}

// ReadFS parses an app laid out as app.yaml plus pages/*.yaml, then
// normalizes and validates it.
func ReadFS(fsys fs.FS) (*Loaded, error) {
	app := &meta.App{}
	if err := readYAML(fsys, "app.yaml", app); err != nil {
		return nil, err
	}
	app.Pages = map[int]*meta.Page{}
	files, err := fs.Glob(fsys, "pages/*.yaml")
	if err != nil {
		return nil, err
	}
	pageFiles := map[int]string{}
	for _, f := range files {
		p := &meta.Page{}
		if err := readYAML(fsys, f, p); err != nil {
			return nil, err
		}
		if p.No == 0 {
			return nil, fmt.Errorf("%s: page number (no) is required", f)
		}
		if _, dup := app.Pages[p.No]; dup {
			return nil, fmt.Errorf("%s: duplicate page %d", f, p.No)
		}
		app.Pages[p.No] = p
		pageFiles[p.No] = path.Clean(f)
	}
	Normalize(app)
	if err := Validate(app); err != nil {
		return nil, err
	}
	return &Loaded{App: app, PageFiles: pageFiles}, nil
}

func readYAML(fsys fs.FS, name string, v any) error {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}
