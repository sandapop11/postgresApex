package httpapi

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strconv"

	"apx/internal/auth"
	"apx/internal/meta"
	"apx/internal/runtime"
)

func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decode(r, &req); err != nil {
		s.fail(w, err)
		return
	}
	token, sess, err := s.Auth.Login(r.Context(), r.PathValue("ws"), req.Username, req.Password, clientIP(r), r.Header)
	var rejected auth.ErrRejected
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, err.Error(), "")
		return
	case errors.Is(err, auth.ErrTooManyAttempts):
		w.Header().Set("Retry-After", strconv.Itoa(int(s.Auth.Throttle.Window.Seconds())))
		s.fail(w, err)
		return
	case errors.As(err, &rejected):
		writeError(w, http.StatusForbidden, rejected.Error(), "")
		return
	case err != nil:
		s.fail(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: cookiePath(r.PathValue("ws")),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: !s.Dev,
	})
	s.writeMe(w, r, sess)
}

func (s *server) handleLogout(w http.ResponseWriter, r *http.Request) {
	// Every apx_session the browser sent: its workspace cookie and, from before
	// cookies were scoped per workspace, possibly a legacy Path=/ one.
	for _, c := range r.Cookies() {
		if c.Name != cookieName {
			continue
		}
		if err := s.Auth.Logout(r.Context(), c.Value); err != nil {
			s.fail(w, err)
			return
		}
	}
	for _, path := range []string{cookiePath(r.PathValue("ws")), "/"} {
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: path, MaxAge: -1,
			HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: !s.Dev})
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) handleMe(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	s.writeMe(w, r, sess)
}

// writeMe answers login and /me: the user, their permissions, and the
// workspace's apps they may open (id, name, home_page) so the SPA knows
// where to land after login.
func (s *server) writeMe(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	perms := make([]string, 0, len(sess.Permissions))
	for k := range sess.Permissions {
		perms = append(perms, k)
	}
	sort.Strings(perms)
	all, err := s.Cache.Apps(r.Context(), sess.Workspace)
	if err != nil {
		s.fail(w, err)
		return
	}
	apps := make([]meta.AppSummary, 0, len(all))
	for _, a := range all {
		if auth.Allowed(sess.Permissions, a.AuthKey) {
			apps = append(apps, a)
		}
	}
	b := map[string]any{"username": sess.Username, "workspace": sess.Workspace, "permissions": perms, "apps": apps}
	if s.devEvents() {
		b["dev_events"] = true // the SPA subscribes to /api/dev/events
	}
	writeJSON(w, http.StatusOK, b)
}

// NavNode is a navigation entry with its visible children.
type NavNode struct {
	StaticID string     `json:"static_id"`
	Label    string     `json:"label"`
	Icon     string     `json:"icon,omitempty"`
	Target   *meta.Nav  `json:"target,omitempty"`
	Children []*NavNode `json:"children,omitempty"`
}

func (s *server) handleNav(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	id, err := appID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	app, err := s.Cache.App(r.Context(), sess.Workspace, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !auth.Allowed(sess.Permissions, app.AuthKey) {
		s.fail(w, runtime.ErrForbidden)
		return
	}
	writeJSON(w, http.StatusOK, navTree(app.Nav, sess.Permissions))
}

// navTree nests entries under their parents, dropping entries the user may
// not see (and with them their children). Entries arrive sorted by seq.
func navTree(entries []meta.NavEntry, perms map[string]bool) []*NavNode {
	nodes := map[string]*NavNode{}
	for _, e := range entries {
		if auth.Allowed(perms, e.AuthKey) {
			nodes[e.StaticID] = &NavNode{StaticID: e.StaticID, Label: e.Label, Icon: e.Icon, Target: e.Target}
		}
	}
	roots := []*NavNode{}
	for _, e := range entries {
		n := nodes[e.StaticID]
		if n == nil {
			continue
		}
		if e.ParentStaticID == "" {
			roots = append(roots, n)
		} else if p := nodes[e.ParentStaticID]; p != nil {
			p.Children = append(p.Children, n)
		}
	}
	return roots
}

// clientIP is the TCP peer address. X-Forwarded-For is not trusted: a proxy
// deployment must be configured explicitly (not in phase 1).
func clientIP(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, _ := netip.ParseAddr(host)
	return ip.Unmap()
}

// cookiePath scopes the session cookie to one workspace so a browser can
// hold logins for several workspaces (builder and app preview) at once.
func cookiePath(ws string) string { return "/api/w/" + ws + "/" }

// AppAssets is an app's resolved global CSS/JS settings.
type AppAssets struct {
	CSSFiles []string          `json:"css_files"`
	JSFiles  []string          `json:"js_files"`
	CSS      string            `json:"css"`
	JS       string            `json:"js"`
	Files    runtime.FileBases `json:"files"`
}

func (s *server) handleAppAssets(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	id, err := appID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	app, err := s.Cache.App(r.Context(), sess.Workspace, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !auth.Allowed(sess.Permissions, app.AuthKey) {
		s.fail(w, runtime.ErrForbidden)
		return
	}
	b, err := s.bases(r.Context(), sess.Workspace, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, AppAssets{
		CSSFiles: b.URLs(app.CSSFiles), JSFiles: b.URLs(app.JSFiles),
		CSS: b.Resolve(app.CSS), JS: b.Resolve(app.JS),
		Files: runtime.FileBases{App: b.App, Workspace: b.Workspace},
	})
}

// AppTheme is an app's name and look, with the header logo resolved to a URL.
type AppTheme struct {
	Name  string     `json:"name"`
	Theme meta.Theme `json:"theme"`
}

func (s *server) handleAppTheme(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	id, err := appID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	app, err := s.Cache.App(r.Context(), sess.Workspace, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !auth.Allowed(sess.Permissions, app.AuthKey) {
		s.fail(w, runtime.ErrForbidden)
		return
	}
	th := app.Theme
	if th.Header.Logo != "" {
		b, err := s.bases(r.Context(), sess.Workspace, id)
		if err != nil {
			s.fail(w, err)
			return
		}
		th.Header.Logo = b.Resolve(th.Header.Logo)
	}
	writeJSON(w, http.StatusOK, AppTheme{Name: app.Name, Theme: th})
}
