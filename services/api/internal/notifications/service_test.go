package notifications

import (
	"context"
	"testing"
)

func TestNotificationLifecycle(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	item, err := service.Create(ctx, "user-1", KindSchedule, "Schedule published", "Your timetable is ready.")
	if err != nil {
		t.Fatal(err)
	}
	if item.Read {
		t.Fatal("new notification should be unread")
	}
	loaded, err := service.Get(ctx, "user-1", item.ID)
	if err != nil || loaded.ID != item.ID {
		t.Fatal("notification could not be loaded")
	}
	read, err := service.MarkRead(ctx, "user-1", item.ID)
	if err != nil || !read.Read {
		t.Fatal("notification was not read")
	}
}
func TestNotificationValidation(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	cases := [][4]string{{"", string(KindExam), "Title", "Message"}, {"u", "invalid", "Title", "Message"}, {"u", string(KindExam), "", "Message"}, {"u", string(KindExam), "Title", ""}}
	for _, item := range cases {
		if _, err := service.Create(ctx, item[0], Kind(item[1]), item[2], item[3]); err != ErrInvalid {
			t.Fatalf("expected invalid, got %v", err)
		}
	}
}
func TestUnreadQueries(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	first, _ := service.Create(ctx, "user-1", KindExam, "Exam", "Exam published")
	_, _ = service.Create(ctx, "user-1", KindAnnouncement, "Notice", "Important notice")
	_, _ = service.Create(ctx, "user-2", KindSchedule, "Other", "Other schedule")
	if service.UnreadCount("user-1") != 2 {
		t.Fatal("unread count is incorrect")
	}
	if _, err := service.MarkRead(ctx, "user-1", first.ID); err != nil {
		t.Fatal(err)
	}
	if len(service.List(ctx, "user-1", true)) != 1 {
		t.Fatal("unread list is incorrect")
	}
}
func TestMarkAllAndDelete(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	first, _ := service.Create(ctx, "user-1", KindExam, "Exam", "Message")
	_, _ = service.Create(ctx, "user-1", KindSchedule, "Schedule", "Message")
	if service.MarkAllRead(ctx, "user-1") != 2 {
		t.Fatal("mark all count is incorrect")
	}
	if service.UnreadCount("user-1") != 0 {
		t.Fatal("notifications remain unread")
	}
	if err := service.Delete(ctx, "user-1", first.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, "user-1", first.ID); err != ErrNotFound {
		t.Fatal("deleted notification should be missing")
	}
}
func TestNotificationsArePrivate(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	item, _ := service.Create(ctx, "user-1", KindMaintenance, "Maintenance", "Room closed")
	if _, err := service.Get(ctx, "user-2", item.ID); err != ErrNotFound {
		t.Fatal("notification leaked to another user")
	}
	if err := service.Delete(ctx, "user-2", item.ID); err != ErrNotFound {
		t.Fatal("another user deleted notification")
	}
}
