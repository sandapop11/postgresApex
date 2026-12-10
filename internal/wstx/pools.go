package wstx

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"apx/internal/pgrole"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Defaults for per-workspace pools.
const (
	DefaultMaxConns    = 4
	DefaultIdleTimeout = 10 * time.Minute
	resetTimeout       = 5 * time.Second
)

var roleRE = regexp.MustCompile(`^ws_[a-z][a-z0-9_]{1,30}$`)

// ErrUnknownRole is returned for a role that is not a workspace role name.
var ErrUnknownRole = errors.New("not a workspace role")

// PoolConfig returns the pool configuration for workspace role role (ws_<name>):
// baseDSN (normally APX_DSN) with user/password replaced by the role and its
// derived password, no statement cache (workspace tables change shape and
// several workspaces share SQL texts), and a full session reset (DISCARD
// ALL) whenever a connection goes back to the pool, so session-level
// settings, temp tables, prepared statements or advisory locks made by
// workspace SQL never reach the next request.
func PoolConfig(baseDSN, secret, role string, maxConns int32) (*pgxpool.Config, error) {
	if !roleRE.MatchString(role) {
		return nil, fmt.Errorf("%w: %q", ErrUnknownRole, role)
	}
	cfg, err := pgxpool.ParseConfig(baseDSN)
	if err != nil {
		return nil, err
	}
	cfg.ConnConfig.User = role
	cfg.ConnConfig.Password = pgrole.WorkspacePassword(secret, strings.TrimPrefix(role, "ws_"))
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	cfg.ConnConfig.StatementCacheCapacity = 0
	cfg.ConnConfig.DescriptionCacheCapacity = 0
	if maxConns > 0 {
		cfg.MaxConns = maxConns
	}
	cfg.MinConns = 0
	cfg.AfterRelease = resetConn
	return cfg, nil
}

// resetConn runs DISCARD ALL on a released connection; a failed reset
// destroys the connection instead of returning it to the pool.
func resetConn(c *pgx.Conn) bool {
	ctx, cancel := context.WithTimeout(context.Background(), resetTimeout)
	defer cancel()
	_, err := c.Exec(ctx, "discard all")
	return err == nil
}

// Pools holds one lazily created pgx pool per workspace role. Each pool logs
// in as the workspace role itself, so workspace SQL can never switch to
// another role (Postgres checks SET ROLE against the session user, which is
// a member of no other role). Pools idle longer than IdleTimeout are closed.
type Pools struct {
	baseDSN  string
	secret   string
	maxConns int32
	idle     time.Duration

	mu     sync.Mutex
	pools  map[string]*poolEntry
	closed bool
	stop   chan struct{}
	done   chan struct{}
}

type poolEntry struct {
	pool     *pgxpool.Pool
	active   int
	lastUsed time.Time
}

// NewPools returns a workspace pool cache. baseDSN supplies host, port,
// database and TLS settings; secret derives each role's password
// (pgrole.WorkspacePassword). maxConns <= 0 means DefaultMaxConns, idle <= 0
// means DefaultIdleTimeout. Call Close when done.
func NewPools(baseDSN, secret string, maxConns int32, idle time.Duration) (*Pools, error) {
	if _, err := pgxpool.ParseConfig(baseDSN); err != nil {
		return nil, err
	}
	if maxConns <= 0 {
		maxConns = DefaultMaxConns
	}
	if idle <= 0 {
		idle = DefaultIdleTimeout
	}
	ps := &Pools{baseDSN: baseDSN, secret: secret, maxConns: maxConns, idle: idle,
		pools: map[string]*poolEntry{}, stop: make(chan struct{}), done: make(chan struct{})}
	go ps.reaper()
	return ps, nil
}

// acquire returns the pool for role, creating it on first use, and marks it
// in use until release is called.
func (ps *Pools) acquire(role string) (*pgxpool.Pool, func(), error) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.closed {
		return nil, nil, errors.New("workspace pools closed")
	}
	e := ps.pools[role]
	if e == nil {
		cfg, err := PoolConfig(ps.baseDSN, ps.secret, role, ps.maxConns)
		if err != nil {
			return nil, nil, err
		}
		cfg.MaxConnIdleTime = ps.idle
		pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
		if err != nil {
			return nil, nil, err
		}
		e = &poolEntry{pool: pool}
		ps.pools[role] = e
	}
	e.active++
	e.lastUsed = time.Now()
	return e.pool, func() {
		ps.mu.Lock()
		e.active--
		e.lastUsed = time.Now()
		ps.mu.Unlock()
	}, nil
}

// InTx runs fn in a workspace transaction on rc.Schema's own pool.
func (ps *Pools) InTx(ctx context.Context, rc ReqCtx, fn func(pgx.Tx) error) error {
	pool, release, err := ps.acquire(rc.Schema)
	if err != nil {
		return err
	}
	defer release()
	return InTx(ctx, pool, rc, fn)
}

// Len reports how many workspace pools are open.
func (ps *Pools) Len() int {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return len(ps.pools)
}

func (ps *Pools) reaper() {
	defer close(ps.done)
	t := time.NewTicker(max(ps.idle/4, 10*time.Millisecond))
	defer t.Stop()
	for {
		select {
		case <-ps.stop:
			return
		case <-t.C:
			ps.closeIdle(time.Now())
		}
	}
}

// closeIdle closes pools unused since before now-idle.
func (ps *Pools) closeIdle(now time.Time) {
	var victims []*pgxpool.Pool
	ps.mu.Lock()
	for role, e := range ps.pools {
		if e.active == 0 && now.Sub(e.lastUsed) >= ps.idle {
			victims = append(victims, e.pool)
			delete(ps.pools, role)
		}
	}
	ps.mu.Unlock()
	for _, p := range victims {
		p.Close()
	}
}

// Close closes every pool and stops the reaper.
func (ps *Pools) Close() {
	ps.mu.Lock()
	if ps.closed {
		ps.mu.Unlock()
		return
	}
	ps.closed = true
	all := ps.pools
	ps.pools = map[string]*poolEntry{}
	ps.mu.Unlock()
	close(ps.stop)
	<-ps.done
	for _, e := range all {
		e.pool.Close()
	}
}
