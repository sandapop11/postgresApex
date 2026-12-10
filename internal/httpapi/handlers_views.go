package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"apx/internal/auth"
	"apx/internal/runtime"
)

const maxViewConfig = 64 << 10

type viewRef struct {
	user      int64
	app, page int
	region    string
}

// viewScope checks the region is visible to the user and returns the key.
func (s *server) viewScope(w http.ResponseWriter, r *http.Request, sess *auth.Session) (viewRef, bool) {
	app, page, err := pageParams(r)
	if err != nil {
		s.fail(w, err)
		return viewRef{}, false
	}
	region := r.PathValue("region")
	if err := s.Engine.RegionAccessible(r.Context(), sess, app, page, region); err != nil {
		s.fail(w, err)
		return viewRef{}, false
	}
	return viewRef{sess.UserID, app, page, region}, true
}

func (s *server) handleViewsList(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	v, ok := s.viewScope(w, r, sess)
	if !ok {
		return
	}
	rows, err := s.Engine.Pool.Query(r.Context(), `select name, config from apx.saved_view
		where user_id = $1 and app_id = $2 and page_no = $3 and region_static_id = $4 order by name`,
		v.user, v.app, v.page, v.region)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var name string
		var cfg json.RawMessage
		if err := rows.Scan(&name, &cfg); err != nil {
			s.fail(w, err)
			return
		}
		out = append(out, map[string]any{"name": name, "config": cfg})
	}
	if err := rows.Err(); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) viewName(r *http.Request) (string, error) {
	name := strings.TrimSpace(r.PathValue("name"))
	if n := utf8.RuneCountInString(name); n < 1 || n > 100 {
		return "", errors.Join(runtime.ErrBadRequest, errors.New("view name must be 1-100 characters"))
	}
	return name, nil
}

func (s *server) handleViewPut(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	v, ok := s.viewScope(w, r, sess)
	if !ok {
		return
	}
	name, err := s.viewName(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxViewConfig+1))
	if err != nil || len(body) > maxViewConfig {
		s.fail(w, errors.Join(runtime.ErrBadRequest, errors.New("view config too large or unreadable")))
		return
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil || obj == nil || bytes.Contains(body, []byte(`\u0000`)) {
		s.fail(w, errors.Join(runtime.ErrBadRequest, errors.New("view config must be a JSON object")))
		return
	}
	_, err = s.Engine.Pool.Exec(r.Context(), `insert into apx.saved_view(user_id, app_id, page_no, region_static_id, name, config)
		values ($1, $2, $3, $4, $5, $6)
		on conflict (user_id, app_id, page_no, region_static_id, name) do update set config = excluded.config`,
		v.user, v.app, v.page, v.region, name, body)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "config": json.RawMessage(body)})
}

func (s *server) handleViewDelete(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	v, ok := s.viewScope(w, r, sess)
	if !ok {
		return
	}
	name, err := s.viewName(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	tag, err := s.Engine.Pool.Exec(r.Context(), `delete from apx.saved_view
		where user_id = $1 and app_id = $2 and page_no = $3 and region_static_id = $4 and name = $5`,
		v.user, v.app, v.page, v.region, name)
	if err != nil {
		s.fail(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "not found", "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
