package staticfile

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const (
	AppToken       = "#APP_FILES#"
	WorkspaceToken = "#WORKSPACE_FILES#"
)

// Bases holds the resolved base URLs (with trailing slash) for the two scopes.
type Bases struct{ App, Workspace string }

var (
	appRe = regexp.MustCompile(`(?i)` + regexp.QuoteMeta(AppToken))
	wsRe  = regexp.MustCompile(`(?i)` + regexp.QuoteMeta(WorkspaceToken))
)

// Resolve replaces both tokens (case-insensitively) with their base URLs.
func (b Bases) Resolve(s string) string {
	s = appRe.ReplaceAllLiteralString(s, b.App)
	return wsRe.ReplaceAllLiteralString(s, b.Workspace)
}

// URLs resolves every entry of list.
func (b Bases) URLs(list []string) []string {
	out := make([]string, len(list))
	for i, e := range list {
		out[i] = b.Resolve(e)
	}
	return out
}

// AppBase is the base URL of an application's static files.
func AppBase(ws string, appID int, ver string) string {
	return fmt.Sprintf("/static/w/%s/app/%d/v%s/", url.PathEscape(ws), appID, ver)
}

// WorkspaceBase is the base URL of a workspace's static files.
func WorkspaceBase(ws, ver string) string {
	return fmt.Sprintf("/static/w/%s/files/v%s/", url.PathEscape(ws), ver)
}

// Ref is a parsed css_files / js_files entry.
type Ref struct {
	Scope     string // "app" | "workspace" | "external"
	Path, URL string
}

// ParseRef parses a file-list entry: #APP_FILES#<path>, #WORKSPACE_FILES#<path>
// or an https:// URL.
func ParseRef(entry string) (Ref, error) {
	switch {
	case strings.HasPrefix(entry, AppToken):
		p := entry[len(AppToken):]
		if err := CheckPath(p); err != nil {
			return Ref{}, fmt.Errorf("entry %q: %w", entry, err)
		}
		return Ref{Scope: "app", Path: p}, nil
	case strings.HasPrefix(entry, WorkspaceToken):
		p := entry[len(WorkspaceToken):]
		if err := CheckPath(p); err != nil {
			return Ref{}, fmt.Errorf("entry %q: %w", entry, err)
		}
		return Ref{Scope: "workspace", Path: p}, nil
	case strings.HasPrefix(entry, "https://") && len(entry) > len("https://"):
		return Ref{Scope: "external", URL: entry}, nil
	}
	return Ref{}, fmt.Errorf("entry %q must be %s<path>, %s<path> or an https:// URL", entry, AppToken, WorkspaceToken)
}
