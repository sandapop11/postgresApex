// Package files stores uploaded files on disk with metadata in apx.file.
package files

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"apx/internal/auth"
	"apx/internal/meta"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxSize is the largest accepted upload.
const MaxSize = 20 << 20

// ErrTooLarge is returned by Save for uploads over MaxSize.
var ErrTooLarge = errors.New("file too large (max 20 MB)")

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// FileMeta describes a stored file.
type FileMeta struct {
	ID       string
	Filename string
	Mime     string
	Size     int64
}

type Store struct {
	pool *pgxpool.Pool
	dir  string
}

func NewStore(gateway *pgxpool.Pool, dir string) *Store {
	return &Store{pool: gateway, dir: dir}
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

// Save stores r (at most MaxSize bytes) for the session's workspace and
// returns the file id; filename is reduced to its base name ("file" if
// nothing is left). The bytes live at <dir>/<workspace>/<yyyy>/<mm>/<id>.
func (st *Store) Save(ctx context.Context, s *auth.Session, filename, mime string, r io.Reader) (string, error) {
	filename = cleanName(filename)
	var wsID int64
	if err := st.pool.QueryRow(ctx, `select id from apx.workspace where name = $1`, s.Workspace).Scan(&wsID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", meta.ErrNotFound
		}
		return "", err
	}
	id, err := newUUID()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	key := fmt.Sprintf("%s/%04d/%02d/%s", s.Workspace, now.Year(), int(now.Month()), id)
	path := filepath.Join(st.dir, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(r, MaxSize+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > MaxSize {
		err = ErrTooLarge
	}
	if err == nil {
		_, err = st.pool.Exec(ctx, `insert into apx.file(id, workspace_id, storage_key, filename, mime, size, created_by)
			values ($1, $2, $3, $4, $5, $6, $7)`, id, wsID, key, filename, mime, n, s.Username)
	}
	if err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return id, nil
}

// Open returns the file content. A file of another workspace, an unknown id
// or a malformed id is ErrNotFound. The caller closes the reader.
func (st *Store) Open(ctx context.Context, s *auth.Session, id string) (io.ReadCloser, FileMeta, error) {
	fm := FileMeta{ID: id}
	if !uuidRe.MatchString(id) {
		return nil, fm, meta.ErrNotFound
	}
	var key string
	err := st.pool.QueryRow(ctx, `select f.storage_key, f.filename, f.mime, f.size
		from apx.file f join apx.workspace w on w.id = f.workspace_id
		where f.id = $1 and w.name = $2`, id, s.Workspace).Scan(&key, &fm.Filename, &fm.Mime, &fm.Size)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fm, meta.ErrNotFound
	}
	if err != nil {
		return nil, fm, err
	}
	f, err := os.Open(filepath.Join(st.dir, filepath.FromSlash(key)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fm, meta.ErrNotFound
	}
	if err != nil {
		return nil, fm, err
	}
	return f, fm, nil
}

// cleanName is the base name of an uploaded file name (either slash style),
// or "file" when nothing usable is left ("", ".", "..", "/").
func cleanName(name string) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	switch name {
	case "", ".", "..", "/":
		return "file"
	}
	return name
}
