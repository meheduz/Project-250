-- name: GetTeacher :one
-- Locks the user row so two offerings cannot both pass the workload check.
SELECT u.id::text AS id, u.full_name, r.name AS role, u.is_active
FROM users u JOIN roles r ON r.id = u.role_id
WHERE u.id = sqlc.arg(id)::text::uuid FOR UPDATE OF u;

-- name: ListFaculty :many
SELECT u.id::text AS id, u.full_name, u.email::text AS email, p.max_weekly_sessions
FROM users u JOIN roles r ON r.id = u.role_id
LEFT JOIN faculty_profiles p ON p.user_id = u.id
WHERE u.is_active AND r.name IN ('faculty', 'hod')
ORDER BY u.full_name;

-- name: GetMaxSessions :one
SELECT max_weekly_sessions FROM faculty_profiles WHERE user_id = sqlc.arg(user_id)::text::uuid;

-- name: SetMaxSessions :exec
INSERT INTO faculty_profiles (user_id, max_weekly_sessions)
VALUES (sqlc.arg(user_id)::text::uuid, sqlc.arg(max_weekly_sessions))
ON CONFLICT (user_id) DO UPDATE SET max_weekly_sessions = EXCLUDED.max_weekly_sessions;

-- name: AssignedSessions :one
SELECT COALESCE(SUM(weekly_sessions), 0)::int AS total FROM course_offerings
WHERE faculty_id = sqlc.arg(user_id)::text::uuid AND term_id = sqlc.arg(term_id);

-- name: ListAvailability :many
SELECT id, user_id::text AS user_id, weekday, start_minute, end_minute FROM faculty_availability
WHERE user_id = sqlc.arg(user_id)::text::uuid ORDER BY weekday, start_minute;

-- name: ListTermAvailability :many
SELECT a.user_id::text AS user_id, a.weekday, a.start_minute, a.end_minute FROM faculty_availability a
WHERE a.user_id IN (SELECT faculty_id FROM course_offerings WHERE term_id = $1)
ORDER BY a.user_id, a.weekday, a.start_minute;

-- name: AddAvailability :one
INSERT INTO faculty_availability (user_id, weekday, start_minute, end_minute)
VALUES (sqlc.arg(user_id)::text::uuid, sqlc.arg(weekday), sqlc.arg(start_minute), sqlc.arg(end_minute))
RETURNING id, user_id::text AS user_id, weekday, start_minute, end_minute;

-- name: RemoveAvailability :execrows
DELETE FROM faculty_availability WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id)::text::uuid;
