package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"apx/internal/auth"
	"apx/internal/meta"
	"apx/internal/sqlbind"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	defaultPageSize = 25
	maxPageSize     = 1000
)

type RegionDataRequest struct {
	Items   map[string]string `json:"items"`
	Offset  int               `json:"offset"`
	Limit   int               `json:"limit"`
	Sort    []SortSpec        `json:"sort"`
	Filters []Filter          `json:"filters"`
}

type SortSpec struct {
	Column string `json:"column"`
	Desc   bool   `json:"desc"`
}

// Filter narrows region rows. Op: eq|neq|contains|gte|lte|in|is_null|not_null.
type Filter struct {
	Column string   `json:"column"`
	Op     string   `json:"op"`
	Value  string   `json:"value"`
	Values []string `json:"values"`
}

type RegionData struct {
	Columns []ColumnInfo     `json:"columns"`
	Rows    []map[string]any `json:"rows"`
	Total   int64            `json:"total"`
}

type ColumnInfo struct {
	Name     string    `json:"name"`
	Heading  string    `json:"heading"`
	Format   string    `json:"format,omitempty"`
	Hidden   bool      `json:"hidden,omitempty"`
	Link     *meta.Nav `json:"link,omitempty"`
	HTMLExpr string    `json:"html_expr,omitempty"`
	Escape   bool      `json:"escape"`
}

// RegionData returns one page of a data region's rows. The region must be
// visible to the user; sort and filter columns must be among the columns
// the user may see.
func (e *Engine) RegionData(ctx context.Context, s *auth.Session, appID, pageNo int, regionID string, req RegionDataRequest) (*RegionData, error) {
	p, err := e.open(ctx, s, appID, pageNo)
	if err != nil {
		return nil, err
	}
	var region *meta.Region
	for i := range p.page.Regions {
		if p.page.Regions[i].StaticID == regionID {
			region = &p.page.Regions[i]
		}
	}
	if region == nil {
		return nil, fmt.Errorf("region %q: %w", regionID, meta.ErrNotFound)
	}
	p.applyItems()

	limit := req.Limit
	if limit <= 0 {
		limit = defaultPageSize
		if n, ok := region.Settings["page_size"].(float64); ok && n > 0 {
			limit = int(n)
		} else if n, ok := region.Settings["page_size"].(int); ok && n > 0 {
			limit = n
		}
	}
	limit = min(limit, maxPageSize)
	offset := max(req.Offset, 0)

	var out *RegionData
	err = p.inTx(ctx, func(tx pgx.Tx) error {
		// Visibility is evaluated on session state before client items are
		// applied, as for submit.
		vis, err := p.accept(ctx, tx, req.Items, true)
		if err != nil {
			return err
		}
		if !vis.regions[regionID] {
			return fmt.Errorf("region %q: %w", regionID, meta.ErrNotFound)
		}
		out, err = p.regionData(ctx, tx, region, req, limit, offset)
		return err
	})
	return out, err
}

func (p *pageCtx) regionData(ctx context.Context, tx pgx.Tx, region *meta.Region, req RegionDataRequest, limit, offset int) (*RegionData, error) {
	var inner string
	var args []any
	switch region.SourceType {
	case "sql":
		sql, names, err := sqlbind.Prepare(ctx, tx, p.s.Schema, region.Source)
		if err != nil {
			return nil, fmt.Errorf("region %s: %w", region.StaticID, err)
		}
		inner, args = sql, sqlbind.Args(names, p.resolve)
	case "table":
		inner = "select * from " + ident(region.Source)
	default:
		return nil, fmt.Errorf("%w: region %s has no data source", ErrBadRequest, region.StaticID)
	}

	sd, err := tx.Conn().PgConn().Prepare(ctx, "", inner, nil)
	if err != nil {
		return nil, fmt.Errorf("region %s: %w", region.StaticID, err)
	}
	declared := map[string]*meta.RegionColumn{}
	for i := range region.Columns {
		declared[region.Columns[i].Name] = &region.Columns[i]
	}
	var cols []ColumnInfo
	oids := map[string]uint32{}
	for _, fd := range sd.Fields {
		ci := ColumnInfo{Name: fd.Name, Heading: heading(fd.Name), Escape: true}
		if d := declared[fd.Name]; d != nil {
			if !auth.Allowed(p.s.Permissions, d.AuthKey) {
				continue
			}
			ci = ColumnInfo{Name: d.Name, Heading: d.Heading, Format: d.Format, Hidden: d.Hidden,
				Link: d.Link, HTMLExpr: d.HTMLExpr, Escape: d.Escape}
			if ci.Heading == "" {
				ci.Heading = heading(d.Name)
			}
		}
		if _, dup := oids[fd.Name]; dup {
			return nil, fmt.Errorf("region %s: duplicate column name %q", region.StaticID, fd.Name)
		}
		oids[fd.Name] = fd.DataTypeOID
		cols = append(cols, ci)
	}
	col := func(name string) (string, error) {
		if _, ok := oids[name]; !ok {
			return "", fmt.Errorf("%w: unknown column %q", ErrBadRequest, name)
		}
		return "q." + pgx.Identifier{name}.Sanitize(), nil
	}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}

	var where []string
	for _, f := range req.Filters {
		c, err := col(f.Column)
		if err != nil {
			return nil, err
		}
		switch f.Op {
		case "eq":
			where = append(where, c+" = "+arg(f.Value))
		case "neq":
			where = append(where, c+" is distinct from "+arg(f.Value))
		case "gte":
			where = append(where, c+" >= "+arg(f.Value))
		case "lte":
			where = append(where, c+" <= "+arg(f.Value))
		case "contains":
			where = append(where, c+"::text ilike '%' || "+arg(f.Value)+"::text || '%'")
		case "in":
			where = append(where, c+"::text = any("+arg(f.Values)+"::text[])")
		case "is_null":
			where = append(where, c+" is null")
		case "not_null":
			where = append(where, c+" is not null")
		default:
			return nil, fmt.Errorf("%w: unknown filter op %q", ErrBadRequest, f.Op)
		}
	}
	var order []string
	for _, srt := range req.Sort {
		c, err := col(srt.Column)
		if err != nil {
			return nil, err
		}
		if srt.Desc {
			c += " desc nulls last"
		}
		order = append(order, c)
	}

	sel := make([]string, 0, len(cols)+1)
	for _, c := range cols {
		sel = append(sel, "q."+pgx.Identifier{c.Name}.Sanitize())
	}
	from := " from (" + inner + "\n) q"
	if len(where) > 0 {
		from += " where " + strings.Join(where, " and ")
	}
	sql := "select " + strings.Join(append(sel, "count(*) over() as __total"), ", ") + from
	if len(order) > 0 {
		sql += " order by " + strings.Join(order, ", ")
	}
	sql += " limit " + strconv.Itoa(limit) + " offset " + strconv.Itoa(offset)

	rows, err := tx.Query(ctx, sql, append([]any{pgx.QueryResultFormats{pgx.TextFormatCode}}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("region %s: %w", region.StaticID, err)
	}
	defer rows.Close()
	out := &RegionData{Columns: cols, Rows: []map[string]any{}}
	if out.Columns == nil {
		out.Columns = []ColumnInfo{}
	}
	for rows.Next() {
		raw := rows.RawValues()
		row := make(map[string]any, len(cols))
		for i, c := range cols {
			row[c.Name] = jsonValue(raw[i], oids[c.Name])
		}
		out.Total, _ = strconv.ParseInt(string(raw[len(cols)]), 10, 64)
		out.Rows = append(out.Rows, row)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("region %s: %w", region.StaticID, err)
	}
	if len(out.Rows) == 0 && offset > 0 {
		if err := tx.QueryRow(ctx, "select count(*)"+from, args...).Scan(&out.Total); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// jsonValue turns a text-format value into a JSON-friendly one: numbers
// and booleans typed, json kept raw, everything else as Postgres prints it.
func jsonValue(raw []byte, oid uint32) any {
	if raw == nil {
		return nil
	}
	s := string(raw)
	switch oid {
	case pgtype.Int2OID, pgtype.Int4OID, pgtype.Int8OID, pgtype.Float4OID, pgtype.Float8OID, pgtype.NumericOID:
		if json.Valid(raw) {
			return json.Number(s)
		}
	case pgtype.BoolOID:
		return s == "t"
	case pgtype.JSONOID, pgtype.JSONBOID:
		return json.RawMessage(s)
	}
	return s
}

// heading derives a column heading from its name: order_no → Order No.
func heading(name string) string {
	words := strings.Fields(strings.ReplaceAll(name, "_", " "))
	for i, w := range words {
		r := []rune(w)
		words[i] = string(unicode.ToUpper(r[0])) + string(r[1:])
	}
	return strings.Join(words, " ")
}
