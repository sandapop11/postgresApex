package staticfile

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"apx/internal/db/testdb"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// dbServer is a Server (without a change listener) on a fresh database
// holding workspace "demo", and an HTTP server routing its workspace files.
func dbServer(t *testing.T, files ...File) (*testdb.DB, *Server, *httptest.Server, int64) {
	t.Helper()
	ctx := context.Background()
	tdb := testdb.New(t)
	var wsID int64
	if err := tdb.Admin.QueryRow(ctx,
		"insert into apx.workspace(name, schema_name) values ('demo', 'ws_demo') returning id").Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(ctx, tdb.Admin, func(tx pgx.Tx) error { return Replace(ctx, tx, wsID, 0, files) }); err != nil {
		t.Fatal(err)
	}
	s := NewServer(tdb.Gateway)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /static/w/{ws}/files/{ver}/{path...}", s.ServeWorkspace)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return tdb, s, srv, wsID
}

func mustNew(t *testing.T, p string, data []byte) File {
	t.Helper()
	f, err := New(p, data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func setContent(t *testing.T, tdb *testdb.DB, wsID int64, p string, data []byte) {
	t.Helper()
	sum := sha256.Sum256(data)
	if _, err := tdb.Admin.Exec(context.Background(), `update apx.static_file set content = $3, sha256 = $4, size = $5
		where workspace_id = $1 and app_id is null and path = $2`, wsID, p, data, sum[:], len(data)); err != nil {
		t.Fatal(err)
	}
}

// Bytes that no longer match the cached metadata (a change whose
// notification has not arrived yet) are served with no-cache and not cached.
func TestServeStaleCacheMismatchedBytes(t *testing.T) {
	tdb, s, srv, wsID := dbServer(t, mustNew(t, "a.css", []byte("a{}")))
	b, err := s.Bases(context.Background(), "demo", 0)
	if err != nil {
		t.Fatal(err)
	}
	setContent(t, tdb, wsID, "a.css", []byte("b{}")) // metadata cache still says a{}
	res, err := http.Get(srv.URL + b.Workspace + "a.css")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	sum := sha256.Sum256([]byte("b{}"))
	if res.StatusCode != 200 || string(body) != "b{}" {
		t.Fatalf("status %d body %q", res.StatusCode, body)
	}
	if cc := res.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control %q, want no-cache", cc)
	}
	if et := res.Header.Get("ETag"); et != `"`+hex.EncodeToString(sum[:])+`"` {
		t.Errorf("ETag %q is not the served bytes' hash", et)
	}
	s.mu.Lock()
	n := len(s.items)
	s.mu.Unlock()
	if n != 0 {
		t.Errorf("%d content entries cached, want 0", n)
	}
}

func bigData(n int, seed byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7) + seed
	}
	return b
}

func getBig(t *testing.T, url string) (*http.Response, []byte, error) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	return res, body, err
}

func TestStreamLargeFileByteIdentical(t *testing.T) {
	big := bigData(3*maxCachedFile+123, 0)
	_, s, srv, _ := dbServer(t, mustNew(t, "big.js", big))
	b, _ := s.Bases(context.Background(), "demo", 0)
	res, body, err := getBig(t, srv.URL+b.Workspace+"big.js")
	if err != nil || res.StatusCode != 200 || !bytes.Equal(body, big) || res.ContentLength != int64(len(big)) {
		t.Fatalf("status %d, %d bytes, cl %d, %v", res.StatusCode, len(body), res.ContentLength, err)
	}
}

// A file changed while it is streamed ends the response early (the client
// sees a body shorter than Content-Length) instead of mixing old and new bytes.
func TestStreamStopsWhenFileChanges(t *testing.T) {
	big := bigData(3*maxCachedFile+123, 0)
	tdb, s, srv, wsID := dbServer(t, mustNew(t, "big.js", big))
	b, _ := s.Bases(context.Background(), "demo", 0)
	chunks := 0
	s.afterChunk = func() {
		chunks++
		if chunks == 1 {
			setContent(t, tdb, wsID, "big.js", bigData(3*maxCachedFile+123, 1))
		}
	}
	res, body, err := getBig(t, srv.URL+b.Workspace+"big.js")
	if res.StatusCode != 200 || res.ContentLength != int64(len(big)) {
		t.Fatalf("status %d cl %d", res.StatusCode, res.ContentLength)
	}
	if err == nil || len(body) != maxCachedFile {
		t.Fatalf("got %d bytes, err %v; want %d bytes and a truncated body", len(body), err, maxCachedFile)
	}
	if !bytes.Equal(body, big[:maxCachedFile]) {
		t.Fatal("first chunk is not the old file's")
	}
	if chunks != 1 {
		t.Fatalf("%d chunks written, want 1", chunks)
	}
}

// At most maxStreams large files stream at once; another waits for a slot.
func TestStreamConcurrencyCapped(t *testing.T) {
	big := bigData(maxCachedFile+1, 0)
	_, s, srv, _ := dbServer(t, mustNew(t, "big.js", big))
	b, _ := s.Bases(context.Background(), "demo", 0)
	for i := 0; i < maxStreams; i++ {
		s.streams <- struct{}{}
	}
	done := make(chan []byte, 1)
	go func() {
		_, body, _ := getBig(t, srv.URL+b.Workspace+"big.js")
		done <- body
	}()
	select {
	case <-done:
		t.Fatal("stream ran with all slots taken")
	case <-time.After(300 * time.Millisecond):
	}
	<-s.streams
	select {
	case body := <-done:
		if !bytes.Equal(body, big) {
			t.Fatalf("%d bytes", len(body))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("stream did not run after a slot was freed")
	}

	// A waiting request whose client goes away gives up without a slot.
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+b.Workspace+"big.js", nil)
	for len(s.streams) < maxStreams { // the test still holds maxStreams-1 slots
		s.streams <- struct{}{}
	}
	errc := make(chan error, 1)
	go func() {
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			res.Body.Close()
		}
		errc <- err
	}()
	time.Sleep(100 * time.Millisecond)
	cancel()
	if err := <-errc; err == nil {
		t.Fatal("cancelled request succeeded")
	}
	if len(s.streams) != maxStreams {
		t.Fatalf("%d slots taken, want %d", len(s.streams), maxStreams)
	}
}

// Listen uses its own connection: with a one-connection pool, requests
// still get a connection while the listener waits.
func TestListenDoesNotHoldPoolConn(t *testing.T) {
	tdb, _, _, wsID := dbServer(t, mustNew(t, "a.css", []byte("a{}")))
	cfg, err := pgxpool.ParseConfig(tdb.GatewayDSN)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := NewServer(pool)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Listen(ctx)
	time.Sleep(300 * time.Millisecond) // let Listen start waiting
	qctx, qcancel := context.WithTimeout(ctx, 3*time.Second)
	defer qcancel()
	var one int
	if err := pool.QueryRow(qctx, "select 1").Scan(&one); err != nil {
		t.Fatalf("pool starved by the listener: %v", err)
	}
	// Notifications still invalidate.
	old, _ := s.Bases(ctx, "demo", 0)
	setContent(t, tdb, wsID, "a.css", []byte("b{}"))
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if b, _ := s.Bases(ctx, "demo", 0); b != old {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("not invalidated by the notification")
}
