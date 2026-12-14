// Package print renders HTML print templates from workspace SQL.
package print

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"apx/internal/auth"
	"apx/internal/meta"
	"apx/internal/runtime"
	"apx/internal/staticfile"
)

const (
	bsFirstYear = 2000
	maxRows     = 10000
)

// bsEpoch is AD 1943-04-14 = BS 2000-01-01, the start of bsMonthDays.
var bsEpoch = time.Date(1943, 4, 14, 0, 0, 0, 0, time.UTC)

var pageSizeRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ]{0,29}$`)

// BSDate converts an AD date (string "YYYY-MM-DD[ …]" or time.Time) to a
// Bikram Sambat "YYYY-MM-DD" string. Empty input gives ""; dates outside
// BS 2000–2100 or unparsable values are returned unchanged.
func BSDate(v any) string {
	var d time.Time
	orig := fmt.Sprint(v)
	if t, ok := v.(time.Time); ok {
		orig = t.Format("2006-01-02")
	}
	switch x := v.(type) {
	case nil:
		return ""
	case time.Time:
		d = time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, time.UTC)
	default:
		s := strings.TrimSpace(fmt.Sprint(v))
		if s == "" {
			return ""
		}
		if len(s) < 10 {
			return s
		}
		t, err := time.Parse("2006-01-02", s[:10])
		if err != nil {
			return s
		}
		d = t
	}
	days := int(d.Sub(bsEpoch).Hours() / 24)
	if days < 0 {
		return orig
	}
	for yi := range bsMonthDays {
		for mi, md := range bsMonthDays[yi] {
			if days < md {
				return fmt.Sprintf("%04d-%02d-%02d", bsFirstYear+yi, mi+1, days+1)
			}
			days -= md
		}
	}
	return orig
}

// Lakh formats a number with en-IN digit grouping (12,34,567.50) and two
// decimals. Non-numeric input is returned as text; nil gives "".
func Lakh(v any) string {
	if v == nil {
		return ""
	}
	var s string
	switch x := v.(type) {
	case float64:
		s = strconv.FormatFloat(x, 'f', -1, 64)
	case float32:
		s = strconv.FormatFloat(float64(x), 'f', -1, 32)
	default:
		s = strings.TrimSpace(fmt.Sprint(v))
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || strings.ContainsAny(s, "/") {
		return fmt.Sprint(v)
	}
	str := r.FloatString(2)
	if strings.Trim(str, "-0.") == "" {
		str = "0.00" // a negative value that rounds to zero
	}
	neg := strings.HasPrefix(str, "-")
	str = strings.TrimPrefix(str, "-")
	ip, frac, _ := strings.Cut(str, ".")
	if len(ip) > 3 {
		head, tail := ip[:len(ip)-3], ip[len(ip)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		parts = append([]string{head}, parts...)
		ip = strings.Join(parts, ",") + "," + tail
	}
	out := ip + "." + frac
	if neg {
		out = "-" + out
	}
	return out
}

type data struct {
	Rows   []map[string]any
	Row    map[string]any
	Params map[string]string
	Today  string
}

// Render runs the app's print template: the app's and the template's auth
// keys must allow the session (else runtime.ErrForbidden, as for pages);
// then DataSQL (binds from params and the session) in a workspace
// transaction, then the html/template with
// {Rows, Row, Params, Today} and the funcs lakh, bsdate, image, appFile and wsFile (static-file URLs from
// bases); #APP_FILES# / #WORKSPACE_FILES# tokens in the template are
// replaced by the bases before parsing. The
// result is a complete HTML document that opens the print dialog on load.
func Render(ctx context.Context, e *runtime.Engine, s *auth.Session, appID int, name string, params map[string]string, bases staticfile.Bases) ([]byte, error) {
	app, err := e.Cache.App(ctx, s.Workspace, appID)
	if err != nil {
		return nil, err
	}
	if !auth.Allowed(s.Permissions, app.AuthKey) {
		return nil, runtime.ErrForbidden
	}
	pt := app.PrintTemplates[name]
	if pt == nil {
		return nil, fmt.Errorf("print template %q: %w", name, meta.ErrNotFound)
	}
	if !auth.Allowed(s.Permissions, pt.AuthKey) {
		return nil, runtime.ErrForbidden
	}
	funcs := template.FuncMap{
		"lakh":    Lakh,
		"bsdate":  BSDate,
		"appFile": func(p string) string { return bases.App + p },
		"wsFile":  func(p string) string { return bases.Workspace + p },
		"image": func(id any) string {
			return "/api/w/" + s.Workspace + "/files/" + template.URLQueryEscaper(fmt.Sprint(id))
		},
	}
	// #APP_FILES# / #WORKSPACE_FILES# tokens are plain text before parsing.
	tpl, err := template.New(name).Funcs(funcs).Parse(bases.Resolve(pt.TemplateHTML))
	if err != nil {
		return nil, fmt.Errorf("print template %q: %w", name, err)
	}
	var rows []map[string]any
	if strings.TrimSpace(pt.DataSQL) != "" {
		if rows, err = e.QueryRows(ctx, s, appID, pt.DataSQL, params, maxRows); err != nil {
			return nil, fmt.Errorf("print template %q: %w", name, err)
		}
	}
	d := data{Rows: rows, Row: map[string]any{}, Params: params, Today: time.Now().Format("2006-01-02")}
	if d.Params == nil {
		d.Params = map[string]string{}
	}
	if len(rows) > 0 {
		d.Row = rows[0]
	}
	var body bytes.Buffer
	if err := tpl.Execute(&body, d); err != nil {
		return nil, fmt.Errorf("print template %q: %w", name, err)
	}
	size := "A4"
	if pageSizeRe.MatchString(pt.PageSize) {
		size = pt.PageSize
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "<!DOCTYPE html>\n<html><head><meta charset=\"utf-8\"><title>%s</title>\n<style>@page { size: %s; margin: 10mm; } body { font-family: sans-serif; }</style>\n</head><body>\n",
		template.HTMLEscapeString(name), size)
	out.Write(body.Bytes())
	out.WriteString("\n<script>window.addEventListener('load', function () { window.print(); });</script>\n</body></html>\n")
	return out.Bytes(), nil
}
