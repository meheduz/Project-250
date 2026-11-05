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
INSERT INTO facility_reservations (facility_id, reserved_by, starts_at, ends_at, purpose)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, facility_id, reserved_by, starts_at, ends_at, purpose;

-- name: GetReservation :one
SELECT id, facility_id, reserved_by, starts_at, ends_at, purpose FROM facility_reservations WHERE id = $1;

-- name: DeleteReservation :execrows
DELETE FROM facility_reservations WHERE id = $1;

-- name: ListReservations :many
SELECT id, facility_id, reserved_by, starts_at, ends_at, purpose
FROM facility_reservations
WHERE facility_id = $1 AND starts_at < sqlc.arg(until) AND sqlc.arg(since) < ends_at
ORDER BY starts_at;

-- name: LockFacility :one
SELECT id FROM facilities WHERE id = $1 FOR UPDATE;
