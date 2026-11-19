package facilities

import (
	"context"
	"testing"
	"time"
)

func TestFacilityLifecycle(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	room, err := service.Create(ctx, Input{Name: "Main Lab", Code: "lab-1", Capacity: 40, Laboratory: true})
	if err != nil {
		t.Fatal(err)
	}
	if room.Code != "LAB-1" || !room.Active {
		t.Fatalf("unexpected room: %+v", room)
	}
	loaded, err := service.Get(ctx, room.ID)
	if err != nil || loaded.ID != room.ID {
		t.Fatal("room could not be loaded")
	}
	updated, err := service.Update(ctx, room.ID, Input{Name: "Updated Lab", Code: "LAB-2", Capacity: 50, Laboratory: true})
	if err != nil || updated.Capacity != 50 {
		t.Fatal("room update failed")
	}
	deactivated, err := service.Deactivate(ctx, room.ID)
	if err != nil || deactivated.Active {
		t.Fatal("room deactivation failed")
	}
}

func TestFacilityValidationAndDuplicates(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	for _, input := range []Input{{}, {Name: "Room", Code: "R", Capacity: 10}, {Name: "Room", Code: "ROOM", Capacity: 0}} {
		if _, err := service.Create(ctx, input); err != ErrInvalid {
			t.Fatalf("expected invalid, got %v", err)
		}
	}
	if _, err := service.Create(ctx, Input{Name: "Room", Code: "R-1", Capacity: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(ctx, Input{Name: "Other", Code: "r-1", Capacity: 20}); err != ErrDuplicate {
		t.Fatalf("expected duplicate, got %v", err)
	}
}

func TestReservationConflicts(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	room, _ := service.Create(ctx, Input{Name: "Room", Code: "R-1", Capacity: 20})
	start := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Hour)
	end := start.Add(time.Hour)
	reservation, err := service.Reserve(ctx, room.ID, "user-1", start, end, "lecture", false)
	if err != nil {
		t.Fatal(err)
	}
	if reservation.ID == 0 {
		t.Fatal("reservation has no identity")
	}
	if _, err := service.Reserve(ctx, room.ID, "user-2", start.Add(30*time.Minute), end.Add(time.Hour), "meeting", false); err != ErrConflict {
		t.Fatalf("expected conflict, got %v", err)
	}
	if ok, err := service.Available(ctx, room.ID, end, end.Add(time.Hour)); err != nil || !ok {
		t.Fatal("room should be available after reservation")
	}
}

func TestReservationValidation(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	room, _ := service.Create(ctx, Input{Name: "Room", Code: "R-1", Capacity: 20})
	now := time.Now()
	cases := []struct {
		user, purpose string
		start, end    time.Time
	}{{"", "lecture", now, now.Add(time.Hour)}, {"user", "", now, now.Add(time.Hour)}, {"user", "lecture", now, now}, {"user", "lecture", now.Add(time.Hour), now}}
	for _, item := range cases {
		if _, err := service.Reserve(ctx, room.ID, item.user, item.start, item.end, item.purpose, false); err != ErrInvalid {
			t.Fatalf("expected invalid, got %v", err)
		}
	}
}

func TestSuitability(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	lab, _ := service.Create(ctx, Input{Name: "Lab", Code: "L-1", Capacity: 30, Laboratory: true})
	room, _ := service.Create(ctx, Input{Name: "Room", Code: "R-1", Capacity: 50})
	if !must(service.Suitable(ctx, lab.ID, 30, true)) {
		t.Fatal("lab should be suitable")
	}
	if must(service.Suitable(ctx, lab.ID, 31, true)) {
		t.Fatal("lab capacity should fail")
	}
	if must(service.Suitable(ctx, room.ID, 10, true)) {
		t.Fatal("normal room cannot host lab")
	}
	if !must(service.Suitable(ctx, room.ID, 10, false)) {
		t.Fatal("normal room should host lecture")
	}
}

func TestReservationQueriesAndCancel(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	room, _ := service.Create(ctx, Input{Name: "Room", Code: "R-1", Capacity: 20})
	start := time.Now().UTC()
	reservation, err := service.Reserve(ctx, room.ID, "user", start, start.Add(time.Hour), "class", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(must(service.Reservations(ctx, room.ID, start.Add(-time.Minute), start.Add(2*time.Hour)))) != 1 {
		t.Fatal("reservation query failed")
	}
	if err := service.CancelReservation(ctx, reservation.ID); err != nil {
		t.Fatal(err)
	}
	if len(must(service.Reservations(ctx, room.ID, start, start.Add(time.Hour)))) != 0 {
		t.Fatal("reservation was not cancelled")
	}
	if err := service.CancelReservation(ctx, reservation.ID); err != ErrNotFound {
		t.Fatal("missing reservation should fail")
	}
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}
