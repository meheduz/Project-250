-- name: ListExams :many
SELECT e.id, e.offering_id, e.section_id, e.facility_id, e.starts_at, e.ends_at, e.status,
       o.term_id, c.code AS course_code, c.title AS course_title, p.code AS program_code, s.name AS section_name, s.session,
       f.name AS room_name
FROM exams e
JOIN course_offerings o ON o.id = e.offering_id
JOIN courses c ON c.id = o.course_id
JOIN student_sections s ON s.id = e.section_id
JOIN programs p ON p.id = s.program_id
JOIN facilities f ON f.id = e.facility_id
WHERE (sqlc.arg(published_only)::boolean = false OR e.status = 'published')
ORDER BY e.starts_at, e.id;

-- name: ExamCandidate :one
SELECT o.section_id, s.student_count, c.code AS course_code
FROM course_offerings o
JOIN student_sections s ON s.id = o.section_id
JOIN courses c ON c.id = o.course_id
WHERE o.id = $1;

-- name: CreateExam :one
INSERT INTO exams (offering_id, section_id, facility_id, reservation_id, starts_at, ends_at, created_by)
VALUES (sqlc.arg(offering_id), sqlc.arg(section_id), sqlc.arg(facility_id), sqlc.arg(reservation_id)::bigint,
        sqlc.arg(starts_at), sqlc.arg(ends_at), sqlc.arg(created_by)::text::uuid)
RETURNING id, status;

-- name: GetExam :one
SELECT id, offering_id, section_id, reservation_id, status, starts_at FROM exams WHERE id = $1 FOR UPDATE;

-- name: PublishExam :exec
UPDATE exams SET status = 'published' WHERE id = $1;

-- name: CancelExam :exec
UPDATE exams SET status = 'cancelled', reservation_id = NULL WHERE id = $1;

-- name: ExamAudience :many
-- The offering's teacher and the students of its section are told about an
-- exam. Students nobody has enrolled yet are told too, so none misses one.
SELECT u.id::text AS id FROM users u
JOIN roles r ON r.id = u.role_id
JOIN course_offerings o ON o.id = $1
LEFT JOIN student_profiles sp ON sp.user_id = u.id
WHERE u.is_active AND (u.id = o.faculty_id
    OR (r.name = 'student' AND (sp.section_id IS NULL OR sp.section_id = o.section_id)));

-- name: ExamRooms :many
-- Active rooms big enough for the exam with no booking in its time, smallest
-- first. The row locks keep two concurrent allocations from picking the
-- same room.
SELECT f.id FROM facilities f
WHERE f.is_active AND f.capacity >= sqlc.arg(students)::int
  AND NOT EXISTS (
    SELECT 1 FROM facility_reservations r
    WHERE r.facility_id = f.id AND r.starts_at < sqlc.arg(ends_at) AND r.ends_at > sqlc.arg(starts_at)
  )
ORDER BY f.capacity, f.id
FOR UPDATE OF f;
