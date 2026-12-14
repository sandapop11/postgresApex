// Command apx is the framework CLI and server.
//
//	apx migrate
//	apx workspace create <name>
//	apx import <workspace> <dir>
//	apx export <workspace> <appID> <dir>
//	apx user add <workspace> <username> [group ...]   (password read from stdin)
//	apx group grant <workspace> <group> <PERMISSION_KEY ...>
//	apx serve
//	apx dev <workspace> <dir> [--workspace-files <dir>]   (serve with APX_DEV=1, re-import on change)
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"apx/internal/auth"
	"apx/internal/builder"
	"apx/internal/config"
	"apx/internal/db"
	"apx/internal/files"
	"apx/internal/httpapi"
	"apx/internal/meta"
	"apx/internal/runtime"
	"apx/internal/staticfile"
	"apx/internal/workspace"
	"apx/internal/wstx"
	"apx/internal/yamlio"
	"apx/web"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const usage = `usage:
  apx migrate
  apx workspace create <name>
  apx import <workspace> <dir>
  apx export <workspace> <appID> <dir>
  apx files import <workspace> <dir>   (workspace static files; dir holds the files directly)
  apx files export <workspace> <dir>   (dir must be new or empty)
  apx user add <workspace> <username> [group ...]   (password from stdin)
  apx group grant <workspace> <group> <PERMISSION_KEY ...>
  apx serve
  apx dev <workspace> <dir> [--workspace-files <dir>]   (serve in dev mode, hot-reload the app in dir
                                and, with the flag, the workspace static files)`

func main() {
	if err := run(context.Background(), config.Load(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "apx:", err)
		os.Exit(1)
	}
}

var errUsage = errors.New(usage)

func run(ctx context.Context, cfg config.Config, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "migrate":
		if cfg.GatewayPassword == "" {
			return errors.New("APX_GATEWAY_PASSWORD must be set")
		}
		if err := db.Migrate(ctx, need(cfg.AdminDSN, "APX_ADMIN_DSN"), cfg.GatewayPassword); err != nil {
			return err
		}
		// Re-sync workspace login roles (password from APX_WORKSPACE_SECRET, no
		// apx_gateway membership) for workspaces created by older versions or
		// after a secret change.
		return withAdmin(ctx, cfg, func(admin *pgxpool.Pool) error {
			return workspace.SyncRoles(ctx, admin, cfg.WorkspaceSecret)
		})

	case "workspace":
		if len(args) != 3 || args[1] != "create" {
			return errUsage
		}
		return withAdmin(ctx, cfg, func(admin *pgxpool.Pool) error {
			if cfg.WorkspaceSecret == "" {
				return errors.New("APX_WORKSPACE_SECRET (or APX_GATEWAY_PASSWORD) must be set")
			}
			ws, err := workspace.Create(ctx, admin, args[2], cfg.WorkspaceSecret)
			if err == nil {
				fmt.Printf("workspace %s created (schema %s)\n", ws.Name, ws.Schema)
			}
			return err
		})

	case "import":
		if len(args) != 3 {
			return errUsage
		}
		return withAdmin(ctx, cfg, func(admin *pgxpool.Pool) error {
			id, err := yamlio.ImportDir(ctx, admin, args[1], args[2])
			if err == nil {
				fmt.Printf("imported app %d into %s\n", id, args[1])
			}
			return err
		})

	case "export":
		if len(args) != 4 {
			return errUsage
		}
		appID, err := strconv.Atoi(args[2])
		if err != nil {
			return errUsage
		}
		return withAdmin(ctx, cfg, func(admin *pgxpool.Pool) error {
			return yamlio.ExportDir(ctx, admin, args[1], appID, args[3])
		})

	case "files":
		if len(args) != 4 || (args[1] != "import" && args[1] != "export") {
			return errUsage
		}
		return withAdmin(ctx, cfg, func(admin *pgxpool.Pool) error {
			return filesCmd(ctx, admin, args[1], args[2], args[3], os.Stdout)
		})

	case "user":
		if len(args) < 4 || args[1] != "add" {
			return errUsage
		}
		pw, err := readPassword(os.Stdin)
		if err != nil {
			return err
		}
		return withAdmin(ctx, cfg, func(admin *pgxpool.Pool) error {
			return addUser(ctx, admin, args[2], args[3], pw, args[4:])
		})

	case "serve":
		return serve(ctx, cfg, nil)

	case "dev":
		filesDir := ""
		switch {
		case len(args) == 3:
		case len(args) == 5 && args[3] == "--workspace-files" && args[4] != "":
			filesDir = args[4]
		default:
			return errUsage
		}
		return dev(ctx, cfg, args[1], args[2], filesDir)

	case "group":
		if len(args) < 5 || args[1] != "grant" {
			return errUsage
		}
		return withAdmin(ctx, cfg, func(admin *pgxpool.Pool) error {
			return grant(ctx, admin, args[2], args[3], args[4:])
		})
	}
	return errUsage
}

// filesCmd runs `apx files import|export <ws> <dir>`. Import makes the
// workspace files exactly the content of dir, so a dir that does not exist
// (a typo would otherwise delete every file) is refused; export refuses a dir
// that is not new or empty.
func filesCmd(ctx context.Context, admin *pgxpool.Pool, op, ws, dir string, out io.Writer) error {
	if op == "export" {
		return staticfile.ExportWorkspace(ctx, admin, ws, dir)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	files, err := staticfile.ReadDir(os.DirFS(dir), ".")
	if err != nil {
		return err
	}
	c, err := staticfile.ImportWorkspaceCounts(ctx, admin, ws, files)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "imported %d workspace files into %s: %d added, %d changed, %d deleted\n",
		len(files), ws, c.Added, c.Changed, c.Deleted)
	return nil
}

// readPassword reads the first line of r as a password. The line ending
// and a leading UTF-8 byte order mark (PowerShell 5.1 may add one when
// piping to a native program) are not part of it.
func readPassword(r io.Reader) (string, error) {
	pw, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && pw == "" {
		return "", errors.New("password must be given on stdin")
	}
	pw = strings.TrimPrefix(pw, "\ufeff")
	pw = strings.TrimRight(pw, "\r\n")
	if pw == "" {
		return "", errors.New("empty password")
	}
	return pw, nil
}

func need(v, name string) string {
	if v == "" {
		fmt.Fprintf(os.Stderr, "apx: %s must be set\n", name)
		os.Exit(2)
	}
	return v
}

func withAdmin(ctx context.Context, cfg config.Config, fn func(*pgxpool.Pool) error) error {
	pool, err := pgxpool.New(ctx, need(cfg.AdminDSN, "APX_ADMIN_DSN"))
	if err != nil {
		return err
	}
	defer pool.Close()
	return fn(pool)
}

func addUser(ctx context.Context, admin *pgxpool.Pool, ws, username, password string, groups []string) error {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		var uid int64
		err := tx.QueryRow(ctx, `
			insert into apx.app_user(workspace_id, username, password_hash)
			select id, $2, $3 from apx.workspace where name = $1
			returning id`, ws, username, hash).Scan(&uid)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("workspace %q does not exist", ws)
		}
		if err != nil {
			return err
		}
		for _, g := range groups {
			gid, err := ensureGroup(ctx, tx, ws, g)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "insert into apx.group_member(group_id, user_id) values ($1, $2)", gid, uid); err != nil {
				return err
			}
		}
		fmt.Printf("user %s added to %s\n", username, ws)
		return nil
	})
}

func grant(ctx context.Context, admin *pgxpool.Pool, ws, group string, keys []string) error {
	return pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		gid, err := ensureGroup(ctx, tx, ws, group)
		if err != nil {
			return err
		}
		for _, k := range keys {
			if _, err := tx.Exec(ctx, `insert into apx.group_permission(group_id, permission_key) values ($1, $2)
				on conflict do nothing`, gid, k); err != nil {
				return err
			}
		}
		return nil
	})
}

func ensureGroup(ctx context.Context, tx pgx.Tx, ws, group string) (int64, error) {
	var gid int64
	err := tx.QueryRow(ctx, `
		insert into apx.user_group(workspace_id, name)
		select id, $2 from apx.workspace where name = $1
		on conflict (workspace_id, name) do update set name = excluded.name
		returning id`, ws, group).Scan(&gid)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("workspace %q does not exist", ws)
	}
	return gid, err
}

// devSetupFunc is called by serve in dev mode with the metadata cache, the
// static file server, the gateway pool and the workspace pools. It returns the dev event hub and the
// builder API to serve; its error stops serve.
type devSetupFunc func(cache *meta.Cache, static *staticfile.Server, gateway *pgxpool.Pool, ws *wstx.Pools) (*httpapi.DevEvents, *builder.API, error)

// serve runs the HTTP server. devSetup, if not nil (apx dev), adds the dev
// event stream and the builder API; nil is production behaviour.
func serve(ctx context.Context, cfg config.Config, devSetup devSetupFunc) error {
	dsn := need(cfg.DSN, "APX_DSN")
	if cfg.WorkspaceSecret == "" {
		return errors.New("APX_WORKSPACE_SECRET (or APX_GATEWAY_PASSWORD) must be set")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	// Workspace SQL runs on per-workspace pools that log in as ws_<name>;
	// the gateway role never executes it.
	ws, err := wstx.NewPools(dsn, cfg.WorkspaceSecret, cfg.WorkspacePoolSize, 0)
	if err != nil {
		return err
	}
	defer ws.Close()

	cache := meta.NewCache(pool)
	go func() {
		for ctx.Err() == nil {
			if err := cache.Listen(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("metadata listener stopped; retrying", "err", err)
				time.Sleep(2 * time.Second)
			}
		}
	}()

	static := staticfile.NewServer(pool)
	go func() {
		for ctx.Err() == nil {
			if err := static.Listen(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("static file listener stopped; retrying", "err", err)
				time.Sleep(2 * time.Second)
			}
		}
	}()

	var events *httpapi.DevEvents
	var bld *builder.API
	if devSetup != nil {
		if events, bld, err = devSetup(cache, static, pool, ws); err != nil {
			return err
		}
	}
	handler := httpapi.New(httpapi.Deps{
		Auth:      auth.NewService(pool, ws),
		Cache:     cache,
		Engine:    runtime.NewEngine(pool, ws, cache, cfg.Dev),
		Files:     files.NewStore(pool, cfg.FilesDir),
		Static:    static,
		Web:       webFS(),
		Dev:       cfg.Dev,
		DevEvents: events,
		Builder:   bld,
	})
	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	slog.Info("apx listening", "addr", cfg.Listen, "dev", cfg.Dev)
	return srv.ListenAndServe()
}

// webFS is the embedded SPA rooted at dist/.
func webFS() fs.FS {
	sub, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
