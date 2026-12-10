package runtime

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"

	"apx/internal/auth"
	"apx/internal/meta"
	"apx/internal/sqlbind"
	"apx/internal/wstx"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Engine executes app metadata for sessions. Pool (gateway) reads and
// writes apx.* (session state); workspace SQL runs on WS, the workspace's
// own login-role pool.
type Engine struct {
	Pool  *pgxpool.Pool // gateway pool
	WS    *wstx.Pools   // per-workspace pools
	Cache *meta.Cache
	Dev   bool
}

func NewEngine(gateway *pgxpool.Pool, ws *wstx.Pools, cache *meta.Cache, dev bool) *Engine {
	return &Engine{Pool: gateway, WS: ws, Cache: cache, Dev: dev}
}

// pageCtx is one page being executed for one session.
type pageCtx struct {
	e     *Engine
	s     *auth.Session
	app   *meta.App
	page  *meta.Page
	items map[string]*meta.Item // page items the user is permitted to use
	vals  map[string]string     // current values of those items
	state map[string]string     // stored session state for the app (all pages)
}

// open resolves app and page and checks app/page permissions.
func (e *Engine) open(ctx context.Context, s *auth.Session, appID, pageNo int) (*pageCtx, error) {
	app, err := e.Cache.App(ctx, s.Workspace, appID)
	if err != nil {
		return nil, err
	}
	if !auth.Allowed(s.Permissions, app.AuthKey) {
		return nil, ErrForbidden
	}
	page := app.Pages[pageNo]
	if page == nil {
		return nil, meta.ErrNotFound
	}
	if !auth.Allowed(s.Permissions, page.AuthKey) {
		return nil, ErrForbidden
	}
	p := &pageCtx{e: e, s: s, app: app, page: page,
		items: map[string]*meta.Item{}, vals: map[string]string{}}
	for i := range page.Items {
		it := &page.Items[i]
		if auth.Allowed(s.Permissions, it.AuthKey) {
			p.items[it.Name] = it
		}
	}
	if p.state, err = loadState(ctx, e.Pool, s.IDHash, appID); err != nil {
		return nil, err
	}
	return p, nil
}

// applyItems sets the page item values: a value sent by the client (only
// for items of this page the user may use; other keys are ignored), else
// session state, and the item default when the result is empty.
func (p *pageCtx) applyItems(in map[string]string) {
	req := make(map[string]string, len(in))
	for k, v := range in {
		if n := strings.ToUpper(k); p.items[n] != nil {
			req[n] = v
		}
	}
	for name, it := range p.items {
		v, ok := req[name]
		if !ok {
			v = p.state[name]
		}
		if v == "" {
			v = it.DefaultValue
		}
		p.vals[name] = v
	}
}

// sessionID is the non-secret session handle exposed as APP_SESSION.
func (p *pageCtx) sessionID() string {
	if len(p.s.IDHash) < 8 {
		return ""
	}
	return hex.EncodeToString(p.s.IDHash[:8])
}

// resolve looks an item up: page values → session state → session app
// items → built-ins. ok=false means unknown (bound as NULL).
func (p *pageCtx) resolve(name string) (string, bool) {
	n := strings.ToUpper(name)
	if v, ok := p.vals[n]; ok {
		return v, true
	}
	if v, ok := p.state[n]; ok {
		return v, true
	}
	if v, ok := p.s.AppItems[n]; ok {
		return v, true
	}
	switch n {
	case "APP_USER":
		return p.s.Username, true
	case "APP_ID":
		return itoa(p.app.ID), true
	case "APP_PAGE_ID":
		return itoa(p.page.No), true
	case "APP_SESSION":
		return p.sessionID(), true
	}
	return "", false
}

// itemsJSON is every resolvable item, for apx_api.v().
func (p *pageCtx) itemsJSON() map[string]string {
	m := make(map[string]string, len(p.s.AppItems)+len(p.state)+len(p.vals))
	for k, v := range p.s.AppItems {
		m[strings.ToUpper(k)] = v
	}
	for k, v := range p.state {
		m[k] = v
	}
	for k, v := range p.vals {
		m[k] = v
	}
	return m
}

func (p *pageCtx) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return p.e.WS.InTx(ctx, wstx.ReqCtx{
		Schema: p.s.Schema, User: p.s.Username, SessionID: p.sessionID(),
		AppID: p.app.ID, PageNo: p.page.No, Items: p.itemsJSON(),
	}, fn)
}

// syncItems refreshes apx.items after values changed inside the tx.
func (p *pageCtx) syncItems(ctx context.Context, tx pgx.Tx) error {
	b, err := json.Marshal(p.itemsJSON())
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "select set_config('apx.items', $1, true)", string(b))
	return err
}

// query runs workspace SQL with :ITEM binds; results come back in text
// format so values read exactly as Postgres prints them.
func (p *pageCtx) query(ctx context.Context, tx pgx.Tx, src string) (pgx.Rows, error) {
	sql, names, err := sqlbind.Prepare(ctx, tx, src)
	if err != nil {
		return nil, err
	}
	args := append([]any{pgx.QueryResultFormats{pgx.TextFormatCode}}, sqlbind.Args(names, p.resolve)...)
	return tx.Query(ctx, sql, args...)
}

// scalar returns the first column of the first row as text ("" for NULL
// or no row).
func (p *pageCtx) scalar(ctx context.Context, tx pgx.Tx, src string) (string, error) {
	rows, err := p.query(ctx, tx, src)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	v := ""
	if rows.Next() {
		if raw := rows.RawValues(); len(raw) > 0 && raw[0] != nil {
			v = string(raw[0])
		}
	}
	rows.Close()
	return v, rows.Err()
}

func itoa(n int) string { return strconv.Itoa(n) }
