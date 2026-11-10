package config

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const secret = "0123456789abcdef0123456789abcdef"

func lookup(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestDefaults(t *testing.T) {
	cfg, err := fromLookup(lookup(map[string]string{"CAMPUSFLOW_JWT_SECRET": secret}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" || cfg.SessionTTL != 24*time.Hour || cfg.Bootstrap.Email != "" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestSecretIsRequired(t *testing.T) {
	for _, value := range []string{"", "too-short"} {
		if _, err := fromLookup(lookup(map[string]string{"CAMPUSFLOW_JWT_SECRET": value})); err == nil {
			t.Fatalf("secret %q should be rejected", value)
		}
	}
}

func TestSessionTTL(t *testing.T) {
	cfg, err := fromLookup(lookup(map[string]string{"CAMPUSFLOW_JWT_SECRET": secret, "CAMPUSFLOW_SESSION_TTL": "90m"}))
	if err != nil || cfg.SessionTTL != 90*time.Minute {
		t.Fatalf("got %v %v", cfg.SessionTTL, err)
	}
	for _, value := range []string{"soon", "-1h", "0s"} {
		if _, err := fromLookup(lookup(map[string]string{"CAMPUSFLOW_JWT_SECRET": secret, "CAMPUSFLOW_SESSION_TTL": value})); err == nil {
			t.Fatalf("ttl %q should be rejected", value)
		}
	}
}

func TestBootstrapNeedsPassword(t *testing.T) {
	if _, err := fromLookup(lookup(map[string]string{"CAMPUSFLOW_JWT_SECRET": secret, "CAMPUSFLOW_BOOTSTRAP_ADMIN_EMAIL": "a@example.com"})); err == nil {
		t.Fatal("bootstrap email without password should be rejected")
	}
}

func TestSecretsFromFiles(t *testing.T) {
	files := map[string]string{"/run/secrets/jwt": secret + "\n", "/run/secrets/db": "p@ss/word\n"}
	read := func(path string) ([]byte, error) {
		if value, ok := files[path]; ok {
			return []byte(value), nil
		}
		return nil, errors.New("no such file")
	}
	cfg, err := load(lookup(map[string]string{
		"CAMPUSFLOW_JWT_SECRET_FILE":        "/run/secrets/jwt",
		"CAMPUSFLOW_DATABASE_URL":           "postgres://campus_api@postgres:5432/campusflow?sslmode=disable",
		"CAMPUSFLOW_DATABASE_PASSWORD_FILE": "/run/secrets/db",
	}), read)
	if err != nil {
		t.Fatal(err)
	}
	if string(cfg.JWTSecret) != secret {
		t.Fatalf("secret not read from file: %q", cfg.JWTSecret)
	}
	if cfg.DatabaseURL != "postgres://campus_api:p%40ss%2Fword@postgres:5432/campusflow?sslmode=disable" {
		t.Fatalf("password not placed in URL: %s", cfg.DatabaseURL)
	}
	if _, err := load(lookup(map[string]string{"CAMPUSFLOW_JWT_SECRET_FILE": "/missing"}), read); err == nil || !strings.Contains(err.Error(), "CAMPUSFLOW_JWT_SECRET_FILE") {
		t.Fatalf("missing secret file should name the variable, got %v", err)
	}
}

func TestTrustedProxiesAndMigrations(t *testing.T) {
	cfg, err := fromLookup(lookup(map[string]string{"CAMPUSFLOW_JWT_SECRET": secret, "CAMPUSFLOW_TRUSTED_PROXIES": "172.30.0.0/24, 10.0.0.5", "CAMPUSFLOW_AUTO_MIGRATE": "false"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.TrustedProxies) != 2 || !cfg.SkipMigrations {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if _, err := fromLookup(lookup(map[string]string{"CAMPUSFLOW_JWT_SECRET": secret, "CAMPUSFLOW_TRUSTED_PROXIES": "not-an-ip"})); err == nil {
		t.Fatal("invalid proxy accepted")
	}
	if cfg, _ := fromLookup(lookup(map[string]string{"CAMPUSFLOW_JWT_SECRET": secret})); cfg.SkipMigrations {
		t.Fatal("migrations should run at startup by default, for local development")
	}
}

func TestProxySecretAndMigratorURL(t *testing.T) {
	cfg, err := fromLookup(lookup(map[string]string{
		"CAMPUSFLOW_JWT_SECRET":                 secret,
		"CAMPUSFLOW_PROXY_SECRET":               secret,
		"CAMPUSFLOW_MIGRATOR_DATABASE_URL":      "postgres://campus_migrator.ref@pooler.example:5432/postgres?sslmode=require",
		"CAMPUSFLOW_MIGRATOR_DATABASE_PASSWORD": "p@ss",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ProxySecret != secret {
		t.Fatalf("proxy secret not read: %q", cfg.ProxySecret)
	}
	if cfg.MigratorDatabaseURL != "postgres://campus_migrator.ref:p%40ss@pooler.example:5432/postgres?sslmode=require" {
		t.Fatalf("migrator password not placed in URL: %s", cfg.MigratorDatabaseURL)
	}
	if _, err := fromLookup(lookup(map[string]string{"CAMPUSFLOW_JWT_SECRET": secret, "CAMPUSFLOW_PROXY_SECRET": "short"})); err == nil {
		t.Fatal("short proxy secret accepted")
	}
}

func TestTimezone(t *testing.T) {
	cfg, err := fromLookup(lookup(map[string]string{"CAMPUSFLOW_JWT_SECRET": secret}))
	if err != nil || cfg.Location != time.UTC {
		t.Fatalf("default zone should be UTC, got %v (%v)", cfg.Location, err)
	}
	cfg, err = fromLookup(lookup(map[string]string{"CAMPUSFLOW_JWT_SECRET": secret, "CAMPUSFLOW_TIMEZONE": "Asia/Dhaka"}))
	if err != nil || cfg.Location.String() != "Asia/Dhaka" {
		t.Fatalf("expected Asia/Dhaka, got %v (%v)", cfg.Location, err)
	}
	if _, err := fromLookup(lookup(map[string]string{"CAMPUSFLOW_JWT_SECRET": secret, "CAMPUSFLOW_TIMEZONE": "Mars/Olympus"})); err == nil {
		t.Fatal("unknown zone accepted")
	}
}

func TestSingleSignOn(t *testing.T) {
	base := map[string]string{"CAMPUSFLOW_JWT_SECRET": secret}
	cfg, err := fromLookup(lookup(base))
	if err != nil || cfg.SSO.Enabled() {
		t.Fatalf("SSO should be off by default: %+v %v", cfg.SSO, err)
	}
	with := func(extra map[string]string) (Config, error) {
		values := map[string]string{"CAMPUSFLOW_JWT_SECRET": secret, "CAMPUSFLOW_OIDC_ISSUER": "https://login.uni.edu/", "CAMPUSFLOW_OIDC_CLIENT_ID": "campusflow", "CAMPUSFLOW_OIDC_REDIRECT_URL": "https://campus.uni.edu/api/sso/callback"}
		for k, v := range extra {
			values[k] = v
		}
		return fromLookup(lookup(values))
	}
	cfg, err = with(map[string]string{"CAMPUSFLOW_OIDC_ALLOWED_DOMAINS": "Uni.edu, staff.uni.edu"})
	if err != nil || !cfg.SSO.Enabled() || cfg.SSO.Issuer != "https://login.uni.edu" || len(cfg.SSO.AllowedDomains) != 2 || cfg.SSO.AllowedDomains[0] != "uni.edu" || !cfg.SSO.RequireVerifiedEmail {
		t.Fatalf("unexpected SSO config: %+v %v", cfg.SSO, err)
	}
	if _, err := with(map[string]string{"CAMPUSFLOW_OIDC_ISSUER": "http://login.uni.edu"}); err == nil {
		t.Fatal("a plain http issuer must be rejected")
	}
	if _, err := with(map[string]string{"CAMPUSFLOW_OIDC_REDIRECT_URL": ""}); err == nil {
		t.Fatal("a missing redirect URL must be rejected")
	}
}
