package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"apx/internal/db/testdb"
	"apx/internal/workspace"
)

// devLog records dev hook calls in order.
type devLog struct {
	mu    sync.Mutex
	calls []string
}

func (l *devLog) add(s string)                  { l.mu.Lock(); l.calls = append(l.calls, s); l.mu.Unlock() }
func (l *devLog) Invalidate(id int)             { l.add(fmt.Sprintf("cache %d", id)) }
func (l *devLog) InvalidateWorkspace(ws string) { l.add("static " + ws) }
func (l *devLog) Publish(event, data string)    { l.add("publish " + event) }
func (l *devLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.calls, "; ")
}
func (l *devLog) reset() { l.mu.Lock(); l.calls = nil; l.mu.Unlock() }

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
}

// The static cache of the workspace is dropped before "reload" is published,
// for app and workspace-files imports; a workspace files import re-runs a
// failed app import so it recovers once the referenced file exists.
func TestDevHooksInvalidateBeforeReloadAndRecover(t *testing.T) {
	ctx := context.Background()
	tdb := testdb.New(t)
	ws, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	appDir := filepath.Join(t.TempDir(), "app")
	copyDir(t, "../../internal/runtime/testdata/app", appDir)
	filesDir := t.TempDir()
	log := &devLog{}
	d, fd := devDirs(ctx, ws.Name, appDir, filesDir, tdb.Admin, log, log, log)

	if err := d.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	if got, want := log.String(), "cache 100; static "+ws.Name+"; publish reload"; got != want {
		t.Fatalf("app import: %q, want %q", got, want)
	}

	// The app now needs a workspace file that does not exist yet: import fails.
	app, _ := os.ReadFile(filepath.Join(appDir, "app.yaml"))
	os.WriteFile(filepath.Join(appDir, "app.yaml"), append([]byte("css_files:\n  - \"#WORKSPACE_FILES#brand.css\"\n"), app...), 0o644)
	log.reset()
	if err := d.Reimport(ctx); err == nil {
		t.Fatal("app import with a missing workspace file succeeded")
	}
	if got := log.String(); got != "publish error" {
		t.Fatalf("failed import: %q", got)
	}

	// The workspace file appears: its import also re-runs the app import.
	os.WriteFile(filepath.Join(filesDir, "brand.css"), []byte("b{}"), 0o644)
	log.reset()
	if err := fd.Reimport(ctx); err != nil {
		t.Fatal(err)
	}
	want := "static " + ws.Name + "; publish reload; cache 100; static " + ws.Name + "; publish reload"
	if got := log.String(); got != want {
		t.Fatalf("files import: %q, want %q", got, want)
	}
	var css string
	if err := tdb.Admin.QueryRow(ctx, "select css_files::text from apx.app where id = 100").Scan(&css); err != nil || !strings.Contains(css, "brand.css") {
		t.Fatalf("app not re-imported: %q %v", css, err)
	}
}
