package builder

import (
	"errors"
	"net/http"
	"strings"

	"apx/internal/auth"
	"apx/internal/meta"
)

// putTheme saves the app's name and theme (app.yaml "name" and "theme").
func (a *API) putTheme(w http.ResponseWriter, r *http.Request, _ *auth.Session) {
	var req struct {
		Name     string     `json:"name"`
		Theme    meta.Theme `json:"theme"`
		BaseHash string     `json:"base_hash"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	a.saveApp(w, r, req.BaseHash, func(app *meta.App) error {
		name := strings.TrimSpace(req.Name)
		if name == "" {
			return invalid(errors.New("application name is required"))
		}
		app.Name, app.Theme = name, req.Theme
		return nil
	})
}
