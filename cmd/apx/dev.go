package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"apx/internal/appdir"
	"apx/internal/builder"
	"apx/internal/config"
	"apx/internal/httpapi"
	"apx/internal/meta"
	"apx/internal/wstx"

	"github.com/fsnotify/fsnotify"
	"github.com/jackc/pgx/v5/pgxpool"
)

// devDebounce is how long `apx dev` waits after the last file change before
// re-importing (editors often write a file in several steps).
const devDebounce = 300 * time.Millisecond

// dev runs `apx serve` in dev mode (APX_DEV=1) and re-imports the app in
// dir into workspace ws whenever its YAML changes. After a successful
// import the app's cache entry is dropped (the metadata triggers' NOTIFY
// does the same, asynchronously) and SSE clients of /api/dev/events get
// "reload"; a failed import is printed and sent as "error", with no reload.
func dev(ctx context.Context, cfg config.Config, ws, dir string) error {
	cfg.Dev = true
	cfg.Listen = devListen(os.Getenv("APX_LISTEN"))
	_ = os.Setenv("APX_DEV", "1")
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	admin, err := pgxpool.New(ctx, need(cfg.AdminDSN, "APX_ADMIN_DSN"))
	if err != nil {
		return err
	}
	defer admin.Close()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if cfg.WorkspaceSecret == "" {
		return errors.New("APX_WORKSPACE_SECRET (or APX_GATEWAY_PASSWORD) must be set")
	}
	// The builder app ships in the binary: (re)import it on every start.
	if err := builder.Bootstrap(ctx, admin, cfg.WorkspaceSecret); err != nil {
		return err
	}
	return serve(ctx, cfg, func(cache *meta.Cache, gateway *pgxpool.Pool, wsPools *wstx.Pools) (*httpapi.DevEvents, *builder.API, error) {
		events := httpapi.NewDevEvents()
		d := &appdir.Dir{
			Path: dir, Workspace: ws, Admin: admin,
			OnImport: func(id int) {
				cache.Invalidate(id)
				fmt.Printf("apx dev: imported app %d into %s\n", id, ws)
				events.Publish("reload", strconv.Itoa(id))
			},
			OnError: func(err error) {
				fmt.Fprintf(os.Stderr, "apx dev: import failed: %v\n", err)
				events.Publish("error", err.Error())
			},
		}
		reimport := func() { _ = d.Reimport(ctx) }
		reimport()
		if err := startWatch(ctx, dir, devDebounce, reimport); err != nil {
			return nil, nil, fmt.Errorf("watch %s: %w", dir, err)
		}
		return events, builder.New(d, gateway, wsPools), nil
	})
}

// devListen is the address `apx dev` listens on: APX_LISTEN when set,
// otherwise loopback only (dev mode is not meant to be reachable from the
// network).
func devListen(explicit string) string {
	if explicit != "" {
		return explicit
	}
	return "127.0.0.1:8080"
}

// startWatch runs watchDir in the background once its watches are in
// place; an error setting them up is returned instead.
func startWatch(ctx context.Context, dir string, debounce time.Duration, fn func()) error {
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- watchDir(ctx, dir, debounce, ready, fn) }()
	select {
	case <-ready:
	case err := <-done:
		if err == nil {
			err = ctx.Err()
		}
		return err
	}
	go func() {
		if err := <-done; err != nil {
			slog.Error("apx dev: watcher stopped", "err", err)
		}
	}()
	return nil
}

// watchDir calls fn after YAML files in dir or dir/pages change, once per
// burst of changes (debounce after the last one), until ctx ends. ready,
// if not nil, is closed once the watches are in place. fn runs on the
// watcher goroutine, so calls never overlap.
func watchDir(ctx context.Context, dir string, debounce time.Duration, ready chan<- struct{}, fn func()) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()
	pages := filepath.Join(dir, "pages")
	if err := w.Add(dir); err != nil {
		return err
	}
	if st, err := os.Stat(pages); err == nil && st.IsDir() {
		if err := w.Add(pages); err != nil {
			return err
		}
	}
	if ready != nil {
		close(ready)
	}

	timer := time.NewTimer(debounce)
	timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err, ok := <-w.Errors:
			if !ok {
				return nil
			}
			slog.Warn("apx dev: watch error", "err", err)
		case ev, ok := <-w.Events:
			if !ok {
				return nil
			}
			if ev.Op == fsnotify.Chmod {
				continue
			}
			isPages := filepath.Clean(ev.Name) == filepath.Clean(pages)
			if isPages && ev.Has(fsnotify.Create) {
				if err := w.Add(pages); err != nil {
					slog.Warn("apx dev: cannot watch pages directory", "err", err)
				}
			}
			if !isPages && !isYAML(ev.Name) {
				continue
			}
			timer.Reset(debounce)
		case <-timer.C:
			fn()
		}
	}
}

// isYAML reports whether name is an app or page file (not an editor's
// hidden swap or backup file).
func isYAML(name string) bool {
	base := filepath.Base(name)
	if strings.HasPrefix(base, ".") || strings.HasPrefix(base, "~") {
		return false
	}
	ext := strings.ToLower(filepath.Ext(base))
	return ext == ".yaml" || ext == ".yml"
}
