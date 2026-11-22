-- name: RoomUsageReport :many
-- Booked hours per active room inside [since, until). A room without bookings
-- still has one joined row; LEAST and GREATEST skip its NULLs, so filter it out.
SELECT f.id, f.name, f.code,
       COUNT(r.id) AS bookings,
       COALESCE(SUM(EXTRACT(EPOCH FROM (LEAST(r.ends_at, sqlc.arg(until)::timestamptz) - GREATEST(r.starts_at, sqlc.arg(since)::timestamptz))) / 3600) FILTER (WHERE r.id IS NOT NULL), 0)::float8 AS booked_hours
FROM facilities f
LEFT JOIN facility_reservations r ON r.facility_id = f.id AND r.status = 'approved'
    AND r.starts_at < sqlc.arg(until)::timestamptz AND r.ends_at > sqlc.arg(since)::timestamptz
WHERE f.is_active
GROUP BY f.id
ORDER BY booked_hours DESC, f.code;

-- name: WorkloadReport :many
SELECT u.id::text AS id, u.full_name, p.max_weekly_sessions,
       COALESCE(d.code, '')::text AS department_code,
       d.max_weekly_sessions AS department_max_weekly_sessions,
       teacher_weekly_limit(p.max_weekly_sessions, d.max_weekly_sessions)::int AS weekly_limit,
       COALESCE(SUM(o.weekly_sessions), 0)::int AS assigned_sessions
FROM users u JOIN roles r ON r.id = u.role_id
LEFT JOIN faculty_profiles p ON p.user_id = u.id
LEFT JOIN departments d ON d.id = u.department_id
LEFT JOIN course_offerings o ON o.faculty_id = u.id AND o.term_id = sqlc.arg(term_id)
WHERE u.is_active AND r.name IN ('faculty', 'hod')
GROUP BY u.id, p.max_weekly_sessions, d.code, d.max_weekly_sessions
ORDER BY assigned_sessions DESC, u.full_name;

-- name: EquipmentReport :many
SELECT state, COUNT(*) AS total FROM equipment GROUP BY state ORDER BY state;

-- name: OverdueLoans :one
SELECT COUNT(*) FROM equipment_loans WHERE returned_at IS NULL AND due_at < now();

-- name: MaintenanceReport :many
SELECT status, priority, COUNT(*) AS total FROM maintenance_requests GROUP BY status, priority ORDER BY status, priority;
