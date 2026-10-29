package exams

import (
	"context"
	"testing"
	"time"
)

func examTimes() (time.Time, time.Time) {
	start := time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)
	return start, start.Add(2 * time.Hour)
}
func TestExamLifecycle(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	start, end := examTimes()
	item, err := service.Create(ctx, "Algorithms", "CSE-A", "A-301", start, end, 35, 40)
	if err != nil {
		t.Fatal(err)
	}
	if item.Status != StatusDraft {
		t.Fatal("new exam should be draft")
	}
	published, err := service.Publish(ctx, item.ID)
	if err != nil || published.Status != StatusPublished {
		t.Fatal("exam was not published")
	}
	cancelled, err := service.Cancel(ctx, item.ID)
	if err != nil || cancelled.Status != StatusCancelled {
		t.Fatal("exam was not cancelled")
	}
}
func TestExamValidation(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	start, end := examTimes()
	cases := [][5]interface{}{{"", "A", "R", start, end}, {"C", "", "R", start, end}, {"C", "A", "", start, end}, {"C", "A", "R", end, start}}
	for _, item := range cases {
		if _, err := service.Create(ctx, item[0].(string), item[1].(string), item[2].(string), item[3].(time.Time), item[4].(time.Time), 10, 20); err != ErrInvalid {
			t.Fatalf("expected invalid, got %v", err)
		}
	}
}
func TestExamRoomConflict(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	start, end := examTimes()
	if _, err := service.Create(ctx, "Algorithms", "A", "Room", start, end, 10, 20); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(ctx, "Databases", "B", "Room", start.Add(time.Hour), end.Add(time.Hour), 10, 20); err != ErrConflict {
		t.Fatalf("expected conflict, got %v", err)
	}
	if _, err := service.Create(ctx, "Databases", "B", "Room", end, end.Add(time.Hour), 10, 20); err != nil {
		t.Fatal("adjacent exam should be allowed")
	}
}
func TestAvailableRooms(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	start, end := examTimes()
	_, _ = service.Create(ctx, "Algorithms", "A", "Room-1", start, end, 10, 20)
	rooms := service.AvailableRooms(ctx, []string{"Room-1", "Room-2"}, start, end)
	if len(rooms) != 1 || rooms[0] != "Room-2" {
		t.Fatalf("unexpected rooms: %+v", rooms)
	}
}
func TestExamLists(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	start, end := examTimes()
	item, _ := service.Create(ctx, "Algorithms", "A", "Room", start, end, 10, 20)
	if len(service.List(ctx, StatusDraft)) != 1 {
		t.Fatal("draft list is wrong")
	}
	_, _ = service.Publish(ctx, item.ID)
	if len(service.List(ctx, StatusPublished)) != 1 {
		t.Fatal("published list is wrong")
	}
}
