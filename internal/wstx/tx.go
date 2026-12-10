// Package wstx runs SQL inside a workspace transaction: as the workspace
// role, with session context exposed to apx_api.v().
package wstx

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ReqCtx is the session context a workspace transaction runs with.
type ReqCtx struct {
	Schema    string // workspace schema == workspace role
	User      string
	SessionID string
	AppID     int
	PageNo    int
	Items     map[string]string // exposed to SQL via apx_api.v(); keys upper-cased
}

// InTx runs fn in a transaction as the workspace role. Every setting is
// transaction-scoped (SET LOCAL / set_config(..., true)), so nothing leaks to
// the next user of the pooled connection.
func InTx(ctx context.Context, pool *pgxpool.Pool, rc ReqCtx, fn func(pgx.Tx) error) error {
	items := make(map[string]string, len(rc.Items))
	for k, v := range rc.Items {
		items[strings.ToUpper(k)] = v
	}
	itemsJSON, err := json.Marshal(items)
	if err != nil {
		return err
	}
	ident := pgx.Identifier{rc.Schema}.Sanitize()

	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			"set local role "+ident+"; set local search_path = "+ident+", apx_api; set local statement_timeout = '30s'"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `select set_config('apx.user', $1, true),
				set_config('apx.app_id', $2, true),
				set_config('apx.page_id', $3, true),
				set_config('apx.session_id', $4, true),
				set_config('apx.items', $5, true)`,
			rc.User, intStr(rc.AppID), intStr(rc.PageNo), rc.SessionID, string(itemsJSON)); err != nil {
			return err
		}
		return fn(tx)
	})
}

func intStr(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}
