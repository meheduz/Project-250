package maintenance

import (
	"context"
	"testing"
)

func TestMaintenanceLifecycle(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	item, err := service.Create(ctx, 1, "user-1", "Broken projector", "Projector does not power on", PriorityHigh)
	if err != nil {
		t.Fatal(err)
	}
	if item.Status != StatusOpen {
		t.Fatal("new request should be open")
	}
	assigned, err := service.Assign(ctx, item.ID, "technician-1")
	if err != nil || assigned.Status != StatusAssigned {
		t.Fatal("assignment failed")
	}
	started, err := service.Start(ctx, item.ID)
	if err != nil || started.Status != StatusInProgress {
		t.Fatal("start failed")
	}
	resolved, err := service.Resolve(ctx, item.ID, "Replaced power cable")
	if err != nil || resolved.Status != StatusResolved {
		t.Fatal("resolve failed")
	}
	closed, err := service.Close(ctx, item.ID)
	if err != nil || closed.Status != StatusClosed {
		t.Fatal("close failed")
	}
}
func TestMaintenanceValidation(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	if _, err := service.Create(ctx, 0, "u", "Title", "Description", PriorityNormal); err != ErrInvalid {
		t.Fatal("invalid facility accepted")
	}
	if _, err := service.Create(ctx, 1, "", "Title", "Description", PriorityNormal); err != ErrInvalid {
		t.Fatal("invalid reporter accepted")
	}
	if _, err := service.Create(ctx, 1, "u", "", "Description", PriorityNormal); err != ErrInvalid {
		t.Fatal("invalid title accepted")
	}
	if _, err := service.Create(ctx, 1, "u", "Title", "Description", "unknown"); err != ErrInvalid {
		t.Fatal("invalid priority accepted")
	}
}
func TestAssignmentAndResolutionRules(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	item, _ := service.Create(ctx, 1, "u", "Issue", "Details", PriorityNormal)
	if _, err := service.Start(ctx, item.ID); err != ErrInvalid {
		t.Fatal("unassigned request started")
	}
	if _, err := service.Assign(ctx, item.ID, "tech"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Resolve(ctx, item.ID, ""); err != ErrInvalid {
		t.Fatal("empty resolution accepted")
	}
}
func TestMaintenanceLists(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	item, _ := service.Create(ctx, 1, "u", "Issue", "Details", PriorityNormal)
	if len(service.List(ctx, StatusOpen)) != 1 {
		t.Fatal("open list is wrong")
	}
	if _, err := service.Assign(ctx, item.ID, "tech"); err != nil {
		t.Fatal(err)
	}
	if len(service.List(ctx, StatusAssigned)) != 1 {
		t.Fatal("assigned list is wrong")
	}
}
func TestMissingRequest(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	if _, err := service.Get(ctx, 99); err != ErrNotFound {
		t.Fatal("missing request should fail")
	}
	if _, err := service.Assign(ctx, 99, "tech"); err != ErrNotFound {
		t.Fatal("missing assignment should fail")
	}
	if _, err := service.Close(ctx, 99); err != ErrNotFound {
		t.Fatal("missing close should fail")
	}
}
