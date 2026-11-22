-- name: ListSchools :many
SELECT id, name, code FROM schools ORDER BY code;
-- name: CreateSchool :one
INSERT INTO schools (name, code) VALUES ($1, $2) RETURNING id, name, code;
-- name: UpdateSchool :one
UPDATE schools SET name = $2, code = $3 WHERE id = $1 RETURNING id, name, code;
-- name: DeleteSchool :execrows
DELETE FROM schools WHERE id = $1;

-- A school_id of 0 means none.
-- name: ListDepartments :many
SELECT id, name, code, COALESCE(school_id, 0)::bigint AS school_id, kind, max_weekly_sessions FROM departments ORDER BY code;
-- name: CreateDepartment :one
INSERT INTO departments (name, code, school_id, kind)
VALUES (sqlc.arg(name), sqlc.arg(code), NULLIF(sqlc.arg(school_id)::bigint, 0), sqlc.arg(kind))
RETURNING id, name, code, COALESCE(school_id, 0)::bigint AS school_id, kind;
-- name: UpdateDepartment :one
UPDATE departments SET name = sqlc.arg(name), code = sqlc.arg(code),
    school_id = NULLIF(sqlc.arg(school_id)::bigint, 0), kind = sqlc.arg(kind)
WHERE id = sqlc.arg(id)
RETURNING id, name, code, COALESCE(school_id, 0)::bigint AS school_id, kind;
-- name: DeleteDepartment :execrows
DELETE FROM departments WHERE id = $1;

-- name: ListPrograms :many
SELECT id, department_id, name, code, level, semesters FROM programs ORDER BY code;
-- name: CreateProgram :one
INSERT INTO programs (department_id, name, code, level, semesters) VALUES ($1, $2, $3, $4, $5)
RETURNING id, department_id, name, code, level, semesters;
-- name: UpdateProgram :one
-- A program cannot be shortened below a semester one of its sections is in.
UPDATE programs SET department_id = $2, name = $3, code = $4, level = $5, semesters = $6
WHERE programs.id = $1
  AND NOT EXISTS (SELECT 1 FROM student_sections s WHERE s.program_id = $1 AND s.semester > $6)
RETURNING id, department_id, name, code, level, semesters;
-- name: GetProgramSemesters :one
SELECT semesters FROM programs WHERE id = $1;
-- name: DeleteProgram :execrows
DELETE FROM programs WHERE id = $1;

-- name: ListCourses :many
SELECT id, department_id, code, title, credits::float8 AS credits, requires_lab FROM courses ORDER BY code;
-- name: CreateCourse :one
INSERT INTO courses (department_id, code, title, credits, requires_lab)
VALUES (sqlc.arg(department_id), sqlc.arg(code), sqlc.arg(title), sqlc.arg(credits)::float8, sqlc.arg(requires_lab))
RETURNING id, department_id, code, title, credits::float8 AS credits, requires_lab;
-- name: UpdateCourse :one
UPDATE courses SET department_id = sqlc.arg(department_id), code = sqlc.arg(code), title = sqlc.arg(title),
    credits = sqlc.arg(credits)::float8, requires_lab = sqlc.arg(requires_lab)
WHERE id = sqlc.arg(id)
RETURNING id, department_id, code, title, credits::float8 AS credits, requires_lab;
-- name: DeleteCourse :execrows
DELETE FROM courses WHERE id = $1;

-- name: ListSections :many
SELECT id, program_id, name, semester, student_count, session FROM student_sections
ORDER BY program_id, session DESC, semester, name;
-- name: CreateSection :one
INSERT INTO student_sections (program_id, name, semester, student_count, session) VALUES ($1, $2, $3, $4, $5)
RETURNING id, program_id, name, semester, student_count, session;
-- name: UpdateSection :one
UPDATE student_sections SET program_id = $2, name = $3, semester = $4, student_count = $5, session = $6 WHERE id = $1
RETURNING id, program_id, name, semester, student_count, session;
-- name: DeleteSection :execrows
DELETE FROM student_sections WHERE id = $1;

-- name: ListStudents :many
-- Active students, with their enrolment where one is recorded.
SELECT u.id::text AS id, u.full_name, u.email::text AS email,
       COALESCE(sp.registration_no, '')::text AS registration_no, COALESCE(sp.section_id, 0)::bigint AS section_id
FROM users u
JOIN roles r ON r.id = u.role_id
LEFT JOIN student_profiles sp ON sp.user_id = u.id
WHERE r.name = 'student' AND u.is_active
ORDER BY sp.registration_no NULLS FIRST, u.full_name;
-- name: Enrol :execrows
INSERT INTO student_profiles (user_id, registration_no, section_id)
SELECT u.id, sqlc.arg(registration_no), sqlc.arg(section_id) FROM users u JOIN roles r ON r.id = u.role_id
WHERE u.id = sqlc.arg(user_id)::text::uuid AND r.name = 'student' AND u.is_active
ON CONFLICT (user_id) DO UPDATE SET registration_no = EXCLUDED.registration_no, section_id = EXCLUDED.section_id;
-- name: Unenrol :execrows
DELETE FROM student_profiles WHERE user_id = sqlc.arg(user_id)::text::uuid;
-- name: GetEnrolment :one
SELECT sp.registration_no, sp.section_id, s.name AS section_name, s.session, s.semester,
       p.code AS program_code, p.name AS program_name, d.name AS department_name
FROM student_profiles sp
JOIN student_sections s ON s.id = sp.section_id
JOIN programs p ON p.id = s.program_id
JOIN departments d ON d.id = p.department_id
WHERE sp.user_id = sqlc.arg(user_id)::text::uuid;

-- name: ListTerms :many
SELECT id, name, starts_on::text AS starts_on, ends_on::text AS ends_on FROM academic_terms ORDER BY starts_on DESC;
-- name: CreateTerm :one
INSERT INTO academic_terms (name, starts_on, ends_on)
VALUES (sqlc.arg(name), sqlc.arg(starts_on)::text::date, sqlc.arg(ends_on)::text::date)
RETURNING id, name, starts_on::text AS starts_on, ends_on::text AS ends_on;
-- name: UpdateTerm :one
UPDATE academic_terms SET name = sqlc.arg(name), starts_on = sqlc.arg(starts_on)::text::date, ends_on = sqlc.arg(ends_on)::text::date
WHERE id = sqlc.arg(id)
RETURNING id, name, starts_on::text AS starts_on, ends_on::text AS ends_on;
-- name: DeleteTerm :execrows
DELETE FROM academic_terms WHERE id = $1;

-- name: ListEvents :many
SELECT id, term_id, name, kind, event_date::text AS date FROM academic_events WHERE term_id = $1 ORDER BY event_date, id;
-- name: CreateEvent :one
INSERT INTO academic_events (term_id, name, kind, event_date)
SELECT t.id, sqlc.arg(name), sqlc.arg(kind), sqlc.arg(date)::text::date FROM academic_terms t
WHERE t.id = sqlc.arg(term_id) AND sqlc.arg(date)::text::date BETWEEN t.starts_on AND t.ends_on
RETURNING id, term_id, name, kind, event_date::text AS date;
-- name: DeleteEvent :execrows
DELETE FROM academic_events WHERE id = $1;

-- name: ListOfferings :many
SELECT o.id, o.term_id, o.course_id, o.section_id, o.faculty_id::text AS faculty_id, o.weekly_sessions,
       c.code AS course_code, c.title AS course_title, c.requires_lab,
       p.code AS program_code, s.name AS section_name, s.session, s.student_count, u.full_name AS faculty_name
FROM course_offerings o
JOIN courses c ON c.id = o.course_id
JOIN student_sections s ON s.id = o.section_id
JOIN programs p ON p.id = s.program_id
JOIN users u ON u.id = o.faculty_id
WHERE (sqlc.narg(term_id)::bigint IS NULL OR o.term_id = sqlc.narg(term_id))
ORDER BY o.term_id, c.code, s.name;
-- name: GetOffering :one
SELECT id, course_id, section_id, faculty_id::text AS faculty_id, term_id, weekly_sessions FROM course_offerings WHERE id = $1;
-- name: CreateOffering :one
INSERT INTO course_offerings (course_id, section_id, faculty_id, term_id, weekly_sessions)
VALUES (sqlc.arg(course_id), sqlc.arg(section_id), sqlc.arg(faculty_id)::text::uuid, sqlc.arg(term_id), sqlc.arg(weekly_sessions))
RETURNING id, course_id, section_id, faculty_id::text AS faculty_id, term_id, weekly_sessions;
-- name: DeleteOffering :execrows
DELETE FROM course_offerings WHERE id = $1;
