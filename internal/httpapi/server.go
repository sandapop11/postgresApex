// Package httpapi exposes the runtime over JSON HTTP.
package httpapi

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strconv"

	"apx/internal/auth"
	"apx/internal/builder"
	"apx/internal/files"
	"apx/internal/meta"
	"apx/internal/runtime"
	"apx/internal/staticfile"
	"apx/internal/yamlio"
)

const cookieName = "apx_session"

// Deps are the services the HTTP layer uses.
type Deps struct {
	Auth   *auth.Service
	Cache  *meta.Cache
	Engine *runtime.Engine
	Files  *files.Store
	Web    fs.FS // embedded SPA (web/dist); nil serves API only
	Dev    bool
	// Static serves developer static files publicly (no session); nil disables.
	Static *staticfile.Server
	// DevEvents, with Dev, serves GET /api/dev/events (hot reload, `apx dev`).
	DevEvents *DevEvents
	// Builder, with Dev, mounts the builder API (`apx dev` only).
	Builder *builder.API
}

type server struct {
	Deps
	mux *http.ServeMux
}

// New returns the API handler.
func New(d Deps) http.Handler {
	s := &server{Deps: d, mux: http.NewServeMux()}
	s.routes()
	return s.csrf(s.mux)
}

func (s *server) routes() {
	s.mux.HandleFunc("POST /api/w/{ws}/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/w/{ws}/logout", s.handleLogout)
	s.mux.HandleFunc("GET /api/w/{ws}/me", jsonGET(s.withSession(s.handleMe)))
	s.mux.HandleFunc("GET /api/w/{ws}/app/{app}/nav", jsonGET(s.withSession(s.handleNav)))
	s.mux.HandleFunc("GET /api/w/{ws}/app/{app}/assets", jsonGET(s.withSession(s.handleAppAssets)))
	s.mux.HandleFunc("GET /api/w/{ws}/app/{app}/theme", jsonGET(s.withSession(s.handleAppTheme)))
	s.mux.HandleFunc("GET /api/w/{ws}/app/{app}/page/{page}", jsonGET(s.withSession(s.handlePage)))
	s.mux.HandleFunc("POST /api/w/{ws}/app/{app}/page/{page}/region/{region}/data", s.withSession(s.handleRegionData))
	s.mux.HandleFunc("POST /api/w/{ws}/app/{app}/page/{page}/region/{region}/schema", s.withSession(s.handleJSONFormSchema))
	s.mux.HandleFunc("GET /api/w/{ws}/app/{app}/page/{page}/region/{region}/views", jsonGET(s.withSession(s.handleViewsList)))
	s.mux.HandleFunc("PUT /api/w/{ws}/app/{app}/page/{page}/region/{region}/views/{name}", s.withSession(s.handleViewPut))
	s.mux.HandleFunc("DELETE /api/w/{ws}/app/{app}/page/{page}/region/{region}/views/{name}", s.withSession(s.handleViewDelete))
	s.mux.HandleFunc("POST /api/w/{ws}/app/{app}/page/{page}/submit", s.withSession(s.handleSubmit))
	s.mux.HandleFunc("POST /api/w/{ws}/app/{app}/page/{page}/process/{process}", s.withSession(s.handleProcess))
	s.mux.HandleFunc("POST /api/w/{ws}/app/{app}/page/{page}/lov/{item}", s.withSession(s.handleLOV))
	s.mux.HandleFunc("POST /api/w/{ws}/files", s.withSession(s.handleFileUpload))
	// File download and print are browser navigations (<img src>, window.open):
	// no custom header possible, so they stay exempt from the CSRF header.
	s.mux.HandleFunc("GET /api/w/{ws}/files/{id}", s.withSession(s.handleFileDownload))
	s.mux.HandleFunc("GET /api/w/{ws}/app/{app}/print/{name}", s.withSession(s.handlePrint))
	if s.Static != nil {
		s.mux.HandleFunc("GET /static/w/{ws}/app/{app}/{ver}/{path...}", s.Static.ServeApp)
		s.mux.HandleFunc("GET /static/w/{ws}/files/{ver}/{path...}", s.Static.ServeWorkspace)
	}
	if s.Dev && s.Builder != nil {
		s.Builder.Mount(s.mux, s.builderGuard)
	}
	if s.devEvents() {
		s.mux.HandleFunc("GET /api/dev/events", s.handleDevEvents)
	}
	if s.Web != nil {
		s.mux.Handle("GET /", spaHandler(s.Web))
	}
}

// devEvents reports whether the dev event stream is served.
func (s *server) devEvents() bool { return s.Dev && s.DevEvents != nil }

// csrf requires X-APX-Request: 1 on every state-changing request. Browsers
// cannot add custom headers to cross-site form posts without CORS approval.
func (s *server) csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if r.Header.Get("X-APX-Request") != "1" {
				writeError(w, http.StatusForbidden, "missing X-APX-Request header", "")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// jsonGET requires X-APX-Request: 1 on a JSON GET route too: page rendering
// runs load processes and saves session state, so a cross-site GET (<img>,
// <script>, top-level link) must not trigger it.
func jsonGET(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-APX-Request") != "1" {
			writeError(w, http.StatusForbidden, "missing X-APX-Request header", "")
			return
		}
		next(w, r)
	}
}

type sessionHandler func(w http.ResponseWriter, r *http.Request, sess *auth.Session)

// withSession resolves the session cookie and requires it to belong to the
// {ws} in the path.
func (s *server) withSession(h sessionHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "not logged in", "")
			return
		}
		sess, err := s.Auth.Lookup(r.Context(), c.Value)
		if errors.Is(err, auth.ErrNoSession) || (err == nil && sess.Workspace != r.PathValue("ws")) {
			writeError(w, http.StatusUnauthorized, "not logged in", "")
			return
		}
		if err != nil {
			s.fail(w, err)
			return
		}
		h(w, r, sess)
	}
}

// builderGuard lets only builder-workspace users holding the Builder
// permission reach a builder route. It needs the CSRF header on every method.
func (s *server) builderGuard(h func(http.ResponseWriter, *http.Request, *auth.Session)) http.HandlerFunc {
	return jsonGET(s.withSession(func(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
		if sess.Workspace != yamlio.BuilderWorkspace {
			writeError(w, http.StatusUnauthorized, "not logged in", "")
			return
		}
		if !auth.Allowed(sess.Permissions, builder.PermissionKey) {
			writeError(w, http.StatusForbidden, "builder permission required", "")
			return
		}
		h(w, r, sess)
	}))
}

// fail writes err via runtime.UserError.
func (s *server) fail(w http.ResponseWriter, err error) {
	status, msg, ref := runtime.UserError(err, s.Dev)
	writeError(w, status, msg, ref)
}

func writeError(w http.ResponseWriter, status int, msg, ref string) {
	body := map[string]string{"error": msg}
	if ref != "" {
		body["ref"] = ref
	}
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// decode reads a JSON body (max 4 MiB) into v.
func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20))
	if err := dec.Decode(v); err != nil {
		return errors.Join(runtime.ErrBadRequest, err)
	}
	return nil
}

func appID(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("app"))
	if err != nil {
		return 0, errors.Join(runtime.ErrBadRequest, err)
	}
	return id, nil
}
