package httpapi

import (
	"net/http"

	"apx/internal/auth"
	"apx/internal/print"
)

// handlePrint renders a print template as HTML; query parameters are the
// template's bind values (?P_ID=5).
func (s *server) handlePrint(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	app, err := appID(r)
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
	// Unknown app -> 404 before looking up static scopes.
	if _, err := s.Cache.App(r.Context(), sess.Workspace, app); err != nil {
		s.fail(w, err)
		return
	}
	bases, err := s.bases(r.Context(), sess.Workspace, app)
	if err != nil {
		s.fail(w, err)
		return
	}
	out, err := print.Render(r.Context(), s.Engine, sess, app, r.PathValue("name"), params, bases)
	if err != nil {
		s.fail(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(out)
}
