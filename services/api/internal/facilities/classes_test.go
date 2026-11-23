package facilities

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"campusflow/services/api/internal/store/pgtest"
)

// TestBookingAvoidsClasses checks that a room cannot be booked over a class
// the published timetable holds there, in campus time.
func TestBookingAvoidsClasses(t *testing.T) {
	pool := pgtest.Migrated(t)
	ctx := context.Background()
	one := func(query string, args ...any) string {
		t.Helper()
		var value string
		if err := pool.QueryRow(ctx, query, args...).Scan(&value); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return value
	}
	user := func(email string) string {
		return one(`INSERT INTO users (email, full_name, role_id, password_hash)
			VALUES ($1, 'Test', (SELECT id FROM roles WHERE name = 'faculty'), 'x') RETURNING id::text`, email)
	}
	teacher, reviewer := user("t@example.com"), user("r@example.com")
	dhaka := time.FixedZone("Asia/Dhaka", 6*60*60)
	// The term runs from next week for a month; its first Sunday is the day
	// the class falls on.
	sunday := time.Now().In(dhaka).AddDate(0, 0, 7)
	for sunday.Weekday() != time.Sunday {
		sunday = sunday.AddDate(0, 0, 1)
	}
	sunday = time.Date(sunday.Year(), sunday.Month(), sunday.Day(), 0, 0, 0, 0, dhaka)
	term := one(`INSERT INTO academic_terms (name, starts_on, ends_on) VALUES ('Term', $1::date, $2::date) RETURNING id::text`,
		sunday.Format("2006-01-02"), sunday.AddDate(0, 1, 0).Format("2006-01-02"))

	store := NewPostgresStore(pool)
	store.Location = dhaka
	service := NewServiceWithStore(store)
	room, err := service.Create(ctx, Input{Name: "C 204", Code: "C-204", Capacity: 60})
	if err != nil {
		t.Fatal(err)
	}
	other, err := service.Create(ctx, Input{Name: "C 205", Code: "C-205", Capacity: 60})
	if err != nil {
		t.Fatal(err)
	}
	// Sunday (weekday 7) 09:00-10:00 in room C-204.
	sessions := fmt.Sprintf(`[{"offering_id": 1, "slot": {"weekday": 7, "start": 540, "end": 600, "room_id": %d}}]`, room.ID)
	job := one(`INSERT INTO schedule_jobs (term_id, requested_by, status, request) VALUES ($1, $2, 'completed', '{}') RETURNING id::text`, term, teacher)
	timetable := one(`INSERT INTO timetables (job_id, term_id, status, sessions, score, created_by, reviewed_by, reviewed_at)
		VALUES ($1, $2, 'approved', $3, 0, $4, $5, now()) RETURNING id::text`, job, term, sessions, teacher, reviewer)

	at := func(day time.Time, hour, minute int) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, dhaka)
	}
	book := func(roomID int64, start, end time.Time) error {
		_, err := service.Reserve(ctx, roomID, teacher, start, end, "Club meeting", false)
		return err
	}

	// Before it is published the timetable holds nothing.
	if err := book(room.ID, at(sunday, 9, 0), at(sunday, 9, 30)); err != nil {
		t.Fatalf("booking over an unpublished timetable: %v", err)
	}
	one(`UPDATE timetables SET status = 'published', published_by = $2, published_at = now() WHERE id = $1 RETURNING id::text`, timetable, reviewer)

	nextSunday := sunday.AddDate(0, 0, 7)
	for _, test := range []struct {
		name       string
		room       int64
		start, end time.Time
		want       error
	}{
		{"same time", room.ID, at(nextSunday, 9, 0), at(nextSunday, 10, 0), ErrClassClash},
		{"overlapping the end", room.ID, at(nextSunday, 9, 45), at(nextSunday, 11, 0), ErrClassClash},
		{"overnight across the class", room.ID, at(nextSunday.AddDate(0, 0, -1), 20, 0), at(nextSunday, 9, 30), ErrClassClash},
		{"right after", room.ID, at(nextSunday, 10, 0), at(nextSunday, 11, 0), nil},
		{"right before", room.ID, at(nextSunday, 8, 0), at(nextSunday, 9, 0), nil},
		{"another day", room.ID, at(nextSunday.AddDate(0, 0, 1), 9, 0), at(nextSunday.AddDate(0, 0, 1), 10, 0), nil},
		{"another room", other.ID, at(nextSunday, 9, 0), at(nextSunday, 10, 0), nil},
		{"after the term", room.ID, at(sunday.AddDate(0, 2, 0), 9, 0), at(sunday.AddDate(0, 2, 0), 10, 0), nil},
	} {
		if err := book(test.room, test.start, test.end); !errors.Is(err, test.want) {
			t.Errorf("%s: got %v, want %v", test.name, err, test.want)
		}
	}
}
