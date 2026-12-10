package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"apx/internal/auth"
	"apx/internal/runtime"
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
	app, err := appID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	page, err := pathInt(r, "page")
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
	writeJSON(w, http.StatusOK, p)
}
