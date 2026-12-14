package staticfile

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"

	"apx/internal/meta"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Counts says how a Replace changed a scope.
type Counts struct{ Added, Changed, Deleted int }

// Replace makes the scope (appID == 0: workspace scope) hold exactly files.
// Paths not in files are deleted; only rows whose sha256 differs are written,
// unchanged bytes are never sent.
func Replace(ctx context.Context, tx pgx.Tx, wsID int64, appID int, files []File) error {
	_, err := replace(ctx, tx, wsID, appID, files)
	return err
}

func replace(ctx context.Context, tx pgx.Tx, wsID int64, appID int, files []File) (Counts, error) {
	var c Counts
	rows, err := tx.Query(ctx, `select path, sha256 from apx.static_file
		where workspace_id = $1 and coalesce(app_id, 0) = $2`, wsID, appID)
	if err != nil {
		return c, err
	}
	have := map[string][]byte{}
	for rows.Next() {
		var p string
		var h []byte
		if err := rows.Scan(&p, &h); err != nil {
			rows.Close()
			return c, err
		}
		have[p] = h
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return c, err
	}
	want := make(map[string]bool, len(files))
	for _, f := range files {
		if err := CheckPath(f.Path); err != nil {
			return c, err
		}
		want[f.Path] = true
	}
	var gone []string
	for p := range have {
		if !want[p] {
			gone = append(gone, p)
		}
	}
	sort.Strings(gone)
	c.Deleted = len(gone)
	if len(gone) > 0 {
		if _, err := tx.Exec(ctx, `delete from apx.static_file
			where workspace_id = $1 and coalesce(app_id, 0) = $2 and path = any($3)`, wsID, appID, gone); err != nil {
			return c, err
		}
	}
	for _, f := range files {
		h, ok := have[f.Path]
		if ok && bytes.Equal(h, f.SHA256[:]) {
			continue
		}
		if ok {
			c.Changed++
		} else {
			c.Added++
		}
		if _, err := tx.Exec(ctx, `insert into apx.static_file(workspace_id, app_id, path, mime, size, sha256, content)
			values ($1, nullif($2::int, 0), $3, $4, $5, $6, $7)
			on conflict (workspace_id, coalesce(app_id, 0), path) do update
			set mime = excluded.mime, size = excluded.size, sha256 = excluded.sha256,
				content = excluded.content, updated_at = now()`,
			wsID, appID, f.Path, f.Mime, int64(len(f.Data)), f.SHA256[:], f.Data); err != nil {
			return c, fmt.Errorf("static file %s: %w", f.Path, err)
		}
	}
	return c, nil
}

func to32(b []byte) (h [32]byte) {
	copy(h[:], b)
	return h
}

// Metas lists the scope's files without content, sorted by path.
func Metas(ctx context.Context, q meta.Querier, wsID int64, appID int) ([]Meta, error) {
	rows, err := q.Query(ctx, `select path, mime, size, sha256 from apx.static_file
		where workspace_id = $1 and coalesce(app_id, 0) = $2 order by path`, wsID, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Meta
	for rows.Next() {
		var m Meta
		var h []byte
		if err := rows.Scan(&m.Path, &m.Mime, &m.Size, &h); err != nil {
			return nil, err
		}
		m.SHA256 = to32(h)
		out = append(out, m)
	}
	return out, rows.Err()
}

// Load returns the scope's files with content, sorted by path.
func Load(ctx context.Context, q meta.Querier, wsID int64, appID int) ([]File, error) {
	rows, err := q.Query(ctx, `select path, mime, sha256, content from apx.static_file
		where workspace_id = $1 and coalesce(app_id, 0) = $2 order by path`, wsID, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []File
	for rows.Next() {
		var f File
		var h []byte
		if err := rows.Scan(&f.Path, &f.Mime, &h, &f.Data); err != nil {
			return nil, err
		}
		f.SHA256 = to32(h)
		out = append(out, f)
	}
	return out, rows.Err()
}

// ImportWorkspace replaces the workspace-scope files in one transaction, then
// fails (rolling back) if any app of the workspace lists a #WORKSPACE_FILES#
// entry in css_files/js_files naming a path that is no longer present.
func ImportWorkspace(ctx context.Context, admin *pgxpool.Pool, workspace string, files []File) error {
	_, err := ImportWorkspaceCounts(ctx, admin, workspace, files)
	return err
}

// ImportWorkspaceCounts is ImportWorkspace, also saying how many files were
// added, changed and deleted (zero Counts on failure).
func ImportWorkspaceCounts(ctx context.Context, admin *pgxpool.Pool, workspace string, files []File) (Counts, error) {
	var c Counts
	err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		var wsID int64
		if err := tx.QueryRow(ctx, "select id from apx.workspace where name = $1", workspace).Scan(&wsID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("workspace %q does not exist", workspace)
			}
			return err
		}
		var err error
		if c, err = replace(ctx, tx, wsID, 0, files); err != nil {
			return err
		}
		have := make(map[string]bool, len(files))
		for _, f := range files {
			have[f.Path] = true
		}
		return checkWorkspaceRefs(ctx, tx, wsID, have)
	})
	if err != nil {
		return Counts{}, err
	}
	return c, nil
}

func checkWorkspaceRefs(ctx context.Context, tx pgx.Tx, wsID int64, have map[string]bool) error {
	type lists struct{ css, js []string }
	check := func(where string, appID int, l lists) error {
		for _, kl := range []struct {
			key  string
			list []string
		}{{"css_files", l.css}, {"js_files", l.js}} {
			key := kl.key
			for i, e := range kl.list {
				r, err := ParseRef(e)
				if err != nil || r.Scope != "workspace" || have[r.Path] {
					continue
				}
				return fmt.Errorf("app %d: %s: %s[%d]: %s: no such workspace file", appID, where, key, i, e)
			}
		}
		return nil
	}
	rows, err := tx.Query(ctx, `select id, css_files, js_files from apx.app where workspace_id = $1 order by id`, wsID)
	if err != nil {
		return err
	}
	type appL struct {
		id int
		l  lists
	}
	var apps []appL
	for rows.Next() {
		var a appL
		if err := rows.Scan(&a.id, &a.l.css, &a.l.js); err != nil {
			rows.Close()
			return err
		}
		apps = append(apps, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, a := range apps {
		if err := check("app.yaml", a.id, a.l); err != nil {
			return err
		}
	}
	rows, err = tx.Query(ctx, `select p.app_id, p.page_no, p.css_files, p.js_files
		from apx.page p join apx.app a on a.id = p.app_id
		where a.workspace_id = $1 order by p.app_id, p.page_no`, wsID)
	if err != nil {
		return err
	}
	type pageL struct {
		app, no int
		l       lists
	}
	var pages []pageL
	for rows.Next() {
		var p pageL
		if err := rows.Scan(&p.app, &p.no, &p.l.css, &p.l.js); err != nil {
			rows.Close()
			return err
		}
		pages = append(pages, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range pages {
		if err := check(fmt.Sprintf("page %d", p.no), p.app, p.l); err != nil {
			return err
		}
	}
	return nil
}

// ExportWorkspace writes the workspace-scope files to dir, which must not
// exist or be an empty directory: exporting never overwrites or removes
// anything already there.
func ExportWorkspace(ctx context.Context, q meta.Querier, workspace, dir string) error {
	if err := checkEmptyDir(dir); err != nil {
		return err
	}
	rows, err := q.Query(ctx, "select id from apx.workspace where name = $1", workspace)
	if err != nil {
		return err
	}
	wsID, err := pgx.CollectOneRow(rows, pgx.RowTo[int64])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("workspace %q does not exist", workspace)
		}
		return err
	}
	files, err := Load(ctx, q, wsID, 0)
	if err != nil {
		return err
	}
	return WriteDir(dir, files)
}

// checkEmptyDir accepts a missing path or an empty directory.
func checkEmptyDir(dir string) error {
	st, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(ents) > 0 {
		return fmt.Errorf("%s is not empty: export only into a new or empty directory", dir)
	}
	return nil
}
