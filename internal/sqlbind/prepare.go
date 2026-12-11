package sqlbind

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// probed caches, per (workspace schema, source SQL), the bind names Postgres
// could not type (bound as text). Metadata SQL is static, so each source is
// probed once per schema; the same text can type differently in another
// workspace (different tables/functions).
var probed sync.Map // probeKey -> map[string]bool

type probeKey struct{ schema, src string }

var paramRE = regexp.MustCompile(`parameter \$(\d+)`)

// Prepare translates src like Translate, but binds whose type Postgres cannot
// infer from context (e.g. only used in ":X is null") are emitted as
// $n::text. The first time a src is seen for schema it is probed with a
// Parse/Describe inside a savepoint of tx, so a failed probe never aborts tx.
func Prepare(ctx context.Context, tx pgx.Tx, schema, src string) (sql string, names []string, err error) {
	key := probeKey{schema, src}
	if v, ok := probed.Load(key); ok {
		return translate(src, v.(map[string]bool))
	}
	p, text, err := probe(ctx, tx, src)
	if err != nil {
		return "", nil, err
	}
	probed.Store(key, text)
	return p.SQL, p.Names, nil
}

// Probe is Prepare for arbitrary (user-supplied) SQL: it never reads or
// writes the probe cache, so it cannot grow it. The returned *Probed is
// non-nil whenever translation succeeded, even if Postgres rejected the
// statement (err set), so callers can map error positions with SourcePos.
func Probe(ctx context.Context, tx pgx.Tx, src string) (*Probed, error) {
	p, _, err := probe(ctx, tx, src)
	return p, err
}

// probe translates src, typing binds Postgres cannot infer as text, using
// Parse/Describe in savepoints of tx. The returned Probed is non-nil whenever
// translation succeeded, even if Postgres rejected the statement (err set),
// so callers can map error positions to src.
func probe(ctx context.Context, tx pgx.Tx, src string) (*Probed, map[string]bool, error) {
	text := map[string]bool{}
	for {
		sql, names, spans, err := translateSpans(src, text)
		if err != nil {
			return nil, nil, err
		}
		p := &Probed{SQL: sql, Names: names, src: src, spans: spans}
		sp, err := tx.Begin(ctx)
		if err != nil {
			return p, nil, err
		}
		_, perr := sp.Conn().PgConn().Prepare(ctx, "", sql, nil)
		if perr == nil {
			if err := sp.Commit(ctx); err != nil {
				return p, nil, err
			}
			return p, text, nil
		}
		if err := sp.Rollback(ctx); err != nil {
			return p, nil, err
		}
		var pgErr *pgconn.PgError
		if errors.As(perr, &pgErr) && (pgErr.Code == "42P18" || pgErr.Code == "42P08") {
			if m := paramRE.FindStringSubmatch(pgErr.Message); m != nil {
				k, _ := strconv.Atoi(m[1])
				if k >= 1 && k <= len(names) && !text[names[k-1]] {
					text[names[k-1]] = true
					continue
				}
			}
		}
		return p, nil, perr
	}
}
