package config

import (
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
