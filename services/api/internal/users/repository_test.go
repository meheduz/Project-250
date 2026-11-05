package users

import (
	"context"
	"errors"
	"testing"

	"campusflow/services/api/internal/store/pgtest"
)

// repositories runs a test against the memory and PostgreSQL repositories,
// so both behave the same way.
func repositories(t *testing.T, test func(t *testing.T, repository Repository)) {
	t.Run("memory", func(t *testing.T) { test(t, NewMemoryRepository()) })
	t.Run("postgres", func(t *testing.T) { test(t, NewPostgresRepository(pgtest.Migrated(t))) })
}

func TestRepositoryCreateGetAndFind(t *testing.T) {
	repositories(t, func(t *testing.T, repository Repository) {
		ctx := context.Background()
		created, err := repository.Create(ctx, User{Email: "a@example.com", FullName: "A", Role: RoleFaculty}, "hash-1")
		if err != nil {
			t.Fatal(err)
		}
		if created.ID == "" || !created.Active || created.CreatedAt.IsZero() {
			t.Fatalf("unexpected created user: %+v", created)
		}
		got, err := repository.Get(ctx, created.ID)
		if err != nil || got.Email != "a@example.com" || got.Role != RoleFaculty {
			t.Fatalf("get: %+v %v", got, err)
		}
		found, hash, err := repository.FindByEmail(ctx, "a@example.com")
		if err != nil || found.ID != created.ID || hash != "hash-1" {
			t.Fatalf("find: %+v %q %v", found, hash, err)
		}
		if _, err := repository.Create(ctx, User{Email: "a@example.com", FullName: "B", Role: RoleStudent}, "hash-2"); !errors.Is(err, ErrConflict) {
			t.Fatalf("duplicate email: expected conflict, got %v", err)
		}
		for _, id := range []string{"missing", "00000000-0000-0000-0000-000000000000"} {
			if _, err := repository.Get(ctx, id); !errors.Is(err, ErrNotFound) {
				t.Fatalf("get %q: expected not found, got %v", id, err)
			}
		}
		if _, _, err := repository.FindByEmail(ctx, "nobody@example.com"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("find unknown: expected not found, got %v", err)
		}
	})
}

func TestRepositoryListAndUpdate(t *testing.T) {
	repositories(t, func(t *testing.T, repository Repository) {
		ctx := context.Background()
		alice, _ := repository.Create(ctx, User{Email: "alice@example.com", FullName: "Alice Smith", Role: RoleFaculty}, "h")
		_, _ = repository.Create(ctx, User{Email: "bob@example.com", FullName: "Bob Jones", Role: RoleStudent}, "h")

		all, err := repository.List(ctx, Filter{})
		if err != nil || len(all) != 2 {
			t.Fatalf("list all: %d %v", len(all), err)
		}
		faculty, _ := repository.List(ctx, Filter{Role: RoleFaculty})
		if len(faculty) != 1 || faculty[0].ID != alice.ID {
			t.Fatalf("role filter: %+v", faculty)
		}
		search, _ := repository.List(ctx, Filter{Query: "JONES"})
		if len(search) != 1 || search[0].Email != "bob@example.com" {
			t.Fatalf("search: %+v", search)
		}
		page, _ := repository.List(ctx, Filter{Limit: 1, Offset: 1})
		if len(page) != 1 {
			t.Fatalf("paging: %+v", page)
		}

		alice.FullName = "Alice Brown"
		alice.Role = RoleHOD
		alice.Active = false
		updated, err := repository.Update(ctx, alice.ID, alice, "")
		if err != nil || updated.FullName != "Alice Brown" || updated.Role != RoleHOD || updated.Active {
			t.Fatalf("update: %+v %v", updated, err)
		}
		inactive := false
		list, _ := repository.List(ctx, Filter{Active: &inactive})
		if len(list) != 1 || list[0].ID != alice.ID {
			t.Fatalf("active filter: %+v", list)
		}
		if _, err := repository.Update(ctx, "00000000-0000-0000-0000-000000000000", alice, ""); !errors.Is(err, ErrNotFound) {
			t.Fatalf("update missing: expected not found, got %v", err)
		}
	})
}
