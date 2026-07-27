package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds all runtime configuration loaded from the environment.
type Config struct {
	Addr        string // HTTP listen address
	DataDir     string // filesystem root for scoreboard dumps
	DBURL       string // PostgreSQL DSN
	JWTSecret   string // HS256 signing key
	AdminUser   string // bootstrap admin username
	AdminPass   string // bootstrap admin password (plaintext, hashed on first run)
	SecretKey   string // AES-GCM key for encrypting stored API tokens (>=32 bytes recommended)

	Dev bool // run in development mode (frontend via Vite proxy)

	FrontendDist string // path to the built Vue SPA (production)
}

// Load reads configuration from environment variables with sensible defaults.
func Load() (*Config, error) {
	c := &Config{
		Addr:      env("ADDR", ":8080"),
		DataDir:   env("DATA_DIR", "./data"),
		DBURL:     env("DATABASE_URL", "postgres://cmsrank:cmsrank@localhost:5432/cmsrank?sslmode=disable"),
		JWTSecret: env("JWT_SECRET", ""),
		AdminUser: env("ADMIN_USER", "admin"),
		AdminPass: env("ADMIN_PASS", ""),
		SecretKey: env("APP_SECRET_KEY", ""),
		Dev:       env("DEV", "0") == "1",
		FrontendDist: env("FRONTEND_DIST", "./frontend/dist"),
	}

	if c.JWTSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET must be set")
	}
	if c.SecretKey == "" {
		return nil, fmt.Errorf("APP_SECRET_KEY must be set (use >=32 bytes)")
	}
	return c, nil
}

// DataScoreboardsDir returns the directory holding per-scoreboard file trees.
func (c *Config) DataScoreboardsDir() string {
	return strings.TrimRight(c.DataDir, "/") + "/scoreboards"
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}