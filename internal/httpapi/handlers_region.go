package httpapi

import (
	"net/http"

	"apx/internal/auth"
	"apx/internal/runtime"
)

// pageParams reads the {app} and {page} path values.
func pageParams(r *http.Request) (app, page int, err error) {
	if app, err = appID(r); err != nil {
		return 0, 0, err
	}
	page, err = pathInt(r, "page")
	return app, page, err
}

func (s *server) handleRegionData(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	app, page, err := pageParams(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	var req runtime.RegionDataRequest
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	d, err := s.Engine.RegionData(r.Context(), sess, app, page, r.PathValue("region"), req)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}
