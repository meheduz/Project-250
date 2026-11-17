-- name: RoutineSection :one
SELECT s.id, s.name, s.session, s.semester, p.code AS program_code, p.name AS program_name, d.name AS department_name
FROM student_sections s
JOIN programs p ON p.id = s.program_id
JOIN departments d ON d.id = p.department_id
WHERE s.id = $1;

-- name: RoutineTerm :one
SELECT id, name FROM academic_terms WHERE id = $1;

-- name: RoutineOfferings :many
SELECT o.id, c.code AS course_code, c.title AS course_title, o.faculty_id::text AS faculty_id, u.full_name AS faculty_name
FROM course_offerings o
JOIN courses c ON c.id = o.course_id
JOIN users u ON u.id = o.faculty_id
WHERE o.term_id = sqlc.arg(term_id) AND o.section_id = sqlc.arg(section_id);

-- name: RoutineRooms :many
SELECT id, code, name FROM facilities WHERE id = ANY(sqlc.arg(ids)::bigint[]);

-- name: RoutineStudentSection :one
SELECT section_id FROM student_profiles WHERE user_id = sqlc.arg(user_id)::text::uuid;

-- name: RoutineTaughtSections :many
SELECT DISTINCT s.id, s.name, s.session, p.code AS program_code
FROM course_offerings o
JOIN student_sections s ON s.id = o.section_id
JOIN programs p ON p.id = s.program_id
WHERE o.term_id = sqlc.arg(term_id) AND o.faculty_id = sqlc.arg(faculty_id)::text::uuid
ORDER BY p.code, s.session, s.name;
