// Package wstx runs SQL inside a workspace transaction: on a connection
// logged in as the workspace role itself, with session context exposed to
// apx_api.v().
package wstx

import (
	"context"
	"encoding/json"
	"fmt"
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

// InTx runs fn in a transaction on pool, which must be the workspace's own
// pool (see Pools / PoolConfig): its session user is rc.Schema, so workspace
// SQL cannot SET ROLE to anything else. Request settings are
// transaction-scoped (SET LOCAL / set_config(..., true)); session-level
// changes made by workspace SQL are discarded when the connection goes back
// to the pool (PoolConfig's DISCARD ALL).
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
			"set local search_path = "+ident+", apx_api; set local statement_timeout = '30s'"); err != nil {
			return err
		}
		var sessionUser string
		if err := tx.QueryRow(ctx, `select session_user::text,
				set_config('apx.user', $1, true),
				set_config('apx.app_id', $2, true),
				set_config('apx.page_id', $3, true),
				set_config('apx.session_id', $4, true),
				set_config('apx.items', $5, true)`,
			rc.User, intStr(rc.AppID), intStr(rc.PageNo), rc.SessionID, string(itemsJSON)).
			Scan(&sessionUser, nil, nil, nil, nil, nil); err != nil {
			return err
		}
		if sessionUser != rc.Schema {
			return fmt.Errorf("workspace transaction for %q on a connection of %q", rc.Schema, sessionUser)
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
