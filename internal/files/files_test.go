package files_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"apx/internal/auth"
	"apx/internal/db/testdb"
	"apx/internal/files"
	"apx/internal/meta"
	"apx/internal/workspace"
)

// session creates a workspace with one user and logs in.
func session(t *testing.T, tdb *testdb.DB) *auth.Session {
	t.Helper()
	ctx := context.Background()
	ws, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := auth.HashPassword("pw")
	if _, err := tdb.Admin.Exec(ctx, `insert into apx.app_user(workspace_id, username, password_hash) values ($1, 'u', $2)`,
		ws.ID, hash); err != nil {
		t.Fatal(err)
	}
	_, s, err := auth.NewService(tdb.Gateway, tdb.WS).Login(ctx, ws.Name, "u", "pw", netip.MustParseAddr("127.0.0.1"), http.Header{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSaveOpen(t *testing.T) {
	tdb := testdb.New(t)
	a, b := session(t, tdb), session(t, tdb)
	dir := t.TempDir()
	st := files.NewStore(tdb.Gateway, dir)
	ctx := context.Background()

	data := []byte("\x89PNG fake image bytes")
	id, err := st.Save(ctx, a, "photo.png", "image/png", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	rc, fm, err := st.Open(ctx, a, id)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(got, data) || fm.Filename != "photo.png" || fm.Mime != "image/png" || fm.Size != int64(len(data)) {
		t.Fatalf("got %q meta %+v", got, fm)
	}
	// stored under <dir>/<workspace>/<yyyy>/<mm>/<uuid>
	matches, _ := filepath.Glob(filepath.Join(dir, a.Workspace, "*", "*", id))
	if len(matches) != 1 {
		t.Fatalf("storage layout: %v", matches)
	}

	if _, _, err := st.Open(ctx, b, id); !errors.Is(err, meta.ErrNotFound) {
		t.Fatalf("other workspace: %v", err)
	}
	for _, bad := range []string{"not-a-uuid", "../../etc/passwd", "00000000-0000-0000-0000-000000000000"} {
		if _, _, err := st.Open(ctx, a, bad); !errors.Is(err, meta.ErrNotFound) {
			t.Fatalf("open %q: %v", bad, err)
		}
	}
}

func TestSaveTooLarge(t *testing.T) {
	tdb := testdb.New(t)
	a := session(t, tdb)
	dir := t.TempDir()
	st := files.NewStore(tdb.Gateway, dir)
	big := strings.NewReader(strings.Repeat("x", 21<<20))
	if _, err := st.Save(context.Background(), a, "big.bin", "application/octet-stream", big); !errors.Is(err, files.ErrTooLarge) {
		t.Fatalf("21 MB: %v", err)
	}
	var n int
	_ = tdb.Admin.QueryRow(context.Background(), "select count(*) from apx.file").Scan(&n)
	left := 0
	_ = filepath.Walk(dir, func(_ string, fi os.FileInfo, _ error) error {
		if fi != nil && !fi.IsDir() {
			left++
		}
		return nil
	})
	if n != 0 || left != 0 {
		t.Fatalf("rows %d files left %d", n, left)
	}
}

// Minor: an empty or dot-only upload filename is stored as "file".
func TestSaveEmptyFilename(t *testing.T) {
	tdb := testdb.New(t)
	a := session(t, tdb)
	st := files.NewStore(tdb.Gateway, t.TempDir())
	ctx := context.Background()
	for _, name := range []string{"", ".", "..", "/", `\`} {
		id, err := st.Save(ctx, a, name, "text/plain", strings.NewReader("x"))
		if err != nil {
			t.Fatal(err)
		}
		rc, fm, err := st.Open(ctx, a, id)
		if err != nil {
			t.Fatal(err)
		}
		rc.Close()
		if fm.Filename != "file" {
			t.Errorf("filename %q stored as %q", name, fm.Filename)
		}
	}
}
