-- name: GetTeacher :one
-- Locks the user row so two offerings cannot both pass the workload check.
SELECT u.id::text AS id, u.full_name, r.name AS role, u.is_active
FROM users u JOIN roles r ON r.id = u.role_id
WHERE u.id = sqlc.arg(id)::text::uuid FOR UPDATE OF u;

-- name: ListFaculty :many
SELECT u.id::text AS id, u.full_name, u.email::text AS email, p.max_weekly_sessions,
       d.max_weekly_sessions AS department_max_weekly_sessions,
       teacher_weekly_limit(p.max_weekly_sessions, d.max_weekly_sessions)::int AS weekly_limit
FROM users u JOIN roles r ON r.id = u.role_id
LEFT JOIN faculty_profiles p ON p.user_id = u.id
LEFT JOIN departments d ON d.id = u.department_id
WHERE u.is_active AND r.name IN ('faculty', 'hod')
ORDER BY u.full_name;

-- name: WeeklyLimit :one
-- The limit that applies to a teacher: see teacher_weekly_limit.
SELECT teacher_weekly_limit(p.max_weekly_sessions, d.max_weekly_sessions)::int AS weekly_limit
FROM users u
LEFT JOIN faculty_profiles p ON p.user_id = u.id
LEFT JOIN departments d ON d.id = u.department_id
WHERE u.id = sqlc.arg(user_id)::text::uuid;

-- name: TermWeeklyLimits :many
-- The limit of every teacher with an offering in the term.
SELECT u.id::text AS id, u.full_name,
       teacher_weekly_limit(p.max_weekly_sessions, d.max_weekly_sessions)::int AS weekly_limit
FROM users u
LEFT JOIN faculty_profiles p ON p.user_id = u.id
LEFT JOIN departments d ON d.id = u.department_id
WHERE u.id IN (SELECT faculty_id FROM course_offerings WHERE term_id = sqlc.arg(term_id))
ORDER BY u.full_name;

-- name: UserDepartment :one
SELECT COALESCE(department_id, 0)::bigint AS department_id FROM users WHERE id = sqlc.arg(user_id)::text::uuid;

-- name: SetDepartmentMaxSessions :execrows
UPDATE departments SET max_weekly_sessions = sqlc.narg(max_weekly_sessions) WHERE id = sqlc.arg(id);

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

-- name: GetPreference :one
SELECT user_id::text AS user_id, preferred_weekdays, preferred_start, preferred_end, weight, updated_at
FROM faculty_preferences WHERE user_id = sqlc.arg(user_id)::text::uuid;

-- name: SetPreference :one
INSERT INTO faculty_preferences (user_id, preferred_weekdays, preferred_start, preferred_end, weight)
VALUES (sqlc.arg(user_id)::text::uuid, sqlc.arg(preferred_weekdays)::smallint[], sqlc.narg(preferred_start), sqlc.narg(preferred_end), sqlc.arg(weight))
ON CONFLICT (user_id) DO UPDATE SET preferred_weekdays = EXCLUDED.preferred_weekdays,
    preferred_start = EXCLUDED.preferred_start, preferred_end = EXCLUDED.preferred_end,
    weight = EXCLUDED.weight, updated_at = now()
RETURNING user_id::text AS user_id, preferred_weekdays, preferred_start, preferred_end, weight, updated_at;

-- name: ClearPreference :execrows
DELETE FROM faculty_preferences WHERE user_id = sqlc.arg(user_id)::text::uuid;

-- name: ListTermPreferences :many
-- The preferences of every teacher with an offering in the term.
SELECT user_id::text AS user_id, preferred_weekdays, preferred_start, preferred_end, weight
FROM faculty_preferences
WHERE user_id IN (SELECT faculty_id FROM course_offerings WHERE term_id = sqlc.arg(term_id))
ORDER BY user_id;
