package calendar

import (
	"context"
	"testing"
	"time"
)

func dates(day int) (time.Time, time.Time) {
	start := time.Date(2026, time.Month(day), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}
func TestTermLifecycle(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	start, end := dates(1)
	term, err := service.AddTerm(ctx, "Spring 2027", start, end)
	if err != nil {
		t.Fatal(err)
	}
	if len(service.ListTerms(ctx)) != 1 {
		t.Fatal("term list is wrong")
	}
	active, err := service.SetActive(ctx, term.ID)
	if err != nil || !active.Active {
		t.Fatal("term was not activated")
	}
	loaded, err := service.ActiveTerm(ctx)
	if err != nil || loaded.ID != term.ID {
		t.Fatal("active term was not found")
	}
}
func TestTermValidation(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	start, end := dates(1)
	if _, err := service.AddTerm(ctx, "", start, end); err != ErrInvalid {
		t.Fatal("empty name accepted")
	}
	if _, err := service.AddTerm(ctx, "Term", end, start); err != ErrInvalid {
		t.Fatal("invalid range accepted")
	}
	_, _ = service.AddTerm(ctx, "Term", start, end)
	if _, err := service.AddTerm(ctx, "Overlap", start.AddDate(0, 0, 2), end.AddDate(0, 0, 2)); err != ErrOverlap {
		t.Fatal("overlapping term accepted")
	}
}
func TestMultipleActiveTerms(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	firstStart, firstEnd := dates(1)
	secondStart, secondEnd := dates(3)
	first, _ := service.AddTerm(ctx, "First", firstStart, firstEnd)
	second, _ := service.AddTerm(ctx, "Second", secondStart, secondEnd)
	_, _ = service.SetActive(ctx, first.ID)
	active, _ := service.SetActive(ctx, second.ID)
	if active.ID != second.ID {
		t.Fatal("wrong active term")
	}
	if old, _ := service.GetTerm(ctx, first.ID); old.Active {
		t.Fatal("previous term remained active")
	}
}
func TestCalendarEvents(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	start, end := dates(1)
	term, _ := service.AddTerm(ctx, "Term", start, end)
	event, err := service.AddEvent(ctx, term.ID, "Midterm", "exam", start.AddDate(0, 0, 10))
	if err != nil || event.TermID != term.ID {
		t.Fatal("event creation failed")
	}
	if len(service.Events(ctx, term.ID)) != 1 {
		t.Fatal("event list is wrong")
	}
	if _, err := service.AddEvent(ctx, term.ID, "Outside", "exam", end.AddDate(0, 0, 1)); err != ErrInvalid {
		t.Fatal("outside event accepted")
	}
}
func TestMissingCalendarRecords(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	if _, err := service.GetTerm(ctx, 99); err != ErrNotFound {
		t.Fatal("missing term should fail")
	}
	if _, err := service.SetActive(ctx, 99); err != ErrNotFound {
		t.Fatal("missing active term should fail")
	}
	if _, err := service.AddEvent(ctx, 99, "Event", "exam", time.Now()); err != ErrNotFound {
		t.Fatal("missing event term should fail")
	}
}
