package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"apx/internal/auth"
	"apx/internal/runtime"
	"apx/internal/staticfile"
)

func pathInt(r *http.Request, name string) (int, error) {
	n, err := strconv.Atoi(r.PathValue(name))
	if err != nil {
		return 0, errors.Join(runtime.ErrBadRequest, err)
	}
	return n, nil
}

// handlePage renders a page; query parameters set page items (?P3_ID=5)
// and ?clear=1 clears the page's session state first.
func (s *server) handlePage(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	app, page, err := pageParams(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	params := map[string]string{}
	for k, v := range r.URL.Query() {
		if len(v) > 0 {
			params[k] = v[0]
		}
	}
	p, err := s.Engine.RenderPage(r.Context(), sess, app, page, params)
	if err != nil {
		s.fail(w, err)
		return
	}
	b, err := s.bases(r.Context(), sess.Workspace, app)
	if err != nil {
		s.fail(w, err)
		return
	}
	p.CSSFiles, p.JSFiles = b.URLs(p.CSSFiles), b.URLs(p.JSFiles)
	p.CSS, p.JS, p.JSOnload = b.Resolve(p.CSS), b.Resolve(p.JS), b.Resolve(p.JSOnload)
	p.Files = runtime.FileBases{App: b.App, Workspace: b.Workspace}
	writeJSON(w, http.StatusOK, p)
}

// bases are the static-file base URLs for an app; with no static server
// (tests) they are empty.
func (s *server) bases(ctx context.Context, workspace string, appID int) (staticfile.Bases, error) {
	if s.Static == nil {
		return staticfile.Bases{}, nil
	}
	return s.Static.Bases(ctx, workspace, appID)
}
