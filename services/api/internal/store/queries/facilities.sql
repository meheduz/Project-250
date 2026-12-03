-- name: CreateFacility :one
INSERT INTO facilities (name, code, capacity, is_laboratory)
VALUES ($1, $2, $3, $4)
RETURNING id, name, code, capacity, is_laboratory, is_active;

-- name: GetFacility :one
SELECT id, name, code, capacity, is_laboratory, is_active FROM facilities WHERE id = $1;

-- name: ListFacilities :many
SELECT id, name, code, capacity, is_laboratory, is_active FROM facilities ORDER BY id;

-- name: UpdateFacility :one
UPDATE facilities SET name = $2, code = $3, capacity = $4, is_laboratory = $5, is_active = $6
WHERE id = $1
RETURNING id, name, code, capacity, is_laboratory, is_active;

-- name: CreateReservation :one
INSERT INTO facility_reservations (facility_id, reserved_by, starts_at, ends_at, purpose, status)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, facility_id, reserved_by, starts_at, ends_at, purpose, status;

-- name: GetReservation :one
SELECT id, facility_id, reserved_by, starts_at, ends_at, purpose, status FROM facility_reservations WHERE id = $1;

-- name: DeleteReservation :execrows
DELETE FROM facility_reservations WHERE id = $1;

-- name: ListReservations :many
SELECT id, facility_id, reserved_by, starts_at, ends_at, purpose, status
FROM facility_reservations
WHERE facility_id = $1 AND starts_at < sqlc.arg(until) AND sqlc.arg(since) < ends_at
ORDER BY starts_at;

-- name: LockFacility :one
SELECT id FROM facilities WHERE id = $1 FOR UPDATE;

-- name: ApproveReservation :one
UPDATE facility_reservations
SET status = 'approved', decided_by = $2, decided_at = now()
WHERE id = $1 AND status = 'pending'
RETURNING id, facility_id, reserved_by, starts_at, ends_at, purpose, status;

-- name: ListPendingReservations :many
-- Requests that have not started yet, soonest first, with what a reviewer
-- needs to decide: the room and who asked.
SELECT r.id, r.facility_id, r.reserved_by, r.starts_at, r.ends_at, r.purpose, r.status,
       f.name AS facility_name, f.code AS facility_code, u.full_name AS requester_name
FROM facility_reservations r
JOIN facilities f ON f.id = r.facility_id
JOIN users u ON u.id = r.reserved_by
WHERE r.status = 'pending' AND r.ends_at > now()
ORDER BY r.starts_at
LIMIT 200;

-- name: ListUserReservations :many
SELECT r.id, r.facility_id, r.reserved_by, r.starts_at, r.ends_at, r.purpose, r.status,
       f.name AS facility_name, f.code AS facility_code, ''::text AS requester_name
FROM facility_reservations r
JOIN facilities f ON f.id = r.facility_id
WHERE r.reserved_by = $1 AND r.ends_at > now()
ORDER BY r.starts_at
LIMIT 200;

-- name: ClassInRoom :one
-- Whether a published timetable whose term covers the day has a class in the
-- room on that weekday (1 = Monday) overlapping [start_minute, end_minute).
SELECT EXISTS (
    SELECT 1
    FROM timetables t
    JOIN academic_terms a ON a.id = t.term_id
    CROSS JOIN LATERAL jsonb_array_elements(t.sessions) AS s(session)
    WHERE t.status = 'published'
      AND sqlc.arg(day)::date BETWEEN a.starts_on AND a.ends_on
      AND (s.session -> 'slot' ->> 'room_id')::bigint = sqlc.arg(facility_id)::bigint
      AND (s.session -> 'slot' ->> 'weekday')::int = sqlc.arg(weekday)::int
      AND (s.session -> 'slot' ->> 'start')::int < sqlc.arg(end_minute)::int
      AND (s.session -> 'slot' ->> 'end')::int > sqlc.arg(start_minute)::int
) AS clash;

-- name: SectionClassAt :one
-- Whether a published timetable whose term covers the day gives the section a
-- class on that weekday overlapping [start_minute, end_minute).
SELECT EXISTS (
    SELECT 1
    FROM timetables t
    JOIN academic_terms a ON a.id = t.term_id
    CROSS JOIN LATERAL jsonb_array_elements(t.sessions) AS s(session)
    JOIN course_offerings o ON o.id = (s.session ->> 'offering_id')::bigint
    WHERE t.status = 'published'
      AND sqlc.arg(day)::date BETWEEN a.starts_on AND a.ends_on
      AND o.section_id = sqlc.arg(section_id)::bigint
      AND (s.session -> 'slot' ->> 'weekday')::int = sqlc.arg(weekday)::int
      AND (s.session -> 'slot' ->> 'start')::int < sqlc.arg(end_minute)::int
      AND (s.session -> 'slot' ->> 'end')::int > sqlc.arg(start_minute)::int
) AS clash;
