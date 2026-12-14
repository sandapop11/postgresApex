package meta

import (
	"context"
	"strconv"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Cache holds loaded apps keyed by app id. Metadata triggers send
// NOTIFY apx_meta_changed '<app_id>'; Listen drops the affected app.
type Cache struct {
	pool *pgxpool.Pool

	mu   sync.RWMutex
	apps map[int]*App
	gen  uint64 // bumped on every invalidation; stale loads are not stored
}

func NewCache(pool *pgxpool.Pool) *Cache {
	return &Cache{pool: pool, apps: map[int]*App{}}
}

// App returns the app, loading it on a miss. An app id that belongs to
// another workspace is ErrNotFound.
func (c *Cache) App(ctx context.Context, workspace string, appID int) (*App, error) {
	c.mu.RLock()
	app, ok := c.apps[appID]
	gen := c.gen
	c.mu.RUnlock()
	if ok {
		if app.Workspace != workspace {
			return nil, ErrNotFound
		}
		return app, nil
	}

	app, err := LoadApp(ctx, c.pool, workspace, appID)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.gen == gen {
		c.apps[appID] = app
	}
	c.mu.Unlock()
	return app, nil
}

// Apps lists the workspace's apps (not cached).
func (c *Cache) Apps(ctx context.Context, workspace string) ([]AppSummary, error) {
	return ListApps(ctx, c.pool, workspace)
}

// Invalidate drops one app from the cache.
func (c *Cache) Invalidate(appID int) {
	c.mu.Lock()
	delete(c.apps, appID)
	c.gen++
	c.mu.Unlock()
}

// InvalidateAll drops every app from the cache.
func (c *Cache) InvalidateAll() { c.invalidateAll() }

func (c *Cache) invalidateAll() {
	c.mu.Lock()
	c.apps = map[int]*App{}
	c.gen++
	c.mu.Unlock()
}

// Listen blocks, invalidating apps as change notifications arrive, until ctx
// ends or the connection fails.
func (c *Cache) Listen(ctx context.Context) error {
	return c.ListenReady(ctx, nil)
}

// ListenReady is Listen that closes ready once LISTEN is active.
func (c *Cache) ListenReady(ctx context.Context, ready chan<- struct{}) error {
	conn, err := c.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "listen apx_meta_changed"); err != nil {
		return err
	}
	// Anything cached before LISTEN may have missed a notification.
	c.invalidateAll()
	if ready != nil {
		close(ready)
	}
	for {
		n, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if id, err := strconv.Atoi(n.Payload); err == nil {
			c.Invalidate(id)
		} else {
			c.invalidateAll()
		}
	}
}
