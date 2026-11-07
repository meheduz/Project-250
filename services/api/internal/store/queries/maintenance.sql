-- name: ListMaintenance :many
-- With viewer set, only requests that user reported or is assigned to.
SELECT m.id, m.facility_id, f.name AS room_name, m.reporter_id::text AS reporter_id, r.full_name AS reporter_name,
       COALESCE(m.assignee_id::text, '')::text AS assignee_id, a.full_name AS assignee_name,
       m.title, m.description, m.priority, m.status, m.resolution, m.created_at, m.updated_at
FROM maintenance_requests m
JOIN facilities f ON f.id = m.facility_id
JOIN users r ON r.id = m.reporter_id
LEFT JOIN users a ON a.id = m.assignee_id
WHERE (sqlc.narg(viewer)::text IS NULL
    OR m.reporter_id = sqlc.narg(viewer)::text::uuid OR m.assignee_id = sqlc.narg(viewer)::text::uuid)
ORDER BY m.created_at DESC LIMIT 200;

-- name: CreateMaintenance :one
INSERT INTO maintenance_requests (facility_id, reporter_id, title, description, priority)
VALUES (sqlc.arg(facility_id), sqlc.arg(reporter_id)::text::uuid, sqlc.arg(title), sqlc.arg(description), sqlc.arg(priority))
RETURNING id, status;

-- name: LockMaintenance :one
SELECT id, title, status, reporter_id::text AS reporter_id, COALESCE(assignee_id::text, '')::text AS assignee_id
FROM maintenance_requests WHERE id = $1 FOR UPDATE;

-- name: UpdateMaintenance :exec
UPDATE maintenance_requests SET status = sqlc.arg(status),
    assignee_id = NULLIF(sqlc.arg(assignee_id)::text, '')::uuid,
    resolution = CASE WHEN sqlc.arg(resolution)::text = '' THEN resolution ELSE sqlc.arg(resolution)::text END,
    updated_at = now()
WHERE id = sqlc.arg(id);
