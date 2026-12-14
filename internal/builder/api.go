// Package builder is the server side of the visual page builder: it bootstraps
// the reserved "builder" workspace and serves the builder API that edits an app
// directory. It must not import httpapi (httpapi imports it).
package builder

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"apx/internal/appdir"
	"apx/internal/auth"
	builderapp "apx/internal/builder/app"
	"apx/internal/workspace"
	"apx/internal/wstx"
	"apx/internal/yamlio"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PermissionKey is the permission every builder page and route requires.
const PermissionKey = "Builder"

// API serves the builder routes for one app directory.
type API struct {
	dir     *appdir.Dir
	files   *appdir.FilesDir // nil when workspace files are not configured
	gateway *pgxpool.Pool
	ws      *wstx.Pools
}

// New returns the builder API editing dir.
func New(dir *appdir.Dir, files *appdir.FilesDir, gateway *pgxpool.Pool, ws *wstx.Pools) *API {
	return &API{dir: dir, files: files, gateway: gateway, ws: ws}
}

// Mount registers every builder route as "<METHOD> /api/w/{ws}/builder/<path>".
func (a *API) Mount(mux *http.ServeMux, guard func(h func(http.ResponseWriter, *http.Request, *auth.Session)) http.HandlerFunc) {
	const base = "/api/w/{ws}/builder/"
	for pattern, h := range map[string]func(http.ResponseWriter, *http.Request, *auth.Session){
		"GET ping":                        a.ping,
		"GET app":                         a.getApp,
		"GET page/{no}":                   a.getPage,
		"POST page":                       a.postPage,
		"PUT page/{no}":                   a.putPage,
		"DELETE page/{no}":                a.deletePage,
		"GET page/{no}/references":        a.getReferences,
		"PUT app/lovs":                    a.putLOVs,
		"PUT app/nav":                     a.putNav,
		"PUT app/assets":                  a.putAssets,
		"PUT app/theme":                   a.putTheme,
		"GET static":                      a.getStatic,
		"PUT static/{scope}/{path...}":    a.putStatic,
		"DELETE static/{scope}/{path...}": a.deleteStatic,
		"GET static-references/{scope}":   a.getStaticReferences,
		"GET file":                        a.getFile,
		"PUT file":                        a.putFile,
		"GET schema/tables":               a.getTables,
		"GET schema/columns":              a.getColumns,
		"POST sql/validate":               a.postValidate,
	} {
		method, path, _ := strings.Cut(pattern, " ")
		mux.HandleFunc(method+" "+base+path, guard(h))
	}
}

func (a *API) ping(w http.ResponseWriter, _ *http.Request, _ *auth.Session) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Bootstrap creates the reserved workspace "builder" if it is missing and
// (re)imports the embedded builder app into it, so app updates ship with the
// binary. It is idempotent. admin must be a superuser pool.
func Bootstrap(ctx context.Context, admin *pgxpool.Pool, secret string) error {
	var exists bool
	if err := admin.QueryRow(ctx,
		"select exists(select 1 from apx.workspace where name = $1)", yamlio.BuilderWorkspace).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		if _, err := workspace.Create(ctx, admin, yamlio.BuilderWorkspace, secret); err != nil {
			return fmt.Errorf("create builder workspace: %w", err)
		}
	}
	l, err := yamlio.ReadFS(builderapp.FS)
	if err != nil {
		return fmt.Errorf("builder app: %w", err)
	}
	if err := yamlio.ImportApp(ctx, admin, yamlio.BuilderWorkspace, l.App); err != nil {
		return fmt.Errorf("import builder app: %w", err)
	}
	return nil
}
