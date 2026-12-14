package builder

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"apx/internal/appdir"
	"apx/internal/auth"
	"apx/internal/meta"
	"apx/internal/staticfile"
)

// staticRef is one place in the app that mentions a static file. Kind is
// "list" for a css_files/js_files entry (blocks deleting the file) and "text"
// for a #APP_FILES#/#WORKSPACE_FILES# token inside CSS, JS, HTML or settings.
type staticRef struct {
	Where string `json:"where"`
	Kind  string `json:"kind"`
}

// staticScope is the app or workspace file set the builder edits.
type staticScope struct {
	token string
	// read lists the scope's files from disk.
	read func() ([]staticfile.File, error)
	// update applies changes.
	update func(r *http.Request, changes []appdir.FileChange) error
	// base is the versioned base URL for the given file metas.
	base func(metas []staticfile.Meta) string
}

// scope resolves the {scope} segment; the second result is false (and a
// response was written) for an unknown scope or an unconfigured workspace.
func (a *API) scope(w http.ResponseWriter, name string) (*staticScope, bool) {
	switch name {
	case "app":
		return &staticScope{
			token: staticfile.AppToken,
			read: func() ([]staticfile.File, error) {
				return staticfile.ReadDir(os.DirFS(a.dir.Path), "static")
			},
			update: func(r *http.Request, c []appdir.FileChange) error { return a.dir.UpdateStatic(r.Context(), c) },
			base: func(m []staticfile.Meta) string {
				id, err := a.appID()
				if err != nil {
					return ""
				}
				return staticfile.AppBase(a.dir.Workspace, id, staticfile.Version(m))
			},
		}, true
	case "workspace":
		if a.files == nil {
			writeErr(w, &apiError{status: http.StatusConflict, msg: "workspace files are not configured (start apx dev with --workspace-files)"})
			return nil, false
		}
		return &staticScope{
			token: staticfile.WorkspaceToken,
			read: func() ([]staticfile.File, error) {
				return staticfile.ReadDir(os.DirFS(a.files.Path), ".")
			},
			update: func(r *http.Request, c []appdir.FileChange) error { return a.files.Update(r.Context(), c) },
			base: func(m []staticfile.Meta) string {
				return staticfile.WorkspaceBase(a.dir.Workspace, staticfile.Version(m))
			},
		}, true
	}
	writeErr(w, badRequest("scope must be app or workspace, got %q", name))
	return nil, false
}

func (a *API) appID() (int, error) {
	l, _, err := a.snapshot()
	if err != nil {
		return 0, err
	}
	return l.App.ID, nil
}

func metasOf(files []staticfile.File) []staticfile.Meta {
	out := make([]staticfile.Meta, len(files))
	for i, f := range files {
		out[i] = f.Meta()
	}
	return out
}

func (a *API) getStatic(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	name := r.URL.Query().Get("scope")
	type fileInfo struct {
		Path   string `json:"path"`
		Mime   string `json:"mime"`
		Size   int64  `json:"size"`
		SHA256 string `json:"sha256"`
	}
	if name == "workspace" && a.files == nil {
		writeJSON(w, http.StatusOK, map[string]any{"configured": false, "base": "", "files": []fileInfo{}})
		return
	}
	sc, ok := a.scope(w, name)
	if !ok {
		return
	}
	files, err := sc.read()
	if err != nil {
		writeErr(w, err)
		return
	}
	metas := metasOf(files)
	list := make([]fileInfo, len(metas))
	for i, m := range metas {
		list[i] = fileInfo{m.Path, m.Mime, m.Size, hex.EncodeToString(m.SHA256[:])}
	}
	writeJSON(w, http.StatusOK, map[string]any{"configured": true, "base": sc.base(metas), "files": list})
}

// staticPath returns the validated {path...} of the request.
func staticPath(r *http.Request) (string, error) {
	p := r.PathValue("path")
	if err := staticfile.CheckPath(p); err != nil {
		return "", badRequest("%v", err)
	}
	return p, nil
}

func (a *API) putStatic(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	sc, ok := a.scope(w, r.PathValue("scope"))
	if !ok {
		return
	}
	p, err := staticPath(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, staticfile.MaxSize+1))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) || len(data) > staticfile.MaxSize {
		writeErr(w, &apiError{status: http.StatusRequestEntityTooLarge, msg: "file is larger than 20 MB"})
		return
	}
	if err != nil {
		writeErr(w, badRequest("read body: %v", err))
		return
	}
	if _, err := staticfile.New(p, data); err != nil {
		writeErr(w, badRequest("%v", err))
		return
	}
	if err := sc.update(r, []appdir.FileChange{{Path: p, Data: data}}); err != nil {
		writeErr(w, classify(err, true))
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *API) deleteStatic(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	scopeName := r.PathValue("scope")
	sc, ok := a.scope(w, scopeName)
	if !ok {
		return
	}
	p, err := staticPath(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	files, err := sc.read()
	if err != nil {
		writeErr(w, err)
		return
	}
	found := false
	for _, f := range files {
		found = found || f.Path == p
	}
	if !found {
		writeErr(w, notFound("static file %s not found", p))
		return
	}
	refs, err := a.staticRefs(sc.token, p)
	if err != nil {
		writeErr(w, err)
		return
	}
	var lists []staticRef
	for _, ref := range refs {
		if ref.Kind == "list" {
			lists = append(lists, ref)
		}
	}
	if len(lists) > 0 {
		writeErr(w, &apiError{status: http.StatusConflict,
			msg:   fmt.Sprintf("%s is listed in %d css_files/js_files lists", p, len(lists)),
			extra: map[string]any{"references": lists}})
		return
	}
	if err := sc.update(r, []appdir.FileChange{{Path: p}}); err != nil {
		writeErr(w, classify(err, true))
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *API) getStaticReferences(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	sc, ok := a.scope(w, r.PathValue("scope"))
	if !ok {
		return
	}
	p := r.URL.Query().Get("path")
	if err := staticfile.CheckPath(p); err != nil {
		writeErr(w, badRequest("%v", err))
		return
	}
	refs, err := a.staticRefs(sc.token, p)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"references": refs})
}

// staticRefs finds every mention of token+path in the app.
func (a *API) staticRefs(token, p string) ([]staticRef, error) {
	l, _, err := a.snapshot()
	if err != nil {
		return nil, err
	}
	return StaticReferences(l.App, token, p), nil
}

// StaticReferences lists where app mentions token+path (case-insensitive,
// token and path both): list entries (kind "list") and text (kind "text").
func StaticReferences(app *meta.App, token, p string) []staticRef {
	needle := strings.ToLower(token + p)
	refs := []staticRef{}
	text := func(where, s string) {
		if mentionsFile(s, needle) {
			refs = append(refs, staticRef{where, "text"})
		}
	}
	list := func(where string, entries []string) {
		for _, e := range entries {
			if strings.ToLower(e) == needle {
				refs = append(refs, staticRef{where, "list"})
				return
			}
		}
	}
	list("app.yaml css_files", app.CSSFiles)
	list("app.yaml js_files", app.JSFiles)
	text("app.yaml css", app.CSS)
	text("app.yaml js", app.JS)
	if app.Theme.Header.Logo != "" {
		list("app.yaml theme header logo", []string{app.Theme.Header.Logo})
	}
	for _, no := range sortedPageNos(app) {
		pg := app.Pages[no]
		pre := fmt.Sprintf("page %d ", no)
		list(pre+"css_files", pg.CSSFiles)
		list(pre+"js_files", pg.JSFiles)
		text(pre+"css", pg.CSS)
		text(pre+"js", pg.JS)
		text(pre+"js_onload", pg.JSOnload)
		for _, rg := range pg.Regions {
			text(pre+"region "+rg.StaticID+" settings", jsonText(rg.Settings))
			text(pre+"region "+rg.StaticID+" source", rg.Source)
			for _, c := range rg.Columns {
				text(pre+"column "+rg.StaticID+"."+c.Name+" html_expr", c.HTMLExpr)
			}
		}
		for _, da := range pg.DynamicActions {
			for _, act := range da.Actions {
				text(pre+"dynamic action "+da.StaticID+" "+act.Action, jsonText(act.Settings))
			}
		}
	}
	for _, name := range sortedKeys(app.PrintTemplates) {
		text("print template "+name, app.PrintTemplates[name].TemplateHTML)
	}
	return refs
}

func jsonText(v any) string {
	if v == nil {
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// mentionsFile reports whether s contains needle (lower case) not followed by
// another path character, so "a.css" does not match "a.css.map".
func mentionsFile(s, needle string) bool {
	s = strings.ToLower(s)
	for off := 0; ; {
		i := strings.Index(s[off:], needle)
		if i < 0 {
			return false
		}
		end := off + i + len(needle)
		if end >= len(s) {
			return true
		}
		c := s[end]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return true
		}
		// "a.css." at the end of a sentence still counts: a trailing dot
		// followed by a non-path char.
		if c == '.' && (end+1 >= len(s) || !validPathByte(s[end+1])) {
			return true
		}
		off += i + 1
	}
}

func validPathByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
}

func (a *API) putAssets(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	var req struct {
		CSSFiles []string `json:"css_files"`
		JSFiles  []string `json:"js_files"`
		CSS      string   `json:"css"`
		JS       string   `json:"js"`
		BaseHash string   `json:"base_hash"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	a.saveApp(w, r, req.BaseHash, func(app *meta.App) error {
		app.CSSFiles, app.JSFiles, app.CSS, app.JS = req.CSSFiles, req.JSFiles, req.CSS, req.JS
		return nil
	})
}
