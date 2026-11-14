-- name: SetCalendarFeed :one
INSERT INTO calendar_feeds (user_id, token_hash) VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE SET token_hash = EXCLUDED.token_hash, created_at = now(), last_used_at = NULL
RETURNING created_at;

-- name: GetCalendarFeed :one
SELECT created_at, last_used_at FROM calendar_feeds WHERE user_id = $1;

-- name: DeleteCalendarFeed :execrows
DELETE FROM calendar_feeds WHERE user_id = $1;

-- name: CalendarFeedOwner :one
-- Resolves a feed token to an active account and marks the feed as used.
UPDATE calendar_feeds f SET last_used_at = now()
FROM users u JOIN roles r ON r.id = u.role_id
WHERE f.token_hash = $1 AND u.id = f.user_id AND u.is_active
RETURNING u.id, u.full_name, r.name AS role;

-- name: CalendarTerms :many
-- Terms that have not ended more than a week ago, with their published
-- timetable when there is one.
SELECT t.id, t.name, t.starts_on, t.ends_on, tt.sessions
FROM academic_terms t
LEFT JOIN timetables tt ON tt.term_id = t.id AND tt.status = 'published'
WHERE t.ends_on >= current_date - 7
ORDER BY t.starts_on;

-- name: CalendarOfferings :many
-- Offerings the user teaches, or that their section takes.
SELECT o.id, o.term_id, c.code AS course_code, c.title AS course_title,
       s.name AS section_name, u.full_name AS faculty_name
FROM course_offerings o
JOIN courses c ON c.id = o.course_id
JOIN student_sections s ON s.id = o.section_id
JOIN users u ON u.id = o.faculty_id
WHERE o.faculty_id = sqlc.arg(user_id)
   OR o.section_id = (SELECT p.section_id FROM student_profiles p WHERE p.user_id = sqlc.arg(user_id));

-- name: CalendarFacilities :many
SELECT id, name, code FROM facilities;

-- name: CalendarExams :many
-- Published exams for the user's offerings or section, from 30 days ago.
SELECT e.id, e.starts_at, e.ends_at, c.code AS course_code, c.title AS course_title, f.name AS facility_name
FROM exams e
JOIN course_offerings o ON o.id = e.offering_id
JOIN courses c ON c.id = o.course_id
JOIN facilities f ON f.id = e.facility_id
WHERE e.status = 'published' AND e.ends_at >= now() - interval '30 days'
  AND (o.faculty_id = sqlc.arg(user_id)
       OR e.section_id = (SELECT p.section_id FROM student_profiles p WHERE p.user_id = sqlc.arg(user_id)))
ORDER BY e.starts_at;

-- name: CalendarReservations :many
SELECT r.id, r.starts_at, r.ends_at, r.purpose, f.name AS facility_name
FROM facility_reservations r
JOIN facilities f ON f.id = r.facility_id
WHERE r.reserved_by = $1 AND r.status = 'approved' AND r.ends_at >= now() - interval '30 days'
ORDER BY r.starts_at;

-- name: CalendarAcademicEvents :many
SELECT e.id, e.term_id, e.name, e.kind, e.event_date
FROM academic_events e
JOIN academic_terms t ON t.id = e.term_id
WHERE t.ends_on >= current_date - 7
ORDER BY e.event_date;
