package database_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"testing/fstest"

	"campusflow/services/api/internal/database"
	"campusflow/services/api/internal/store/pgtest"
)

func TestLoadMigrations(t *testing.T) {
	fsys := fstest.MapFS{
		"002_second.sql": {Data: []byte("SELECT 2;")},
		"001_first.sql":  {Data: []byte("SELECT 1;")},
		"README.md":      {Data: []byte("ignored")},
	}
	items, err := database.LoadMigrations(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Version != 1 || items[1].Name != "second" {
		t.Fatalf("unexpected migrations: %+v", items)
	}
	if _, err := database.LoadMigrations(fstest.MapFS{"first.sql": {Data: []byte("SELECT 1;")}}); err == nil {
		t.Fatal("badly named file should be rejected")
	}
}

func TestRepositoryMigrationsLoad(t *testing.T) {
	items, err := database.LoadMigrations(os.DirFS(pgtest.MigrationsDir()))
	if err != nil || len(items) < 5 {
		t.Fatalf("expected the repository migrations, got %d: %v", len(items), err)
	}
}

func TestMigrateAppliesOnceAndDetectsEdits(t *testing.T) {
	pool := pgtest.Empty(t)
	ctx := context.Background()
	items, err := database.LoadMigrations(os.DirFS(pgtest.MigrationsDir()))
	if err != nil {
		t.Fatal(err)
	}

	applied, err := database.Migrate(ctx, pool, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != len(items) {
		t.Fatalf("expected %d applied, got %v", len(items), applied)
	}
	again, err := database.Migrate(ctx, pool, items)
	if err != nil || len(again) != 0 {
		t.Fatalf("second run should apply nothing: %v %v", again, err)
	}

	edited := append([]database.Migration(nil), items...)
	edited[0].SQL += "\n-- edited"
	if _, err := database.Migrate(ctx, pool, edited); !errors.Is(err, database.ErrChangedMigration) {
		t.Fatalf("expected changed-migration error, got %v", err)
	}
}

func TestFailedMigrationIsRolledBack(t *testing.T) {
	pool := pgtest.Empty(t)
	ctx := context.Background()
	items := []database.Migration{
		{Version: 1, Name: "good", SQL: "CREATE TABLE a (id int);"},
		{Version: 2, Name: "bad", SQL: "CREATE TABLE b (id int); SELECT broken FROM nowhere;"},
	}
	if _, err := database.Migrate(ctx, pool, items); err == nil {
		t.Fatal("broken migration should fail")
	}
	var exists bool
	if err := pool.QueryRow(ctx, "SELECT to_regclass('b') IS NOT NULL").Scan(&exists); err != nil || exists {
		t.Fatalf("table from failed migration should be rolled back: %v %v", exists, err)
	}
	var count int
	_ = pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&count)
	if count != 1 {
		t.Fatalf("only the good migration should be recorded, got %d", count)
	}
}
