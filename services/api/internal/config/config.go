package config

import (
	"errors"
	"fmt"
	"os"
	"time"

	"campusflow/services/api/internal/auth"
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string
	// MigrationsDir holds the NNN_name.sql files applied at startup.
	MigrationsDir string
	SessionTTL    time.Duration
	// JWTSecret signs login tokens. Required, at least 32 bytes.
	JWTSecret []byte
	// Bootstrap creates the first super admin on startup when Email is set.
	Bootstrap BootstrapAdmin
}

type BootstrapAdmin struct {
	Email    string
	Name     string
	Password string
}

// FromEnvironment reads settings from CAMPUSFLOW_* environment variables.
func FromEnvironment() (Config, error) {
	return fromLookup(os.Getenv)
}

func fromLookup(get func(string) string) (Config, error) {
	cfg := Config{
		HTTPAddr:      get("CAMPUSFLOW_HTTP_ADDR"),
		DatabaseURL:   get("CAMPUSFLOW_DATABASE_URL"),
		MigrationsDir: get("CAMPUSFLOW_MIGRATIONS_DIR"),
		SessionTTL:    auth.DefaultSessionTTL,
		JWTSecret:     []byte(get("CAMPUSFLOW_JWT_SECRET")),
		Bootstrap: BootstrapAdmin{
			Email:    get("CAMPUSFLOW_BOOTSTRAP_ADMIN_EMAIL"),
			Name:     get("CAMPUSFLOW_BOOTSTRAP_ADMIN_NAME"),
			Password: get("CAMPUSFLOW_BOOTSTRAP_ADMIN_PASSWORD"),
		},
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}
	if cfg.MigrationsDir == "" {
		cfg.MigrationsDir = "db/migrations"
	}
	if raw := get("CAMPUSFLOW_SESSION_TTL"); raw != "" {
		ttl, err := time.ParseDuration(raw)
		if err != nil || ttl <= 0 {
			return Config{}, fmt.Errorf("CAMPUSFLOW_SESSION_TTL must be a positive duration like 12h, got %q", raw)
		}
		cfg.SessionTTL = ttl
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("CAMPUSFLOW_JWT_SECRET must be set to at least 32 characters (try: openssl rand -hex 32)")
	}
	if cfg.Bootstrap.Email != "" {
		if cfg.Bootstrap.Password == "" {
			return Config{}, errors.New("CAMPUSFLOW_BOOTSTRAP_ADMIN_PASSWORD is required when CAMPUSFLOW_BOOTSTRAP_ADMIN_EMAIL is set")
		}
		if cfg.Bootstrap.Name == "" {
			cfg.Bootstrap.Name = "Administrator"
		}
	}
	return cfg, nil
}
