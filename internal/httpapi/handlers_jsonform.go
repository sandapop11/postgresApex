package httpapi

import (
	"encoding/json"
	"net/http"

	"apx/internal/auth"
)

// handleJSONFormSchema returns {schema, ui_schema} of a json_form region.
func (s *server) handleJSONFormSchema(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	app, page, err := pageParams(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	var req struct {
		Items map[string]string `json:"items"`
	}
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	sc, ui, err := s.Engine.JSONFormSchema(r.Context(), sess, app, page, r.PathValue("region"), req.Items)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Schema   json.RawMessage `json:"schema"`
		UISchema json.RawMessage `json:"ui_schema"`
	}{sc, ui})
}
