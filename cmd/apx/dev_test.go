package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestReadPassword(t *testing.T) {
	for in, want := range map[string]string{
		"secret\n":             "secret",
		"secret\r\n":           "secret",
		"secret":               "secret",
		"\ufeffsecret\r\n":     "secret", // PowerShell 5.1 pipe with a UTF-8 BOM
		"pa ss  \r\n":          "pa ss  ",
		"first\nsecond\n":      "first",
		"\ufeff\r\n":           "",
		"":                     "",
		"\ufeff\ufeffsecret\n": "\ufeffsecret", // only one BOM is an encoding artifact
	} {
		got, err := readPassword(strings.NewReader(in))
		if want == "" {
			if err == nil {
				t.Errorf("%q: no error (got %q)", in, got)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, err, want)
		}
	}
}

// waitFor polls cond for up to 5 s.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestWatchDirDebounces(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int32
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- watchDir(ctx, dir, 200*time.Millisecond, ready, func() { calls.Add(1) }) }()
	select {
	case <-ready:
	case err := <-done:
		t.Fatal(err)
	}

	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A burst of YAML writes in app/ and pages/ is one import.
	write("app.yaml", "id: 1\n")
	write("pages/p00001-home.yaml", "no: 1\n")
	write("pages/p00001-home.yaml", "no: 1\ntitle: x\n")
	waitFor(t, "first import", func() bool { return calls.Load() >= 1 })
	time.Sleep(500 * time.Millisecond)
	if n := calls.Load(); n != 1 {
		t.Fatalf("burst gave %d imports, want 1", n)
	}

	// Files that are not YAML (editor swap files, notes) are ignored.
	write("pages/.p00001-home.yaml.swp", "x")
	write("notes.txt", "x")
	time.Sleep(500 * time.Millisecond)
	if n := calls.Load(); n != 1 {
		t.Fatalf("non-YAML writes gave %d imports, want 1", n)
	}

	write("pages/p00002-new.yml", "no: 2\n")
	waitFor(t, "second import", func() bool { return calls.Load() == 2 })

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("watchDir did not stop")
	}
}

// pages/ created after the watch starts is picked up.
func TestWatchDirNewPagesDir(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int32
	ready := make(chan struct{})
	go func() { _ = watchDir(ctx, dir, 100*time.Millisecond, ready, func() { calls.Add(1) }) }()
	<-ready
	if err := os.Mkdir(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "import after mkdir", func() bool { return calls.Load() >= 1 })
	time.Sleep(300 * time.Millisecond)
	before := calls.Load()
	if err := os.WriteFile(filepath.Join(dir, "pages", "p00001-a.yaml"), []byte("no: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "import after page write", func() bool { return calls.Load() > before })
}

// apx dev listens on loopback unless APX_LISTEN says otherwise.
func TestDevListen(t *testing.T) {
	if got := devListen(""); got != "127.0.0.1:8080" {
		t.Fatalf("default: %q", got)
	}
	if got := devListen(":9090"); got != ":9090" {
		t.Fatalf("explicit: %q", got)
	}
}

// A watcher that cannot start is an error (apx dev exits), not a log line.
func TestStartWatchFails(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := startWatch(ctx, filepath.Join(t.TempDir(), "missing"), time.Millisecond, func() {}); err == nil {
		t.Fatal("startWatch on a missing directory: no error")
	}
	if err := startWatch(ctx, t.TempDir(), time.Millisecond, func() {}); err != nil {
		t.Fatalf("startWatch: %v", err)
	}
}

// A directory created under static/ after the watch started is watched too.
func TestWatchStaticSubdir(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "static"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int32
	ready := make(chan struct{})
	go func() { _ = watchDir(ctx, dir, 150*time.Millisecond, ready, func() { calls.Add(1) }) }()
	<-ready
	if err := os.MkdirAll(filepath.Join(dir, "static", "new"), 0o755); err != nil {
		t.Fatal(err)
	}
	time.Sleep(400 * time.Millisecond) // let the watcher add the subdir
	before := calls.Load()
	if err := os.WriteFile(filepath.Join(dir, "static", "new", "x.css"), []byte("a{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "import after static write", func() bool { return calls.Load() > before })
	time.Sleep(400 * time.Millisecond)
	if n := calls.Load(); n != before+1 {
		t.Fatalf("calls = %d, want %d", n, before+1)
	}
	// Skipped names do not trigger.
	for _, n := range []string{".x.css.swp", "~$logo.png", "logo.png~", ".DS_Store"} {
		if err := os.WriteFile(filepath.Join(dir, "static", "new", n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(500 * time.Millisecond)
	if n := calls.Load(); n != before+1 {
		t.Fatalf("temp files triggered: calls = %d", n)
	}
}

// Files in the watched workspace files directory trigger too.
func TestWatchFilesDir(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int32
	ready := make(chan struct{})
	go func() { _ = watchTree(ctx, dir, 100*time.Millisecond, ready, func() { calls.Add(1) }) }()
	<-ready
	if err := os.WriteFile(filepath.Join(dir, "a.css"), []byte("a{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "import after write", func() bool { return calls.Load() >= 1 })
}
