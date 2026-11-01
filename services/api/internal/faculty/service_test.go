package faculty

import (
	"context"
	"testing"
)

func TestFacultyAvailability(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	profile, err := service.AddProfile(ctx, "f-1", "Dr. Rahman", 1, 12)
	if err != nil {
		t.Fatal(err)
	}
	if profile.ID != "f-1" {
		t.Fatal("profile was not created")
	}
	window, err := service.AddAvailability(ctx, profile.ID, 1, 9, 12, true)
	if err != nil {
		t.Fatal(err)
	}
	if !service.Available(ctx, profile.ID, 1, 10, 11) {
		t.Fatal("faculty should be available")
	}
	if len(service.Preferred(ctx, profile.ID)) != 1 {
		t.Fatal("preferred window missing")
	}
	loaded, err := service.GetProfile(ctx, profile.ID)
	if err != nil || len(loaded.Windows) != 1 {
		t.Fatal("profile windows missing")
	}
	if err := service.RemoveAvailability(ctx, profile.ID, window.ID); err != nil {
		t.Fatal(err)
	}
}
func TestFacultyValidation(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	if _, err := service.AddProfile(ctx, "", "Name", 1, 10); err != ErrInvalid {
		t.Fatal("empty id accepted")
	}
	if _, err := service.AddProfile(ctx, "f", "", 1, 10); err != ErrInvalid {
		t.Fatal("empty name accepted")
	}
	if _, err := service.AddProfile(ctx, "f", "Name", 0, 10); err != ErrInvalid {
		t.Fatal("invalid department accepted")
	}
	if _, err := service.AddProfile(ctx, "f", "Name", 1, 0); err != ErrInvalid {
		t.Fatal("invalid workload accepted")
	}
}
func TestAvailabilityConflicts(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	_, _ = service.AddProfile(ctx, "f", "Name", 1, 10)
	if _, err := service.AddAvailability(ctx, "f", 0, 9, 10, false); err != ErrInvalid {
		t.Fatal("invalid weekday accepted")
	}
	if _, err := service.AddAvailability(ctx, "f", 1, 10, 9, false); err != ErrInvalid {
		t.Fatal("invalid range accepted")
	}
	if _, err := service.AddAvailability(ctx, "f", 1, 9, 12, false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddAvailability(ctx, "f", 1, 11, 13, false); err != ErrConflict {
		t.Fatal("overlap accepted")
	}
}
func TestMissingFaculty(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	if _, err := service.GetProfile(ctx, "missing"); err != ErrNotFound {
		t.Fatal("missing profile should fail")
	}
	if _, err := service.AddAvailability(ctx, "missing", 1, 9, 10, false); err != ErrNotFound {
		t.Fatal("missing faculty availability should fail")
	}
	if service.Available(ctx, "missing", 1, 9, 10) {
		t.Fatal("missing faculty should not be available")
	}
}
