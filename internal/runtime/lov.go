package runtime

import (
	"context"
	"fmt"
	"strings"

	"apx/internal/auth"
	"apx/internal/meta"
	"apx/internal/sqlbind"

	"github.com/jackc/pgx/v5"
)

const (
	defaultLOVLimit = 50
	maxLOVLimit     = 500
)

type LOVRequest struct {
	Items  map[string]string `json:"items"`
	Search string            `json:"search"`
	Offset int               `json:"offset"`
	Limit  int               `json:"limit"`
}

type LOVResult struct {
	Rows []meta.LOVRow `json:"rows"`
	More bool          `json:"more"`
}

// LOV returns the list of values of a page item the user may use. SQL LOVs
// return (display, return) as their first two columns; submitted items that
// pass the accept rule (e.g. a parent select) are available as binds.
func (e *Engine) LOV(ctx context.Context, s *auth.Session, appID, pageNo int, itemName string, req LOVRequest) (*LOVResult, error) {
	p, err := e.open(ctx, s, appID, pageNo)
	if err != nil {
		return nil, err
	}
	it := p.items[strings.ToUpper(itemName)]
	if it == nil || it.LOVName == "" {
		return nil, fmt.Errorf("item %q: %w", itemName, meta.ErrNotFound)
	}
	lov := p.app.LOVs[it.LOVName]
	if lov == nil {
		return nil, fmt.Errorf("lov %q: %w", it.LOVName, meta.ErrNotFound)
	}
	p.applyItems()
	limit := req.Limit
	if limit <= 0 {
		limit = defaultLOVLimit
	}
	limit = min(limit, maxLOVLimit)
	offset := max(req.Offset, 0)
	out := &LOVResult{Rows: []meta.LOVRow{}}

	if lov.Type == "static" {
		search := strings.ToLower(req.Search)
		var match []meta.LOVRow
		for _, r := range lov.StaticValues {
			if strings.Contains(strings.ToLower(r.Display), search) {
				match = append(match, r)
			}
		}
		if offset < len(match) {
			match = match[offset:]
			if len(match) > limit {
				match, out.More = match[:limit], true
			}
			out.Rows = append(out.Rows, match...)
		}
		return out, nil
	}

	err = p.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := p.accept(ctx, tx, req.Items, true); err != nil {
			return err
		}
		inner, names, err := sqlbind.Prepare(ctx, tx, p.s.Schema, lov.SQL)
		if err != nil {
			return fmt.Errorf("lov %s: %w", lov.Name, err)
		}
		sd, err := tx.Conn().PgConn().Prepare(ctx, "", inner, nil)
		if err != nil {
			return fmt.Errorf("lov %s: %w", lov.Name, err)
		}
		if len(sd.Fields) < 2 {
			return fmt.Errorf("lov %s: needs (display, return) columns", lov.Name)
		}
		d := "q." + pgx.Identifier{sd.Fields[0].Name}.Sanitize()
		ret := "q." + pgx.Identifier{sd.Fields[1].Name}.Sanitize()
		args := sqlbind.Args(names, p.resolve)
		args = append(args, req.Search)
		k := fmt.Sprintf("$%d", len(args))
		// Ordered by (display, return): paging needs a deterministic order, and
		// an ORDER BY inside the LOV SQL is not guaranteed to survive wrapping.
		sql := fmt.Sprintf("select %s::text, %s::text from (%s\n) q where %s::text = '' or %s::text ilike '%%' || %s::text || '%%' order by 1, 2 limit %d offset %d",
			d, ret, inner, k, d, k, limit+1, offset)
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return fmt.Errorf("lov %s: %w", lov.Name, err)
		}
		defer rows.Close()
		for rows.Next() {
			var disp, rv *string
			if err := rows.Scan(&disp, &rv); err != nil {
				return err
			}
			out.Rows = append(out.Rows, meta.LOVRow{Display: deref(disp), Return: deref(rv)})
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if len(out.Rows) > limit {
		out.Rows, out.More = out.Rows[:limit], true
	}
	return out, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
