package httpapi

import (
	"net/http"

	"apx/internal/auth"
	"apx/internal/runtime"
)

func (s *server) handleSubmit(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	app, page, err := pageParams(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	var req runtime.SubmitRequest
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	res, err := s.Engine.Submit(r.Context(), sess, app, page, req)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) handleProcess(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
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
	res, err := s.Engine.RunAjax(r.Context(), sess, app, page, r.PathValue("process"), req.Items)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) handleLOV(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	app, page, err := pageParams(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	var req runtime.LOVRequest
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	res, err := s.Engine.LOV(r.Context(), sess, app, page, r.PathValue("item"), req)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
