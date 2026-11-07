package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrChangedMigration means an applied migration file was edited afterwards.
var ErrChangedMigration = errors.New("applied migration has changed")

// migrationLockID keeps two API instances from migrating at the same time.
const migrationLockID = 727_100_250

// LoadMigrations reads files named NNN_name.sql from dir.
func LoadMigrations(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var items []Migration
	for _, entry := range entries {
		if entry.IsDir() || path.Ext(entry.Name()) != ".sql" {
			continue
		}
		prefix, name, ok := strings.Cut(strings.TrimSuffix(entry.Name(), ".sql"), "_")
		version, err := strconv.Atoi(prefix)
		if !ok || err != nil {
			return nil, fmt.Errorf("%w: %s must be named NNN_name.sql", ErrInvalidMigration, entry.Name())
		}
		body, err := fs.ReadFile(fsys, entry.Name())
		if err != nil {
			return nil, err
		}
		items = append(items, Migration{Version: version, Name: name, SQL: string(body)})
	}
	return SortMigrations(items)
}

func checksum(sql string) string {
	sum := sha256.Sum256([]byte(sql))
	return hex.EncodeToString(sum[:])
}

// Migrate applies every migration not yet recorded in schema_migrations, each
// in its own transaction. It refuses to run if an applied file was changed.
// It returns the versions it applied.
func Migrate(ctx context.Context, pool *pgxpool.Pool, items []Migration) ([]int, error) {
	sorted, err := SortMigrations(items)
	if err != nil {
		return nil, err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationLockID); err != nil {
		return nil, fmt.Errorf("lock migrations: %w", err)
	}
	defer conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", migrationLockID) //nolint:errcheck

	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		checksum TEXT NOT NULL,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil {
		return nil, fmt.Errorf("create schema_migrations: %w", err)
	}

	applied := map[int]string{}
	rows, err := conn.Query(ctx, "SELECT version, checksum FROM schema_migrations")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var version int
		var sum string
		if err := rows.Scan(&version, &sum); err != nil {
			rows.Close()
			return nil, err
		}
		applied[version] = sum
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var done []int
	for _, item := range sorted {
		sum := checksum(item.SQL)
		if previous, ok := applied[item.Version]; ok {
			if previous != sum {
				return done, fmt.Errorf("%w: %03d_%s", ErrChangedMigration, item.Version, item.Name)
			}
			continue
		}
		err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, item.SQL); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version, name, checksum) VALUES ($1, $2, $3)", item.Version, item.Name, sum)
			return err
		})
		if err != nil {
			return done, fmt.Errorf("apply %03d_%s: %w", item.Version, item.Name, err)
		}
		done = append(done, item.Version)
	}
	return done, nil
}

// RequireCurrent checks, without changing anything, that every migration in
// fsys has been applied unchanged. The API calls it at startup when migrations
// run as a separate step, so it never serves requests against an old schema.
func RequireCurrent(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) error {
	items, err := LoadMigrations(fsys)
	if err != nil {
		return err
	}
	applied := map[int]string{}
	rows, err := pool.Query(ctx, "SELECT version, checksum FROM schema_migrations")
	if err != nil {
		return fmt.Errorf("read schema_migrations (run \"campusflow-api migrate\" first): %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var version int
		var sum string
		if err := rows.Scan(&version, &sum); err != nil {
			return err
		}
		applied[version] = sum
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range items {
		sum, ok := applied[item.Version]
		if !ok {
			return fmt.Errorf("migration %03d_%s is not applied: run \"campusflow-api migrate\" first", item.Version, item.Name)
		}
		if sum != checksum(item.SQL) {
			return fmt.Errorf("migration %03d_%s was edited after it was applied", item.Version, item.Name)
		}
	}
	return nil
}
