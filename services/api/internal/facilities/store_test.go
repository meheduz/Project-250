package facilities

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"campusflow/services/api/internal/store/pgtest"
)

// stores runs a test against the memory and PostgreSQL stores. users are
// existing user IDs the test may reserve as.
func stores(t *testing.T, test func(t *testing.T, store Store, users []string)) {
	t.Run("memory", func(t *testing.T) { test(t, NewMemoryStore(), []string{"user-a", "user-b"}) })
	t.Run("postgres", func(t *testing.T) {
		pool := pgtest.Migrated(t)
		var users []string
		for _, email := range []string{"a@example.com", "b@example.com"} {
			var id string
			err := pool.QueryRow(context.Background(),
				`INSERT INTO users (email, full_name, role_id, password_hash)
				 VALUES ($1, 'Test', (SELECT id FROM roles WHERE name = 'faculty'), 'x') RETURNING id::text`, email).Scan(&id)
			if err != nil {
				t.Fatal(err)
			}
			users = append(users, id)
		}
		test(t, NewPostgresStore(pool), users)
	})
}

func TestStoreFacilities(t *testing.T) {
	stores(t, func(t *testing.T, store Store, _ []string) {
		service := NewServiceWithStore(store)
		ctx := context.Background()
		lab, err := service.Create(ctx, Input{Name: " Lab ", Code: "lab-1", Capacity: 30, Laboratory: true})
		if err != nil || lab.ID == 0 || lab.Code != "LAB-1" || !lab.Active || !lab.Laboratory {
			t.Fatalf("create: %+v %v", lab, err)
		}
		if _, err := service.Create(ctx, Input{Name: "Other", Code: "LAB-1", Capacity: 10}); !errors.Is(err, ErrDuplicate) {
			t.Fatalf("duplicate code: got %v", err)
		}
		room, _ := service.Create(ctx, Input{Name: "Room", Code: "R-1", Capacity: 50})
		if _, err := service.Update(ctx, room.ID, Input{Name: "Room", Code: "LAB-1", Capacity: 50}); !errors.Is(err, ErrDuplicate) {
			t.Fatalf("update to taken code: got %v", err)
		}
		updated, err := service.Update(ctx, room.ID, Input{Name: "Big room", Code: "R-1", Capacity: 80})
		if err != nil || updated.Capacity != 80 || updated.Name != "Big room" {
			t.Fatalf("update: %+v %v", updated, err)
		}
		if _, err := service.Deactivate(ctx, room.ID); err != nil {
			t.Fatal(err)
		}
		list, err := service.List(ctx)
		if err != nil || len(list) != 2 || list[0].ID != lab.ID || list[1].Active {
			t.Fatalf("list: %+v %v", list, err)
		}
		if _, err := service.Get(ctx, 9999); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing facility: got %v", err)
		}
		if ok, err := service.Suitable(ctx, lab.ID, 30, true); err != nil || !ok {
			t.Fatalf("lab should suit 30 students: %v %v", ok, err)
		}
	})
}

func TestStoreReservations(t *testing.T) {
	stores(t, func(t *testing.T, store Store, users []string) {
		service := NewServiceWithStore(store)
		ctx := context.Background()
		room, _ := service.Create(ctx, Input{Name: "Room", Code: "R-1", Capacity: 20})
		other, _ := service.Create(ctx, Input{Name: "Other", Code: "R-2", Capacity: 20})
		start := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Hour)
		end := start.Add(time.Hour)

		first, err := service.Reserve(ctx, room.ID, users[0], start, end, "Lecture")
		if err != nil || first.ReservedBy != users[0] || !first.StartsAt.Equal(start) {
			t.Fatalf("reserve: %+v %v", first, err)
		}
		if _, err := service.Reserve(ctx, room.ID, users[1], start.Add(30*time.Minute), end.Add(time.Hour), "Meeting"); !errors.Is(err, ErrConflict) {
			t.Fatalf("overlap: expected conflict, got %v", err)
		}
		if _, err := service.Reserve(ctx, room.ID, users[1], end, end.Add(time.Hour), "Next"); err != nil {
			t.Fatalf("back-to-back booking should work: %v", err)
		}
		if _, err := service.Reserve(ctx, other.ID, users[1], start, end, "Elsewhere"); err != nil {
			t.Fatalf("same time in another room should work: %v", err)
		}
		if _, err := service.Reserve(ctx, 9999, users[0], start, end, "x"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing room: got %v", err)
		}

		booked, err := service.Reservations(ctx, room.ID, start.Add(-time.Hour), end.Add(2*time.Hour))
		if err != nil || len(booked) != 2 {
			t.Fatalf("list: %d %v", len(booked), err)
		}
		if ok, err := service.Available(ctx, room.ID, start, end); err != nil || ok {
			t.Fatalf("booked time should be unavailable: %v %v", ok, err)
		}

		if _, err := service.CancelReservationBy(ctx, first.ID, users[1], false); !errors.Is(err, ErrForbidden) {
			t.Fatalf("other user cancelling: got %v", err)
		}
		if _, err := service.CancelReservationBy(ctx, first.ID, users[0], false); err != nil {
			t.Fatal(err)
		}
		if err := service.CancelReservation(ctx, first.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("cancel twice: got %v", err)
		}
		if ok, _ := service.Available(ctx, room.ID, start, end); !ok {
			t.Fatal("cancelled time should be free again")
		}
	})
}

func TestStoreRejectsConcurrentDoubleBooking(t *testing.T) {
	stores(t, func(t *testing.T, store Store, users []string) {
		service := NewServiceWithStore(store)
		ctx := context.Background()
		room, _ := service.Create(ctx, Input{Name: "Room", Code: "R-1", Capacity: 20})
		start := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Hour)

		const attempts = 20
		var wg sync.WaitGroup
		var mu sync.Mutex
		succeeded := 0
		for i := 0; i < attempts; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				_, err := service.Reserve(ctx, room.ID, users[i%2], start, start.Add(time.Hour), "Race")
				if err == nil {
					mu.Lock()
					succeeded++
					mu.Unlock()
				} else if !errors.Is(err, ErrConflict) {
					t.Errorf("unexpected error: %v", err)
				}
			}(i)
		}
		wg.Wait()
		if succeeded != 1 {
			t.Fatalf("exactly one of %d simultaneous bookings should win, got %d", attempts, succeeded)
		}
	})
}
