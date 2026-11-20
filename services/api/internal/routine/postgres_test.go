package routine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	"campusflow/services/api/internal/store/dbgen"
	"campusflow/services/api/internal/store/pgtest"
)

// TestPostgres runs the routine against the real queries: a published
// timetable with classes for two sections, read by a student, their teacher
// and another section's student.
func TestPostgres(t *testing.T) {
	pool := pgtest.Migrated(t)
	ctx := context.Background()
	one := func(query string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return id
	}
	user := func(email, role string) string {
		return one(`INSERT INTO users (email, full_name, role_id, password_hash)
			VALUES ($1, $2, (SELECT id FROM roles WHERE name = $3), 'x') RETURNING id::text`, email, "Teacher "+email[:2], role)
	}
	department := one(`INSERT INTO departments (name, code) VALUES ('Computer Science and Engineering', 'CSE') RETURNING id::text`)
	program := one(`INSERT INTO programs (department_id, name, code) VALUES ($1, 'BSc in CSE', 'CSE') RETURNING id::text`, department)
	sectionA := one(`INSERT INTO student_sections (program_id, name, semester, student_count, session) VALUES ($1, 'A', 1, 60, '2025-26') RETURNING id::text`, program)
	sectionB := one(`INSERT INTO student_sections (program_id, name, semester, student_count, session) VALUES ($1, 'B', 1, 60, '2025-26') RETURNING id::text`, program)
	course := one(`INSERT INTO courses (department_id, code, title, credits) VALUES ($1, 'CSE101', 'Structured Programming', 3) RETURNING id::text`, department)
	term := one(`INSERT INTO academic_terms (name, starts_on, ends_on) VALUES ('Semester 1, 2027', '2027-01-03', '2027-06-30') RETURNING id::text`)
	room := one(`INSERT INTO facilities (name, code, capacity) VALUES ('IICT Room 101', 'IICT-101', 60) RETURNING id::text`)
	teacher, other := user("t1@example.com", "faculty"), user("t2@example.com", "faculty")
	studentA, studentB := user("sa@example.com", "student"), user("sb@example.com", "student")
	one(`INSERT INTO student_profiles (user_id, registration_no, section_id) VALUES ($1, '2025331001', $2) RETURNING section_id::text`, studentA, sectionA)
	one(`INSERT INTO student_profiles (user_id, registration_no, section_id) VALUES ($1, '2025331002', $2) RETURNING section_id::text`, studentB, sectionB)
	offeringA := one(`INSERT INTO course_offerings (course_id, section_id, faculty_id, term_id, weekly_sessions) VALUES ($1, $2, $3, $4, 2) RETURNING id::text`, course, sectionA, teacher, term)
	offeringB := one(`INSERT INTO course_offerings (course_id, section_id, faculty_id, term_id, weekly_sessions) VALUES ($1, $2, $3, $4, 1) RETURNING id::text`, course, sectionB, other, term)
	sessions := fmt.Sprintf(`[{"offering_id":%[1]s,"slot":{"weekday":7,"start":540,"end":600,"room_id":%[3]s}},
		{"offering_id":%[1]s,"slot":{"weekday":2,"start":600,"end":660,"room_id":%[3]s}},
		{"offering_id":%[2]s,"slot":{"weekday":1,"start":540,"end":600,"room_id":%[3]s}}]`, offeringA, offeringB, room)
	job := one(`INSERT INTO schedule_jobs (term_id, requested_by, status, request) VALUES ($1, $2, 'completed', '{}') RETURNING id::text`, term, teacher)
	one(`INSERT INTO timetables (job_id, term_id, status, sessions, score, created_by, reviewed_by, reviewed_at, published_by, published_at) VALUES ($1, $2, 'published', $3, 0, $4, $5, now(), $5, now()) RETURNING id::text`, job, term, sessions, teacher, other)

	service := NewService(dbgen.New(pool))
	var a, termID int64
	fmt.Sscan(sectionA, &a)
	fmt.Sscan(term, &termID)
	item, err := service.Get(ctx, studentA, "student", a, termID)
	if err != nil {
		t.Fatal(err)
	}
	if item.Section.Label != "CSE A (2025-26)" || item.Section.Department != "Computer Science and Engineering" || len(item.Entries) != 2 {
		t.Fatalf("routine: %+v", item)
	}
	if item.Days[0].Name != "Sunday" || item.Days[0].Cells[0][0].RoomCode != "IICT-101" || item.Days[0].Cells[0][0].Teacher != "Teacher t1" {
		t.Fatalf("days: %+v", item.Days)
	}
	if _, err := service.Get(ctx, teacher, "faculty", a, termID); err != nil {
		t.Fatalf("teacher: %v", err)
	}
	for _, reader := range []struct{ user, role string }{{studentB, "student"}, {other, "faculty"}} {
		if _, err := service.Get(ctx, reader.user, reader.role, a, termID); !errors.Is(err, ErrForbidden) {
			t.Fatalf("%s: got %v", reader.role, err)
		}
	}
	choices, err := service.Choices(ctx, teacher, "faculty", termID)
	if err != nil || len(choices) != 1 || choices[0].SectionID != a {
		t.Fatalf("choices: %+v %v", choices, err)
	}
	if file := PDF(item); !bytes.Contains(file, []byte("(CSE101)")) {
		t.Fatal("PDF lacks the course")
	}
}
