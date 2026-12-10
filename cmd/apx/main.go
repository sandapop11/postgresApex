// Command apx is the framework CLI and server.
//
//	apx migrate
//	apx workspace create <name>
//	apx import <workspace> <dir>
//	apx export <workspace> <appID> <dir>
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"

	"apx/internal/config"
	"apx/internal/db"
	"apx/internal/workspace"
	"apx/internal/yamlio"

	"github.com/jackc/pgx/v5/pgxpool"
)

const usage = `usage:
  apx migrate
  apx workspace create <name>
  apx import <workspace> <dir>
  apx export <workspace> <appID> <dir>`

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
		return db.Migrate(ctx, need(cfg.AdminDSN, "APX_ADMIN_DSN"), cfg.GatewayPassword)

	case "workspace":
		if len(args) != 3 || args[1] != "create" {
			return errUsage
		}
		return withAdmin(ctx, cfg, func(admin *pgxpool.Pool) error {
			ws, err := workspace.Create(ctx, admin, args[2])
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
	}
	return errUsage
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
