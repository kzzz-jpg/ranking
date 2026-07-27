package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Config holds all runtime configuration loaded from the environment.
type Config struct {
	Addr      string // HTTP listen address
	DataDir   string // filesystem root for scoreboard dumps
	DBURL     string // PostgreSQL DSN
	JWTSecret string // HS256 signing key
	AdminUser string // bootstrap admin username
	AdminPass string // bootstrap admin password (plaintext, hashed on first run)
	SecretKey string // AES-GCM key for encrypting stored API tokens (>=32 bytes recommended)

	Dev bool // run in development mode (frontend via Vite proxy)

	FrontendDist string // path to the built Vue SPA (production)

	// DumpInsecureTLS disables TLS verification for outbound CMS/DOMjudge
	// fetches (self-signed judge endpoints). Defaults to false.
	DumpInsecureTLS bool
	// DumpAllowPrivate permits dump fetches to RFC1918/ULA private addresses
	// (internal/LAN judges). Link-local (cloud metadata) stays blocked.
	DumpAllowPrivate bool
	// BaseURL is the canonical public origin (e.g. https://rank.example.org)
	// used for sitemap entries. When empty the request Host is used.
	BaseURL string
	// RawBaseURL is the origin serving uploaded CMS static trees, on a separate
	// subdomain (e.g. https://raw.rank.example.org) so third-party dump
	// scripts cannot reach the admin API/cookies on the main origin. When set,
	// /raw is refused on the main host and only served on the raw host.
	RawBaseURL string
	// UploadMaxBytes bounds the admin zip upload size (default 512 MiB).
	UploadMaxBytes int64

	rawHost string // parsed host of RawBaseURL, "" when not configured
}

// RawHost returns the host portion of RawBaseURL (without port), or "" when no
// raw subdomain is configured.
func (c *Config) RawHost() string { return c.rawHost }

// Load reads configuration from environment variables with sensible defaults.
func Load() (*Config, error) {
	c := &Config{
		Addr:         env("ADDR", ":8080"),
		DataDir:      env("DATA_DIR", "./data"),
		DBURL:        env("DATABASE_URL", "postgres://cmsrank:cmsrank@localhost:5432/cmsrank?sslmode=disable"),
		JWTSecret:    env("JWT_SECRET", ""),
		AdminUser:    env("ADMIN_USER", "admin"),
		AdminPass:    env("ADMIN_PASS", ""),
		SecretKey:    env("APP_SECRET_KEY", ""),
		Dev:          env("DEV", "0") == "1",
		FrontendDist: env("FRONTEND_DIST", "./frontend/dist"),

		DumpInsecureTLS:  env("DUMP_INSECURE_TLS", "0") == "1",
		DumpAllowPrivate: env("DUMP_ALLOW_PRIVATE", "0") == "1",
		BaseURL:          env("BASE_URL", ""),
		RawBaseURL:       env("RAW_BASE_URL", ""),
		UploadMaxBytes:   envInt64("UPLOAD_MAX_BYTES", 512*1024*1024),
	}

	if c.JWTSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET must be set")
	}
	if c.SecretKey == "" {
		return nil, fmt.Errorf("APP_SECRET_KEY must be set (use >=32 bytes)")
	}
	if c.RawBaseURL != "" {
		u, err := url.Parse(c.RawBaseURL)
		if err != nil || u.Hostname() == "" {
			return nil, fmt.Errorf("RAW_BASE_URL invalid: %q", c.RawBaseURL)
		}
		c.rawHost = strings.ToLower(u.Hostname())
		if c.BaseURL == "" {
			return nil, fmt.Errorf("BASE_URL must be set when RAW_BASE_URL is set (needed for frame-ancestors)")
		}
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

func envInt64(key string, def int64) int64 {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
	}
	return def
}
