package httpapi_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"apx/internal/httpapi"
)

func TestDevEventsOnlyInDevMode(t *testing.T) {
	for name, d := range map[string]httpapi.Deps{
		"not dev":      {DevEvents: httpapi.NewDevEvents()},
		"dev, no hub":  {Dev: true},
		"neither flag": {},
	} {
		srv := httptest.NewServer(httpapi.New(d))
		res, err := http.Get(srv.URL + "/api/dev/events")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		srv.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", name, res.StatusCode)
		}
	}
}

func TestDevEventsStream(t *testing.T) {
	hub := httpapi.NewDevEvents()
	srv := httptest.NewServer(httpapi.New(httpapi.Deps{Dev: true, DevEvents: hub}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/dev/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("status %d type %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	r := bufio.NewReader(res.Body)
	// readEvent returns the next event block (lines up to a blank line).
	readEvent := func() string {
		t.Helper()
		var lines []string
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				t.Fatalf("read: %v (so far %q)", err, lines)
			}
			line = strings.TrimRight(line, "\n")
			if line == "" {
				return strings.Join(lines, "\n")
			}
			lines = append(lines, line)
		}
	}
	// The stream opens with a comment once the client is subscribed.
	if got := readEvent(); !strings.HasPrefix(got, ":") {
		t.Fatalf("first block %q", got)
	}

	hub.Publish("reload", "100")
	if got := readEvent(); got != "event: reload\ndata: 100" {
		t.Fatalf("reload block %q", got)
	}
	hub.Publish("error", "pages/p1.yaml: line 3\nfield foo not found")
	if got := readEvent(); got != "event: error\ndata: pages/p1.yaml: line 3\ndata: field foo not found" {
		t.Fatalf("error block %q", got)
	}
}

// A subscriber that never reads must not block publishers.
func TestDevEventsPublishNeverBlocks(t *testing.T) {
	hub := httpapi.NewDevEvents()
	srv := httptest.NewServer(httpapi.New(httpapi.Deps{Dev: true, DevEvents: hub}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/dev/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	done := make(chan struct{})
	go func() {
		for range 10000 {
			hub.Publish("reload", strings.Repeat("x", 100))
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Publish blocked on a slow subscriber")
	}
}

// /me tells the SPA whether the server streams dev events (apx dev).
func TestMeReportsDevEvents(t *testing.T) {
	for _, hub := range []*httpapi.DevEvents{nil, httpapi.NewDevEvents()} {
		e := newEnvWith(t, hub)
		ws := e.workspaceWithUser("alice", "pw")
		c := e.login(ws.Name, "alice", "pw")
		res := e.do("GET", "/api/w/"+ws.Name+"/me", "", c, false)
		var me map[string]any
		if err := json.NewDecoder(res.Body).Decode(&me); err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if got, want := me["dev_events"] == true, hub != nil; got != want {
			t.Errorf("hub %v: me %v", hub != nil, me)
		}
	}
}
