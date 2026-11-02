package database

import (
	"context"
	"testing"
)

func migrations() []Migration {
	return []Migration{{Version: 2, Name: "users", SQL: "create users"}, {Version: 1, Name: "roles", SQL: "create roles"}, {Version: 3, Name: "rooms", SQL: "create rooms"}}
}
func TestMigrationSorting(t *testing.T) {
	result, err := SortMigrations(migrations())
	if err != nil {
		t.Fatal(err)
	}
	if result[0].Version != 1 || result[2].Version != 3 {
		t.Fatal("migrations were not sorted")
	}
}
func TestMigrationValidation(t *testing.T) {
	cases := []Migration{{}, {Version: 1}, {Version: 1, Name: "name"}, {Name: "name", SQL: "sql"}}
	for _, item := range cases {
		if ValidateMigration(item) != ErrInvalidMigration {
			t.Fatal("invalid migration accepted")
		}
	}
	duplicate := append(migrations(), Migration{Version: 1, Name: "other", SQL: "sql"})
	if _, err := SortMigrations(duplicate); err != ErrDuplicateMigration {
		t.Fatal("duplicate migration accepted")
	}
}
func TestLedgerApplyAndPending(t *testing.T) {
	ledger := NewLedger()
	ctx := context.Background()
	items := migrations()
	if err := ledger.Apply(ctx, items[0]); err != nil {
		t.Fatal(err)
	}
	pending, err := ledger.Pending(ctx, items)
	if err != nil || len(pending) != 2 {
		t.Fatalf("unexpected pending migrations: %+v %v", pending, err)
	}
	if err := ledger.ApplyAll(ctx, items); err != nil {
		t.Fatal(err)
	}
	if len(ledger.Applied(ctx)) != 3 {
		t.Fatal("ledger does not contain all migrations")
	}
}
func TestLedgerIdempotence(t *testing.T) {
	ledger := NewLedger()
	item := migrations()[0]
	if err := ledger.Apply(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	if err := ledger.Apply(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	if len(ledger.Applied(context.Background())) != 1 {
		t.Fatal("duplicate application changed ledger")
	}
}
func TestLedgerVersionMismatch(t *testing.T) {
	ledger := NewLedger()
	ctx := context.Background()
	if err := ledger.Apply(ctx, migrations()[0]); err != nil {
		t.Fatal(err)
	}
	if err := ledger.Apply(ctx, Migration{Version: 2, Name: "different", SQL: "sql"}); err != ErrDuplicateMigration {
		t.Fatal("changed migration was accepted")
	}
}
