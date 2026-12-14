package staticfile

import (
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxCachedFile  = 1 << 20  // files larger than this are read from the DB per request
	maxCachedBytes = 64 << 20 // total size of the content LRU
	maxStreams     = 4        // large files streamed at once; more requests wait
)

// ErrNotFound is returned for an unknown workspace, or an app that is not in it.
var ErrNotFound = errors.New("static: not found")

type scopeKey struct {
	ws  string
	app int // 0 = workspace scope
}

type scope struct {
	wsID  int64
	metas map[string]Meta
	ver   string
}

type contentKey struct {
	wsID int64
	app  int
	path string
	sha  [32]byte
}

type contentEntry struct {
	key  contentKey
	data []byte
}

// Server serves static files publicly (no session). Per-scope metadata and a
// byte-bounded content LRU are cached; the apx_static_changed notification
// drops everything cached for the changed workspace.
type Server struct {
	pool *pgxpool.Pool

	mu     sync.Mutex
	scopes map[scopeKey]*scope
	lru    *list.List // of *contentEntry, front = most recent
	items  map[contentKey]*list.Element
	bytes  int
	gen    uint64 // bumped on every invalidation; stale loads are not stored

	streams    chan struct{} // one token per large file being streamed
	afterChunk func()        // test hook: runs after each streamed chunk
}

func NewServer(gateway *pgxpool.Pool) *Server {
	return &Server{pool: gateway, scopes: map[scopeKey]*scope{}, lru: list.New(), items: map[contentKey]*list.Element{},
		streams: make(chan struct{}, maxStreams)}
}

// Invalidate drops all cached state of one workspace.
func (s *Server) Invalidate(wsID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gen++
	for k, sc := range s.scopes {
		if sc.wsID == wsID {
			delete(s.scopes, k)
		}
	}
	for k, el := range s.items {
		if k.wsID == wsID {
			s.removeLocked(el)
		}
	}
}

// InvalidateWorkspace drops all cached state of the workspace named name,
// synchronously (apx dev calls it before telling browsers to reload, as the
// change notification arrives asynchronously).
func (s *Server) InvalidateWorkspace(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gen++
	ids := map[int64]bool{}
	for k, sc := range s.scopes {
		if k.ws == name {
			ids[sc.wsID] = true
			delete(s.scopes, k)
		}
	}
	for k, el := range s.items {
		if ids[k.wsID] {
			s.removeLocked(el)
		}
	}
}

func (s *Server) invalidateAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gen++
	s.scopes = map[scopeKey]*scope{}
	s.lru.Init()
	s.items = map[contentKey]*list.Element{}
	s.bytes = 0
}

func (s *Server) removeLocked(el *list.Element) {
	e := s.lru.Remove(el).(*contentEntry)
	delete(s.items, e.key)
	s.bytes -= len(e.data)
}

// Listen blocks, invalidating workspaces as change notifications arrive,
// until ctx ends or the connection fails.
func (s *Server) Listen(ctx context.Context) error {
	// A dedicated connection: LISTEN must not hold one of the pool's
	// connections, which serve requests.
	conn, err := pgx.ConnectConfig(ctx, s.pool.Config().ConnConfig.Copy())
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(ctx, "listen apx_static_changed"); err != nil {
		return err
	}
	// Anything cached before LISTEN may have missed a notification.
	s.invalidateAll()
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if id, err := strconv.ParseInt(n.Payload, 10, 64); err == nil {
			s.Invalidate(id)
		} else {
			s.invalidateAll()
		}
	}
}

// scope returns the (cached) file list of a scope, checking that an app
// belongs to the workspace.
func (s *Server) scope(ctx context.Context, workspace string, appID int) (*scope, error) {
	k := scopeKey{workspace, appID}
	s.mu.Lock()
	sc, ok := s.scopes[k]
	gen := s.gen
	s.mu.Unlock()
	if ok {
		return sc, nil
	}
	var wsID int64
	var err error
	if appID == 0 {
		err = s.pool.QueryRow(ctx, `select id from apx.workspace where name = $1`, workspace).Scan(&wsID)
	} else {
		err = s.pool.QueryRow(ctx, `select w.id from apx.workspace w join apx.app a on a.workspace_id = w.id
			where w.name = $1 and a.id = $2`, workspace, appID).Scan(&wsID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ms, err := Metas(ctx, s.pool, wsID, appID)
	if err != nil {
		return nil, err
	}
	sc = &scope{wsID: wsID, metas: make(map[string]Meta, len(ms)), ver: Version(ms)}
	for _, m := range ms {
		sc.metas[m.Path] = m
	}
	s.mu.Lock()
	if s.gen == gen {
		s.scopes[k] = sc
	}
	s.mu.Unlock()
	return sc, nil
}

// Bases returns the current versioned base URLs for a workspace and,
// when appID > 0, one of its apps.
func (s *Server) Bases(ctx context.Context, workspace string, appID int) (Bases, error) {
	var b Bases
	w, err := s.scope(ctx, workspace, 0)
	if err != nil {
		return b, err
	}
	b.Workspace = WorkspaceBase(workspace, w.ver)
	if appID > 0 {
		a, err := s.scope(ctx, workspace, appID)
		if err != nil {
			return b, err
		}
		b.App = AppBase(workspace, appID, a.ver)
	}
	return b, nil
}

// ServeApp serves GET /static/w/{ws}/app/{app}/{ver}/{path...}.
func (s *Server) ServeApp(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.ParseInt(r.PathValue("app"), 10, 32)
	if err != nil || n <= 0 {
		http.NotFound(w, r)
		return
	}
	s.serve(w, r, int(n))
}

// ServeWorkspace serves GET /static/w/{ws}/files/{ver}/{path...}.
func (s *Server) ServeWorkspace(w http.ResponseWriter, r *http.Request) {
	s.serve(w, r, 0)
}

func contentType(mime string) string {
	if strings.HasPrefix(mime, "text/") || mime == "application/json" {
		return mime + "; charset=utf-8"
	}
	return mime
}

var workspaceNameRE = regexp.MustCompile(`^[a-z][a-z0-9_]{1,30}$`)

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("static file", "path", r.URL.Path, "err", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request, appID int) {
	p := r.PathValue("path")
	ws := r.PathValue("ws")
	if CheckPath(p) != nil || !workspaceNameRE.MatchString(ws) {
		http.NotFound(w, r)
		return
	}
	sc, err := s.scope(r.Context(), ws, appID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			http.NotFound(w, r)
		} else {
			s.fail(w, r, err)
		}
		return
	}
	m, ok := sc.metas[p]
	if !ok {
		http.NotFound(w, r)
		return
	}
	versioned := r.PathValue("ver") == "v"+sc.ver
	if m.Size > maxCachedFile {
		s.stream(w, r, sc.wsID, appID, m, versioned)
		return
	}
	data, sum, err := s.content(r.Context(), sc.wsID, appID, m)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
		} else {
			s.fail(w, r, err)
		}
		return
	}
	// Immutable only when the bytes are the ones the URL version was computed from.
	setHeaders(w, m.Mime, sum, versioned && sum == m.SHA256)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}

func setHeaders(w http.ResponseWriter, mime string, sum [32]byte, immutable bool) {
	h := w.Header()
	h.Set("Content-Type", contentType(mime))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("ETag", `"`+hex.EncodeToString(sum[:])+`"`)
	if immutable {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
}

func etagMatches(header, etag string) bool {
	for _, t := range strings.Split(header, ",") {
		t = strings.TrimPrefix(strings.TrimSpace(t), "W/")
		if t == "*" || t == etag {
			return true
		}
	}
	return false
}

// stream serves a large file from the database in 1 MiB chunks, never
// holding it whole in memory. Each chunk is its own short query (no
// connection is held while writing to a slow client) that only matches the
// bytes whose SHA-256 the headers announced: when the file changes
// mid-stream the response ends early, shorter than its Content-Length.
// At most maxStreams files stream at once; further requests wait for a slot.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, wsID int64, appID int, m Meta, versioned bool) {
	ctx := r.Context()
	var h []byte
	var size int64
	err := s.pool.QueryRow(ctx, `select sha256, size from apx.static_file
		where workspace_id = $1 and coalesce(app_id, 0) = $2 and path = $3`, wsID, appID, m.Path).Scan(&h, &size)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	sum := to32(h)
	setHeaders(w, m.Mime, sum, versioned && sum == m.SHA256)
	if etagMatches(r.Header.Get("If-None-Match"), w.Header().Get("ETag")) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	select {
	case s.streams <- struct{}{}:
		defer func() { <-s.streams }()
	case <-ctx.Done():
		return // client gone while waiting for a slot
	}
	w.WriteHeader(http.StatusOK)
	for off := int64(0); off < size; off += maxCachedFile {
		var chunk []byte
		err := s.pool.QueryRow(ctx, `select substring(content from $4::int for $5::int) from apx.static_file
			where workspace_id = $1 and coalesce(app_id, 0) = $2 and path = $3 and sha256 = $6`,
			wsID, appID, m.Path, off+1, maxCachedFile, h).Scan(&chunk)
		if errors.Is(err, pgx.ErrNoRows) {
			slog.Warn("static file changed while streamed; response truncated", "path", r.URL.Path, "sent", off, "size", size)
			return
		}
		if err != nil {
			slog.Error("static file stream", "path", r.URL.Path, "err", err)
			return // headers are sent; the short body tells the client
		}
		if _, err := w.Write(chunk); err != nil {
			return
		}
		if s.afterChunk != nil {
			s.afterChunk()
		}
	}
}

// content returns a small file's bytes (from the LRU or the database) and
// their SHA-256. Only bytes matching the cached metadata are cached.
func (s *Server) content(ctx context.Context, wsID int64, appID int, m Meta) ([]byte, [32]byte, error) {
	key := contentKey{wsID, appID, m.Path, m.SHA256}
	s.mu.Lock()
	if el, ok := s.items[key]; ok {
		s.lru.MoveToFront(el)
		data := el.Value.(*contentEntry).data
		s.mu.Unlock()
		return data, m.SHA256, nil
	}
	gen := s.gen
	s.mu.Unlock()

	var data []byte
	err := s.pool.QueryRow(ctx, `select content from apx.static_file
		where workspace_id = $1 and coalesce(app_id, 0) = $2 and path = $3`, wsID, appID, m.Path).Scan(&data)
	if err != nil {
		return nil, [32]byte{}, err
	}
	sum := sha256.Sum256(data)
	if sum == m.SHA256 && len(data) <= maxCachedFile {
		s.mu.Lock()
		if s.gen == gen {
			if _, dup := s.items[key]; !dup {
				s.items[key] = s.lru.PushFront(&contentEntry{key, data})
				s.bytes += len(data)
				for s.bytes > maxCachedBytes {
					s.removeLocked(s.lru.Back())
				}
			}
		}
		s.mu.Unlock()
	}
	return data, sum, nil
}
