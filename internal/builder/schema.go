package builder

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"apx/internal/auth"
	"apx/internal/sqlbind"
	"apx/internal/wstx"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// Table is a table or view of the target workspace schema.
type Table struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // "table" or "view"
}

// Column is a column of a target workspace table or view. FKTable/FKColumn
// are set for single-column foreign keys.
type Column struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	PK       bool   `json:"pk"`
	FKTable  string `json:"fk_table"`
	FKColumn string `json:"fk_column"`
}

// errRollback ends a read-only workspace transaction that must not commit.
var errRollback = errors.New("rollback")

// readOnlyTx runs fn as the target workspace role in a read-only transaction
// that is always rolled back (fn's error, if any, is returned as is).
func (a *API) readOnlyTx(ctx context.Context, user string, fn func(tx pgx.Tx, schema string) error) error {
	var schema string
	err := a.gateway.QueryRow(ctx, "select schema_name from apx.workspace where name = $1", a.dir.Workspace).Scan(&schema)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound("workspace %q not found", a.dir.Workspace)
	}
	if err != nil {
		return err
	}
	err = a.ws.InTx(ctx, wstx.ReqCtx{Schema: schema, User: user}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "set transaction read only"); err != nil {
			return err
		}
		if err := fn(tx, schema); err != nil {
			return err
		}
		return errRollback
	})
	if errors.Is(err, errRollback) {
		return nil
	}
	return err
}

func (a *API) tables(ctx context.Context, user string) ([]Table, error) {
	out := []Table{}
	err := a.readOnlyTx(ctx, user, func(tx pgx.Tx, schema string) error {
		rows, err := tx.Query(ctx, `select c.relname::text, c.relkind in ('v', 'm')
			from pg_class c join pg_namespace n on n.oid = c.relnamespace
			where n.nspname = $1 and c.relkind in ('r', 'p', 'f', 'v', 'm')
			order by c.relname::text`, schema)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t Table
			var view bool
			if err := rows.Scan(&t.Name, &view); err != nil {
				return err
			}
			t.Kind = "table"
			if view {
				t.Kind = "view"
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}

// columns returns the columns of table in the target workspace schema in
// ordinal order; an unknown table is a 404. table is only ever a bind value.
func (a *API) columns(ctx context.Context, user, table string) ([]Column, error) {
	out := []Column{}
	err := a.readOnlyTx(ctx, user, func(tx pgx.Tx, schema string) error {
		var oid uint32
		err := tx.QueryRow(ctx, `select c.oid from pg_class c join pg_namespace n on n.oid = c.relnamespace
			where n.nspname = $1 and c.relname = $2 and c.relkind in ('r', 'p', 'f', 'v', 'm')`,
			schema, table).Scan(&oid)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("unknown table %q", table)
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select a.attname::text, format_type(a.atttypid, a.atttypmod), not a.attnotnull,
				exists(select 1 from pg_constraint p where p.conrelid = a.attrelid and p.contype = 'p' and a.attnum = any(p.conkey)),
				coalesce(fc.relname::text, ''), coalesce(fa.attname::text, '')
			from pg_attribute a
			left join lateral (select f.confrelid, f.confkey[1] as k from pg_constraint f
				where f.conrelid = a.attrelid and f.contype = 'f' and f.conkey = array[a.attnum] limit 1) fk on true
			left join pg_class fc on fc.oid = fk.confrelid
			left join pg_attribute fa on fa.attrelid = fk.confrelid and fa.attnum = fk.k
			where a.attrelid = $1 and a.attnum > 0 and not a.attisdropped
			order by a.attnum`, oid)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c Column
			if err := rows.Scan(&c.Name, &c.Type, &c.Nullable, &c.PK, &c.FKTable, &c.FKColumn); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

func (a *API) getTables(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	t, err := a.tables(r.Context(), sess.Username)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tables": t})
}

func (a *API) getColumns(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	c, err := a.columns(r.Context(), sess.Username, r.URL.Query().Get("table"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"columns": c})
}

type validateColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// postValidate checks that sql parses and plans against the target schema as
// the workspace role. Error positions are 1-based, in characters (runes) of
// the submitted SQL. It only Parses/Describes (never executes) inside a
// read-only transaction that is rolled back.
func (a *API) postValidate(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var req struct {
		SQL string `json:"sql"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if startsWithDo(req.SQL) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "DO blocks cannot be validated", "position": 0})
		return
	}
	cols := []validateColumn{}
	binds := []string{}
	var perr error
	var probed *sqlbind.Probed
	err := a.readOnlyTx(r.Context(), sess.Username, func(tx pgx.Tx, schema string) error {
		// Probe, not Prepare: user text must not enter Prepare's global cache.
		var err error
		probed, err = sqlbind.Probe(r.Context(), tx, req.SQL)
		if err != nil {
			perr = err
			return nil
		}
		sd, err := tx.Conn().PgConn().Prepare(r.Context(), "", probed.SQL, nil)
		if err != nil {
			perr = err
			return nil
		}
		binds = append(binds, probed.Names...)
		m := tx.Conn().TypeMap()
		for _, f := range sd.Fields {
			cols = append(cols, validateColumn{f.Name, typeName(m, f.DataTypeOID)})
		}
		return nil
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	if perr != nil {
		var pe *pgconn.PgError
		if errors.As(perr, &pe) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": pe.Message, "position": sourcePos(probed, int(pe.Position))})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": perr.Error(), "position": 0})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "columns": cols, "binds": binds})
}

// sourcePos maps a Postgres error position (1-based characters of the
// translated SQL) to the 1-based character (rune) position in the user's SQL.
func sourcePos(p *sqlbind.Probed, pos int) int {
	if p == nil {
		return pos
	}
	return p.SourcePos(pos)
}

func typeName(m *pgtype.Map, oid uint32) string {
	if t, ok := m.TypeForOID(oid); ok {
		return t.Name
	}
	return strconv.FormatUint(uint64(oid), 10)
}

// startsWithDo reports whether sql is an anonymous DO block: its first token,
// after whitespace and comments, is the keyword DO.
func startsWithDo(sql string) bool {
	s := sql
	for {
		s = strings.TrimLeft(s, " \t\r\n\f\v")
		switch {
		case strings.HasPrefix(s, "--"):
			i := strings.IndexByte(s, '\n')
			if i < 0 {
				return false
			}
			s = s[i+1:]
		case strings.HasPrefix(s, "/*"):
			// block comments nest in Postgres
			depth, i := 0, 0
			for ; i < len(s); i++ {
				if strings.HasPrefix(s[i:], "/*") {
					depth++
					i++
				} else if strings.HasPrefix(s[i:], "*/") {
					depth--
					i++
					if depth == 0 {
						break
					}
				}
			}
			if depth != 0 || i >= len(s) {
				return false
			}
			s = s[i+1:]
		default:
			if len(s) < 2 || !strings.EqualFold(s[:2], "do") {
				return false
			}
			if len(s) == 2 {
				return true
			}
			c := s[2]
			return !(c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80)
		}
	}
}
