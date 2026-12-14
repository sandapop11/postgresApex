package builder

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"apx/internal/appdir"
	"apx/internal/auth"
	"apx/internal/meta"
	"apx/internal/yamlio"

	"gopkg.in/yaml.v3"
)

// maxBody caps request bodies (a page with long SQL or print templates is
// still far smaller).
const maxBody = 8 << 20

// apiError is an error with its HTTP status and extra JSON fields. Handlers
// and Update callbacks return it so the status never depends on message text.
type apiError struct {
	status int
	msg    string
	extra  map[string]any
}

func (e *apiError) Error() string { return e.msg }

func badRequest(format string, args ...any) error {
	return &apiError{status: http.StatusBadRequest, msg: fmt.Sprintf(format, args...)}
}

func invalid(err error) error {
	return &apiError{status: http.StatusUnprocessableEntity, msg: err.Error()}
}

func notFound(format string, args ...any) error {
	return &apiError{status: http.StatusNotFound, msg: fmt.Sprintf(format, args...)}
}

func conflict(current string) error {
	return &apiError{status: http.StatusConflict, msg: "changed on disk; reload", extra: map[string]any{"current_hash": current}}
}

func writeErr(w http.ResponseWriter, err error) {
	var ae *apiError
	if !errors.As(err, &ae) {
		ae = &apiError{status: http.StatusInternalServerError, msg: err.Error()}
	}
	body := map[string]any{"error": ae.msg}
	for k, v := range ae.extra {
		body[k] = v
	}
	writeJSON(w, ae.status, body)
}

// readJSON decodes the request body into v, refusing unknown fields.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeErr(w, badRequest("invalid request: %v", err))
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeErr(w, badRequest("invalid request: trailing data"))
		return false
	}
	return true
}

func pageNo(r *http.Request) (int, error) {
	no, err := strconv.Atoi(r.PathValue("no"))
	if err != nil || no <= 0 {
		return 0, badRequest("invalid page number %q", r.PathValue("no"))
	}
	return no, nil
}

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// mutate runs fn under Dir.Update. Errors fn returns keep their own status;
// anything Update fails with after fn succeeded is a rejected import (422)
// unless it is a file system error (500).
func (a *API) mutate(ctx context.Context, fn func(l *yamlio.Loaded) ([]appdir.FileChange, *meta.App, error)) error {
	fnDone := false
	err := a.dir.Update(ctx, func(l *yamlio.Loaded) ([]appdir.FileChange, *meta.App, error) {
		changes, app, err := fn(l)
		fnDone = err == nil
		return changes, app, err
	})
	return classify(err, fnDone)
}

// classify maps an Update error to an API error. Errors from fn keep their
// status; after fn succeeded, a file system failure (including a failed
// rename or a syscall error) is a 500 and anything else a rejected import
// (422).
func classify(err error, fnDone bool) error {
	var ae *apiError
	var pe *fs.PathError
	var le *os.LinkError
	var se *os.SyscallError
	switch {
	case err == nil, errors.As(err, &ae):
		return err
	case fnDone && !errors.As(err, &pe) && !errors.As(err, &le) && !errors.As(err, &se):
		return invalid(err)
	}
	return err
}

// checkBase fails with a conflict unless the file on disk still has the hash
// the client loaded. It must run inside the Update callback.
func (a *API) checkBase(rel, base string) error {
	cur, err := a.dir.Hash(rel)
	if err != nil {
		return err
	}
	if cur != base {
		return conflict(cur)
	}
	return nil
}

// settle normalizes and validates the edited app, as the importer will.
func settle(app *meta.App) error {
	yamlio.Normalize(app)
	if err := yamlio.Validate(app); err != nil {
		return invalid(err)
	}
	return nil
}

// snapshot reads the app dir and the hash of app.yaml and every page file,
// each taken before the read that returns the content, so a hash is never
// newer than the content it labels.
func (a *API) snapshot() (*yamlio.Loaded, map[string]string, error) {
	var l *yamlio.Loaded
	var hashes map[string]string
	for try := 0; try < 3; try++ {
		first, err := yamlio.ReadFS(os.DirFS(a.dir.Path))
		if err != nil {
			return nil, nil, err
		}
		hashes = map[string]string{}
		files := []string{"app.yaml"}
		for _, f := range first.PageFiles {
			files = append(files, f)
		}
		for _, f := range files {
			if hashes[f], err = a.dir.Hash(f); err != nil {
				return nil, nil, err
			}
		}
		if l, err = yamlio.ReadFS(os.DirFS(a.dir.Path)); err != nil {
			return nil, nil, err
		}
		if reflect.DeepEqual(first.PageFiles, l.PageFiles) {
			break
		}
	}
	return l, hashes, nil
}

// pageRefs is References with File set to the real file name of each page.
func pageRefs(l *yamlio.Loaded, no int) []Reference {
	refs := References(l.App, no)
	byCanonical := map[string]string{}
	for pno, p := range l.App.Pages {
		byCanonical[yamlio.PageFileName(p)] = l.PageFiles[pno]
	}
	for i := range refs {
		if f, ok := byCanonical[refs[i].File]; ok {
			refs[i].File = f
		}
	}
	if refs == nil {
		refs = []Reference{}
	}
	return refs
}

func (a *API) getApp(w http.ResponseWriter, _ *http.Request, _ *auth.Session) {
	l, hashes, err := a.snapshot()
	if err != nil {
		writeErr(w, err)
		return
	}
	type pageInfo struct {
		No    int    `json:"no"`
		Alias string `json:"alias"`
		Title string `json:"title"`
		Mode  string `json:"mode"`
		File  string `json:"file"`
		Hash  string `json:"hash"`
	}
	pages := []pageInfo{}
	for _, no := range sortedPageNos(l.App) {
		p := l.App.Pages[no]
		f := l.PageFiles[no]
		pages = append(pages, pageInfo{no, p.Alias, p.Title, p.Mode, f, hashes[f]})
	}
	nav := l.App.Nav
	if nav == nil {
		nav = []meta.NavEntry{}
	}
	schema := ""
	if a.dir.Workspace != "" {
		schema = "ws_" + a.dir.Workspace
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"app_id": l.App.ID, "alias": l.App.Alias, "name": l.App.Name,
		"workspace": a.dir.Workspace, "schema": schema, "home_page": l.App.HomePage,
		"app_hash": hashes["app.yaml"], "pages": pages, "lovs": l.App.LOVs, "nav": nav,
		"auth_keys": authKeys(l.App),
		"assets": map[string]any{
			"css_files": nonNil(l.App.CSSFiles), "js_files": nonNil(l.App.JSFiles),
			"css": l.App.CSS, "js": l.App.JS,
		},
		"theme": l.App.Theme,
	})
}

// authKeys returns the sorted distinct permission keys the app uses, without
// the "!" (negation) prefix.
func authKeys(app *meta.App) []string {
	set := map[string]bool{}
	add := func(k string) {
		if k = strings.TrimPrefix(k, "!"); k != "" {
			set[k] = true
		}
	}
	add(app.AuthKey)
	for _, p := range app.Pages {
		add(p.AuthKey)
		for _, r := range p.Regions {
			add(r.AuthKey)
			for _, c := range r.Columns {
				add(c.AuthKey)
			}
		}
		for _, it := range p.Items {
			add(it.AuthKey)
		}
		for _, b := range p.Buttons {
			add(b.AuthKey)
		}
		for _, da := range p.DynamicActions {
			add(da.AuthKey)
		}
	}
	for _, n := range app.Nav {
		add(n.AuthKey)
	}
	for _, pt := range app.PrintTemplates {
		add(pt.AuthKey)
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (a *API) getPage(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	no, err := pageNo(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	l, hashes, err := a.snapshot()
	if err != nil {
		writeErr(w, err)
		return
	}
	p, ok := l.App.Pages[no]
	if !ok {
		writeErr(w, notFound("page %d not found", no))
		return
	}
	f := l.PageFiles[no]
	writeJSON(w, http.StatusOK, map[string]any{"page": p, "file": f, "hash": hashes[f]})
}

func (a *API) getReferences(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	no, err := pageNo(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	l, _, err := a.snapshot()
	if err != nil {
		writeErr(w, err)
		return
	}
	if _, ok := l.App.Pages[no]; !ok {
		writeErr(w, notFound("page %d not found", no))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"references": pageRefs(l, no)})
}

func (a *API) putPage(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	no, err := pageNo(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var req struct {
		Page     meta.Page `json:"page"`
		BaseHash string    `json:"base_hash"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Page.No <= 0 {
		writeErr(w, badRequest("page.no must be a positive number"))
		return
	}
	var file, hash string
	err = a.mutate(r.Context(), func(l *yamlio.Loaded) ([]appdir.FileChange, *meta.App, error) {
		old, ok := l.App.Pages[no]
		if !ok {
			return nil, nil, notFound("page %d not found", no)
		}
		oldFile := l.PageFiles[no]
		if err := a.checkBase(oldFile, req.BaseHash); err != nil {
			return nil, nil, err
		}
		np := &req.Page
		if np.No != no {
			if _, taken := l.App.Pages[np.No]; taken {
				return nil, nil, invalid(fmt.Errorf("page %d already exists", np.No))
			}
			delete(l.App.Pages, no)
		}
		l.App.Pages[np.No] = np
		if err := settle(l.App); err != nil {
			return nil, nil, err
		}
		file = oldFile
		if np.No != no || np.Alias != old.Alias {
			file = yamlio.PageFileName(np)
			if strings.EqualFold(file, oldFile) {
				// Same file on a case-insensitive file system: keep the
				// existing name, never write and then delete it.
				file = oldFile
			}
		}
		if file != oldFile {
			for other, f := range l.PageFiles {
				if other != no && strings.EqualFold(f, file) {
					return nil, nil, invalid(fmt.Errorf("file %s already holds page %d", f, other))
				}
			}
		}
		data, err := yamlio.EncodePage(l.App.Pages[np.No])
		if err != nil {
			return nil, nil, err
		}
		hash = sum(data)
		changes := []appdir.FileChange{{Path: file, Data: data}}
		if file != oldFile {
			changes = append(changes, appdir.FileChange{Path: oldFile})
		}
		return changes, l.App, nil
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"file": file, "hash": hash})
}

func (a *API) deletePage(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	no, err := pageNo(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	base := r.URL.Query().Get("base_hash")
	confirmed := r.URL.Query().Get("confirm") == "1"
	err = a.mutate(r.Context(), func(l *yamlio.Loaded) ([]appdir.FileChange, *meta.App, error) {
		if _, ok := l.App.Pages[no]; !ok {
			return nil, nil, notFound("page %d not found", no)
		}
		file := l.PageFiles[no]
		if err := a.checkBase(file, base); err != nil {
			return nil, nil, err
		}
		if refs := pageRefs(l, no); len(refs) > 0 && !confirmed {
			return nil, nil, &apiError{status: http.StatusConflict,
				msg: fmt.Sprintf("page %d is referenced from %d places", no, len(refs)), extra: map[string]any{"references": refs}}
		}
		delete(l.App.Pages, no)
		if err := settle(l.App); err != nil {
			return nil, nil, err
		}
		return []appdir.FileChange{{Path: file}}, l.App, nil
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// saveApp replaces part of app.yaml (edit) and writes it back.
func (a *API) saveApp(w http.ResponseWriter, r *http.Request, base string, edit func(app *meta.App) error) {
	var hash string
	err := a.mutate(r.Context(), func(l *yamlio.Loaded) ([]appdir.FileChange, *meta.App, error) {
		if err := a.checkBase("app.yaml", base); err != nil {
			return nil, nil, err
		}
		if err := edit(l.App); err != nil {
			return nil, nil, err
		}
		if err := settle(l.App); err != nil {
			return nil, nil, err
		}
		data, err := yamlio.EncodeApp(l.App)
		if err != nil {
			return nil, nil, err
		}
		hash = sum(data)
		return []appdir.FileChange{{Path: "app.yaml", Data: data}}, l.App, nil
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"hash": hash})
}

func (a *API) putLOVs(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	var req struct {
		LOVs     map[string]meta.LOV `json:"lovs"`
		BaseHash string              `json:"base_hash"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	a.saveApp(w, r, req.BaseHash, func(app *meta.App) error {
		app.LOVs = make(map[string]*meta.LOV, len(req.LOVs))
		for name, lov := range req.LOVs {
			if name == "" {
				return invalid(errors.New("LOV name must not be empty"))
			}
			lov := lov
			app.LOVs[name] = &lov
		}
		return nil
	})
}

func (a *API) putNav(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	var req struct {
		Nav      []meta.NavEntry `json:"nav"`
		BaseHash string          `json:"base_hash"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	a.saveApp(w, r, req.BaseHash, func(app *meta.App) error {
		app.Nav = req.Nav
		return nil
	})
}

// rawPath checks a raw-file path: exactly app.yaml or pages/<name>.yaml with
// a plain file name. It does not touch the disk.
func rawPath(p string) error {
	if p == "app.yaml" {
		return nil
	}
	name, ok := strings.CutPrefix(p, "pages/")
	stem, isYAML := strings.CutSuffix(name, ".yaml")
	if !ok || !isYAML || stem == "" || strings.ContainsAny(name, "/\\:") || strings.Contains(name, "..") ||
		strings.IndexFunc(name, func(r rune) bool { return r < ' ' || r == 0x7f }) >= 0 || path.Base(name) != name {
		return badRequest("invalid path %q: want app.yaml or pages/<name>.yaml", p)
	}
	return nil
}

func (a *API) getFile(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	p := r.URL.Query().Get("path")
	if err := rawPath(p); err != nil {
		writeErr(w, err)
		return
	}
	b, err := os.ReadFile(filepath.Join(a.dir.Path, filepath.FromSlash(p)))
	if errors.Is(err, os.ErrNotExist) {
		writeErr(w, notFound("%s not found", p))
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": p, "content": string(b), "hash": sum(b)})
}

func (a *API) putFile(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	var req struct {
		Path     string `json:"path"`
		Content  string `json:"content"`
		BaseHash string `json:"base_hash"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if err := rawPath(req.Path); err != nil {
		writeErr(w, err)
		return
	}
	data := []byte(req.Content)
	err := a.mutate(r.Context(), func(l *yamlio.Loaded) ([]appdir.FileChange, *meta.App, error) {
		// Before the base check: on a case-insensitive file system a
		// case variant would hash (and later overwrite) another file.
		for _, f := range l.PageFiles {
			if f != req.Path && strings.EqualFold(f, req.Path) {
				return nil, nil, badRequest("%s: differs only in case from existing %s", req.Path, f)
			}
		}
		if err := a.checkBase(req.Path, req.BaseHash); err != nil {
			return nil, nil, err
		}
		app, err := withRawFile(l, req.Path, data)
		if err != nil {
			return nil, nil, err
		}
		return []appdir.FileChange{{Path: req.Path, Data: data}}, app, nil
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"hash": sum(data)})
}

// withRawFile returns l.App as it will be once rel holds data, or a 422 if
// data does not parse, uses unknown fields or does not fit the app.
func withRawFile(l *yamlio.Loaded, rel string, data []byte) (*meta.App, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if rel == "app.yaml" {
		app := &meta.App{}
		if err := dec.Decode(app); err != nil {
			return nil, invalid(fmt.Errorf("%s: %w", rel, err))
		}
		if app.ID != l.App.ID {
			return nil, invalid(errors.New("app id cannot be changed in the builder"))
		}
		app.Pages = l.App.Pages
		return app, settle(app)
	}
	p := &meta.Page{}
	if err := dec.Decode(p); err != nil {
		return nil, invalid(fmt.Errorf("%s: %w", rel, err))
	}
	if p.No <= 0 {
		return nil, invalid(fmt.Errorf("%s: page number (no) is required", rel))
	}
	if other, ok := l.PageFiles[p.No]; ok && other != rel {
		return nil, invalid(fmt.Errorf("%s: page %d is already in %s", rel, p.No, other))
	}
	for no, f := range l.PageFiles {
		if f == rel && no != p.No {
			delete(l.App.Pages, no) // the file now holds another page number
		}
	}
	l.App.Pages[p.No] = p
	return l.App, settle(l.App)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
