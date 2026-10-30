package inventory

import (
	"context"
	"testing"
)

func TestInventoryLifecycle(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	item, err := service.Register(ctx, " laptop-01 ", "Laptop", "Computing")
	if err != nil {
		t.Fatal(err)
	}
	if item.AssetTag != "LAPTOP-01" || item.State != StateAvailable {
		t.Fatalf("unexpected item: %+v", item)
	}
	loan, err := service.Checkout(ctx, item.ID, "user-1", "Lab use")
	if err != nil || loan.ItemID != item.ID {
		t.Fatal("checkout failed")
	}
	current, _ := service.Get(ctx, item.ID)
	if current.State != StateBorrowed || current.Holder != "user-1" {
		t.Fatal("item state did not change")
	}
	returned, err := service.Return(ctx, loan.ID)
	if err != nil || returned.ReturnedAt == nil {
		t.Fatal("return failed")
	}
	current, _ = service.Get(ctx, item.ID)
	if current.State != StateAvailable {
		t.Fatal("item was not restored")
	}
}
func TestInventoryValidation(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	for _, input := range [][3]string{{"", "Laptop", "IT"}, {"TAG", "", "IT"}, {"TAG", "Laptop", ""}} {
		if _, err := service.Register(ctx, input[0], input[1], input[2]); err != ErrInvalid {
			t.Fatalf("expected invalid, got %v", err)
		}
	}
	if _, err := service.Register(ctx, "TAG", "Laptop", "IT"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Register(ctx, "tag", "Other", "IT"); err != ErrInvalid {
		t.Fatal("duplicate asset tag accepted")
	}
}
func TestUnavailableCheckout(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	item, _ := service.Register(ctx, "TAG", "Laptop", "IT")
	if _, err := service.Checkout(ctx, item.ID, "", ""); err != ErrUnavailable {
		t.Fatal("empty borrower accepted")
	}
	loan, _ := service.Checkout(ctx, item.ID, "user", "")
	if _, err := service.Checkout(ctx, item.ID, "other", ""); err != ErrUnavailable {
		t.Fatal("borrowed item checked out twice")
	}
	if _, err := service.Return(ctx, loan.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Return(ctx, loan.ID); err != ErrInvalid {
		t.Fatal("loan returned twice")
	}
}
func TestMaintenanceAndRetirement(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	item, _ := service.Register(ctx, "TAG", "Projector", "AV")
	maintenance, err := service.SetMaintenance(ctx, item.ID, true)
	if err != nil || maintenance.State != StateMaintenance {
		t.Fatal("maintenance state failed")
	}
	available, err := service.SetMaintenance(ctx, item.ID, false)
	if err != nil || available.State != StateAvailable {
		t.Fatal("maintenance release failed")
	}
	retired, err := service.Retire(ctx, item.ID)
	if err != nil || retired.State != StateRetired {
		t.Fatal("retirement failed")
	}
	if _, err := service.Checkout(ctx, item.ID, "user", ""); err != ErrUnavailable {
		t.Fatal("retired item was checked out")
	}
}
func TestInventoryLists(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	first, _ := service.Register(ctx, "A", "Laptop", "IT")
	second, _ := service.Register(ctx, "B", "Camera", "AV")
	_, _ = service.Checkout(ctx, first.ID, "user", "")
	if len(service.List(ctx, StateBorrowed)) != 1 || len(service.List(ctx, StateAvailable)) != 1 {
		t.Fatal("state lists are incorrect")
	}
	if _, err := service.Get(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
}
