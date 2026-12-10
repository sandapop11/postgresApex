// Package config reads apx runtime configuration from environment variables.
package config

import (
	"os"
	"strconv"
)

// Config holds process-wide settings.
type Config struct {
	AdminDSN        string // APX_ADMIN_DSN: superuser DSN for migrate/import/workspace/user commands
	DSN             string // APX_DSN: gateway role DSN used by `apx serve`; host/db/TLS also used by workspace pools
	GatewayPassword string // APX_GATEWAY_PASSWORD: password set on role apx_gateway by migrate
	// WorkspaceSecret (APX_WORKSPACE_SECRET, falls back to APX_GATEWAY_PASSWORD)
	// derives each workspace role's login password; never stored.
	WorkspaceSecret   string
	WorkspacePoolSize int32  // APX_WORKSPACE_POOL_SIZE: max connections per workspace pool, default 4
	Listen            string // APX_LISTEN, default ":8080"
	FilesDir          string // APX_FILES_DIR, default "./data/files"
	Dev               bool   // APX_DEV=1
}

// Load reads configuration from the environment, applying defaults.
func Load() Config {
	c := Config{
		AdminDSN:          os.Getenv("APX_ADMIN_DSN"),
		DSN:               os.Getenv("APX_DSN"),
		GatewayPassword:   os.Getenv("APX_GATEWAY_PASSWORD"),
		WorkspaceSecret:   envOr("APX_WORKSPACE_SECRET", os.Getenv("APX_GATEWAY_PASSWORD")),
		WorkspacePoolSize: 4,
		Listen:            envOr("APX_LISTEN", ":8080"),
		FilesDir:          envOr("APX_FILES_DIR", "./data/files"),
		Dev:               os.Getenv("APX_DEV") == "1",
	}
	if n, err := strconv.Atoi(os.Getenv("APX_WORKSPACE_POOL_SIZE")); err == nil && n > 0 && n <= 1000 {
		c.WorkspacePoolSize = int32(n)
	}
	return c
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
