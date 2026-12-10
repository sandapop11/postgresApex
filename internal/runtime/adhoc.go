package runtime

import (
	"context"
	"fmt"
	"strings"

	"apx/internal/auth"
	"apx/internal/meta"

	"github.com/jackc/pgx/v5"
)

// builtinItems cannot be supplied as caller params.
var builtinItems = map[string]bool{"APP_USER": true, "APP_ID": true, "APP_PAGE_ID": true, "APP_SESSION": true}

// QueryRows runs workspace SQL for an app outside any page (e.g. print
// data): :ITEM binds resolve from built-ins and session app items (params
// naming those are rejected with ErrBadRequest), then params, then session
// state. At most limit rows are read; the rest are never fetched. Values are
// typed like region data (numbers, bools).
func (e *Engine) QueryRows(ctx context.Context, s *auth.Session, appID int, src string, params map[string]string, limit int) ([]map[string]any, error) {
	app, err := e.Cache.App(ctx, s.Workspace, appID)
	if err != nil {
		return nil, err
	}
	if !auth.Allowed(s.Permissions, app.AuthKey) {
		return nil, ErrForbidden
	}
	state, err := loadState(ctx, e.Pool, s.IDHash, appID)
	if err != nil {
		return nil, err
	}
	p := &pageCtx{e: e, s: s, app: app, page: &meta.Page{},
		items: map[string]*meta.Item{}, vals: map[string]string{}, state: state, submitted: map[string]bool{}}
	for k, v := range params {
		n := strings.ToUpper(k)
		if _, isApp := s.AppItems[n]; isApp || builtinItems[n] {
			return nil, fmt.Errorf("%w: parameter %q is reserved", ErrBadRequest, k)
		}
		p.vals[n] = v
	}
	var out []map[string]any
	err = p.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := p.query(ctx, tx, src)
		if err != nil {
			return err
		}
		defer rows.Close()
		fds := rows.FieldDescriptions()
		for len(out) < limit && rows.Next() {
			raw := rows.RawValues()
			row := make(map[string]any, len(fds))
			for i, fd := range fds {
				row[fd.Name] = jsonValue(raw[i], fd.DataTypeOID)
			}
			out = append(out, row)
		}
		rows.Close()
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("query: %w", err)
	}
	return out, nil
}
