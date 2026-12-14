package staticfile

import (
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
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
}

func NewServer(gateway *pgxpool.Pool) *Server {
	return &Server{pool: gateway, scopes: map[scopeKey]*scope{}, lru: list.New(), items: map[contentKey]*list.Element{}}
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
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "listen apx_static_changed"); err != nil {
		return err
	}
	// Anything cached before LISTEN may have missed a notification.
	s.invalidateAll()
	for {
		n, err := conn.Conn().WaitForNotification(ctx)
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
	id, err := strconv.Atoi(r.PathValue("app"))
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	s.serve(w, r, id)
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

func (s *Server) serve(w http.ResponseWriter, r *http.Request, appID int) {
	p := r.PathValue("path")
	if CheckPath(p) != nil {
		http.NotFound(w, r)
		return
	}
	ws := r.PathValue("ws")
	sc, err := s.scope(r.Context(), ws, appID)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		http.NotFound(w, r)
		return
	}
	m, ok := sc.metas[p]
	if !ok {
		http.NotFound(w, r)
		return
	}
	data, sum, err := s.content(r.Context(), sc.wsID, appID, m)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", contentType(m.Mime))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("ETag", `"`+hex.EncodeToString(sum[:])+`"`)
	if r.PathValue("ver") == "v"+sc.ver {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}

// content returns a file's bytes (from the LRU or the database) and their
// SHA-256. Only bytes matching the cached metadata are cached.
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
