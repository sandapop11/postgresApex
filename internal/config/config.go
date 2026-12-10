// Package config reads apx runtime configuration from environment variables.
package config

import "os"

// Config holds process-wide settings.
type Config struct {
	AdminDSN        string // APX_ADMIN_DSN: superuser DSN for migrate/import/workspace/user commands
	DSN             string // APX_DSN: gateway role DSN used by `apx serve`
	GatewayPassword string // APX_GATEWAY_PASSWORD: password set on role apx_gateway by migrate
	Listen          string // APX_LISTEN, default ":8080"
	FilesDir        string // APX_FILES_DIR, default "./data/files"
	Dev             bool   // APX_DEV=1
}

// Load reads configuration from the environment, applying defaults.
func Load() Config {
	return Config{
		AdminDSN:        os.Getenv("APX_ADMIN_DSN"),
		DSN:             os.Getenv("APX_DSN"),
		GatewayPassword: os.Getenv("APX_GATEWAY_PASSWORD"),
		Listen:          envOr("APX_LISTEN", ":8080"),
		FilesDir:        envOr("APX_FILES_DIR", "./data/files"),
		Dev:             os.Getenv("APX_DEV") == "1",
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
