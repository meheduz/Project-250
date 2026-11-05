// Package pgtest gives tests their own migrated PostgreSQL database.
//
// Tests using it are skipped unless CAMPUSFLOW_TEST_DATABASE_URL points at a
// server where the user may create databases.
package pgtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"campusflow/services/api/internal/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const envURL = "CAMPUSFLOW_TEST_DATABASE_URL"

// MigrationsDir is the repository's db/migrations folder.
func MigrationsDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "..", "db", "migrations")
}

// Empty returns a pool on a new, empty database that is dropped after the test.
func Empty(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, _ := create(t)
	return pool
}

// EmptyURL returns the connection URL of a new, empty database that is
// dropped after the test.
func EmptyURL(t *testing.T) string {
	t.Helper()
	_, databaseURL := create(t)
	return databaseURL
}

func create(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	adminURL := os.Getenv(envURL)
	if adminURL == "" {
		t.Skip(envURL + " is not set; skipping PostgreSQL test")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("connect to test server: %v", err)
	}
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	name := "campusflow_test_" + hex.EncodeToString(buf)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create test database: %v", err)
	}

	config, err := pgxpool.ParseConfig(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Database = name
	parsed, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("%s must be a postgres:// URL: %v", envURL, err)
	}
	parsed.Path = "/" + name
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		_ = admin.Close(ctx)
	})
	return pool, parsed.String()
}

// Migrated returns a pool on a new database with every migration applied.
func Migrated(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := Empty(t)
	items, err := database.LoadMigrations(os.DirFS(MigrationsDir()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Migrate(context.Background(), pool, items); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return pool
}
