package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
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
	"apx/internal/staticfile"
	"apx/internal/wstx"

	"github.com/fsnotify/fsnotify"
	"github.com/jackc/pgx/v5/pgxpool"
)

// devDebounce is how long `apx dev` waits after the last file change before
// re-importing (editors often write a file in several steps).
const devDebounce = 300 * time.Millisecond

// dev runs `apx serve` in dev mode (APX_DEV=1) and re-imports the app in
// dir into workspace ws whenever its YAML or anything below dir/static
// changes; with a non-empty filesDir (--workspace-files) the workspace static
// files in that directory are watched and imported too. After a successful
// import the app's metadata cache entry and the workspace's static file cache
// are dropped (the triggers' NOTIFYs do the same, asynchronously) and SSE
// clients of /api/dev/events get "reload"; a failed import is printed and
// sent as "error", with no reload. A workspace files import also retries the
// app import, which may have failed on a workspace file that was missing.
func dev(ctx context.Context, cfg config.Config, ws, dir, filesDir string) error {
	cfg.Dev = true
	cfg.Listen = devListen(os.Getenv("APX_LISTEN"))
	_ = os.Setenv("APX_DEV", "1")
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if filesDir != "" {
		if st, err := os.Stat(filesDir); err != nil || !st.IsDir() {
			return fmt.Errorf("%s is not a directory", filesDir)
		}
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
	return serve(ctx, cfg, func(cache *meta.Cache, static *staticfile.Server, gateway *pgxpool.Pool, wsPools *wstx.Pools) (*httpapi.DevEvents, *builder.API, error) {
		events := httpapi.NewDevEvents()
		d, fd := devDirs(ctx, ws, dir, filesDir, admin, cache, static, events)
		reimport := func() { _ = d.Reimport(ctx) }
		reimport()
		if err := startWatch(ctx, dir, devDebounce, reimport); err != nil {
			return nil, nil, fmt.Errorf("watch %s: %w", dir, err)
		}
		if fd != nil {
			filesReimport := func() { _ = fd.Reimport(ctx) }
			filesReimport()
			if err := startWatchTree(ctx, filesDir, devDebounce, filesReimport); err != nil {
				return nil, nil, fmt.Errorf("watch %s: %w", filesDir, err)
			}
		}
		return events, builder.New(d, fd, gateway, wsPools), nil
	})
}

// appInvalidator drops an app from the metadata cache (*meta.Cache).
type appInvalidator interface{ Invalidate(appID int) }

// staticInvalidator drops a workspace from the static file cache (*staticfile.Server).
type staticInvalidator interface{ InvalidateWorkspace(name string) }

// devPublisher sends a dev event to browsers (*httpapi.DevEvents).
type devPublisher interface{ Publish(event, data string) }

// devDirs builds the app dir and, with a non-empty filesDir, the workspace
// files dir of `apx dev`, with their import hooks.
func devDirs(ctx context.Context, ws, dir, filesDir string, admin *pgxpool.Pool, cache appInvalidator, static staticInvalidator, events devPublisher) (*appdir.Dir, *appdir.FilesDir) {
	d := &appdir.Dir{
		Path: dir, Workspace: ws, Admin: admin,
		OnImport: func(id int) {
			cache.Invalidate(id)
			static.InvalidateWorkspace(ws) // before reload: the NOTIFY may not have arrived yet
			fmt.Printf("apx dev: imported app %d into %s\n", id, ws)
			events.Publish("reload", strconv.Itoa(id))
		},
		OnError: func(err error) {
			fmt.Fprintf(os.Stderr, "apx dev: import failed: %v\n", err)
			events.Publish("error", err.Error())
		},
	}
	if filesDir == "" {
		return d, nil
	}
	fd := &appdir.FilesDir{
		Path: filesDir, Workspace: ws, Admin: admin,
		OnImport: func() {
			static.InvalidateWorkspace(ws)
			fmt.Printf("apx dev: imported workspace files into %s\n", ws)
			events.Publish("reload", "")
			// An app import that failed on a then-missing workspace file
			// recovers now (a no-op when the app dir is unchanged).
			_ = d.Reimport(ctx)
		},
		OnError: func(err error) {
			fmt.Fprintf(os.Stderr, "apx dev: workspace files import failed: %v\n", err)
			events.Publish("error", err.Error())
		},
	}
	return d, fd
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
	return startWith(ctx, func(ready chan<- struct{}) error { return watchDir(ctx, dir, debounce, ready, fn) })
}

// startWatchTree is startWatch for a workspace files directory (watchTree).
func startWatchTree(ctx context.Context, dir string, debounce time.Duration, fn func()) error {
	return startWith(ctx, func(ready chan<- struct{}) error { return watchTree(ctx, dir, debounce, ready, fn) })
}

func startWith(ctx context.Context, run func(ready chan<- struct{}) error) error {
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- run(ready) }()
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

// watchDir calls fn after YAML files in dir or dir/pages, or any static file
// below dir/static (any depth), change, once per burst of changes (debounce
// after the last one), until ctx ends. ready, if not nil, is closed once the
// watches are in place. fn runs on the watcher goroutine, so calls never
// overlap.
func watchDir(ctx context.Context, dir string, debounce time.Duration, ready chan<- struct{}, fn func()) error {
	return watchRoots(ctx, []string{dir, filepath.Join(dir, "pages")}, filepath.Join(dir, "static"), true, debounce, ready, fn)
}

// watchTree calls fn after any file below dir (any depth) changes.
func watchTree(ctx context.Context, dir string, debounce time.Duration, ready chan<- struct{}, fn func()) error {
	return watchRoots(ctx, nil, dir, false, debounce, ready, fn)
}

// watchRoots watches the YAML dirs (non-recursive, YAML files only) and the
// tree root (recursive, every file except editor temp names). A missing tree
// root is tolerated when optional and picked up once created.
func watchRoots(ctx context.Context, yamlDirs []string, tree string, optional bool, debounce time.Duration, ready chan<- struct{}, fn func()) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()
	for i, d := range yamlDirs {
		if i > 0 { // pages/ may not exist yet
			if st, err := os.Stat(d); err != nil || !st.IsDir() {
				continue
			}
		}
		if err := w.Add(d); err != nil {
			return err
		}
	}
	tree = filepath.Clean(tree)
	pages := ""
	if len(yamlDirs) > 1 {
		pages = filepath.Clean(yamlDirs[1])
	}
	if st, err := os.Stat(tree); err == nil && st.IsDir() {
		if err := addTree(w, tree); err != nil {
			return err
		}
	} else if !optional {
		return fmt.Errorf("%s is not a directory", tree)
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
			name := filepath.Clean(ev.Name)
			if pages != "" && name == pages {
				if ev.Has(fsnotify.Create) {
					if err := w.Add(pages); err != nil {
						slog.Warn("apx dev: cannot watch pages directory", "err", err)
					}
				}
				timer.Reset(debounce)
				continue
			}
			if rel, ok := under(tree, name); ok {
				if treeSkipped(rel) {
					continue
				}
				if ev.Has(fsnotify.Create) {
					if st, err := os.Stat(name); err == nil && st.IsDir() {
						if err := addTree(w, name); err != nil {
							slog.Warn("apx dev: cannot watch directory", "dir", name, "err", err)
						}
					}
				}
				timer.Reset(debounce)
				continue
			}
			if len(yamlDirs) > 0 && isYAML(name) {
				timer.Reset(debounce)
			}
		case <-timer.C:
			fn()
		}
	}
}

// addTree watches root and every non-skipped directory below it.
func addTree(w *fsnotify.Watcher, root string) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil // removed while walking
			}
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if p != root && staticfile.Skip(d.Name()) {
			return filepath.SkipDir
		}
		return w.Add(p)
	})
}

// under reports name relative to root when name is root or below it.
func under(root, name string) (string, bool) {
	rel, err := filepath.Rel(root, name)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

// treeSkipped reports whether any element of rel is a skipped (hidden or
// editor temp) name.
func treeSkipped(rel string) bool {
	if rel == "." {
		return false
	}
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if staticfile.Skip(seg) {
			return true
		}
	}
	return false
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
