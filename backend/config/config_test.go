package config

import (
	"testing"
)

func setEnv(t *testing.T, kv map[string]string) {
	t.Helper()
	for k, v := range kv {
		t.Setenv(k, v)
	}
}

func TestLoad_DefaultsWhenSecretsProvided(t *testing.T) {
	t.Setenv("JWT_SECRET", "jwt")
	t.Setenv("APP_SECRET_KEY", "appkey")
	t.Setenv("ADDR", "")
	t.Setenv("DEV", "")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Addr != ":8080" {
		t.Errorf("Addr default = %q, want :8080", c.Addr)
	}
	if c.DataDir != "./data" {
		t.Errorf("DataDir default = %q, want ./data", c.DataDir)
	}
	if c.Dev {
		t.Errorf("Dev default should be false")
	}
	if c.AdminUser != "admin" {
		t.Errorf("AdminUser default = %q, want admin", c.AdminUser)
	}
}

func TestLoad_RequiresJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	t.Setenv("APP_SECRET_KEY", "appkey")
	if _, err := Load(); err == nil {
		t.Fatal("Load succeeded without JWT_SECRET; want error")
	}
}

func TestLoad_RequiresSecretKey(t *testing.T) {
	t.Setenv("JWT_SECRET", "jwt")
	t.Setenv("APP_SECRET_KEY", "")
	if _, err := Load(); err == nil {
		t.Fatal("Load succeeded without APP_SECRET_KEY; want error")
	}
}

func TestLoad_EnvOverrides(t *testing.T) {
	setEnv(t, map[string]string{
		"JWT_SECRET":     "secret",
		"APP_SECRET_KEY": "key",
		"ADDR":           ":9999",
		"DATA_DIR":       "/tmp/data",
		"DATABASE_URL":   "postgres://u:p@host:5432/db",
		"ADMIN_USER":     "root",
		"ADMIN_PASS":     "pw",
		"DEV":            "1",
		"FRONTEND_DIST":  "/srv/dist",
	})
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Addr != ":9999" || c.DataDir != "/tmp/data" || c.DBURL != "postgres://u:p@host:5432/db" {
		t.Errorf("overrides not applied: %+v", c)
	}
	if c.AdminUser != "root" || c.AdminPass != "pw" {
		t.Errorf("admin creds not applied: %+v", c)
	}
	if !c.Dev {
		t.Error("Dev should be true when DEV=1")
	}
	if c.FrontendDist != "/srv/dist" {
		t.Errorf("FrontendDist = %q, want /srv/dist", c.FrontendDist)
	}
}

func TestDataScoreboardsDir_TrimsTrailingSlash(t *testing.T) {
	c := &Config{DataDir: "/var/data/"}
	if got := c.DataScoreboardsDir(); got != "/var/data/scoreboards" {
		t.Errorf("DataScoreboardsDir = %q, want /var/data/scoreboards", got)
	}
	c.DataDir = "/var/data"
	if got := c.DataScoreboardsDir(); got != "/var/data/scoreboards" {
		t.Errorf("DataScoreboardsDir = %q, want /var/data/scoreboards", got)
	}
}
