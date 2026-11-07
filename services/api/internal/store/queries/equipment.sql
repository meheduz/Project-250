-- name: ListEquipment :many
SELECT e.id, e.asset_tag, e.name, e.category, e.state, l.id AS loan_id, l.due_at,
       u.full_name AS borrower_name, COALESCE(l.borrower_id::text, '')::text AS borrower_id
FROM equipment e
LEFT JOIN equipment_loans l ON l.equipment_id = e.id AND l.returned_at IS NULL
LEFT JOIN users u ON u.id = l.borrower_id
ORDER BY e.asset_tag;

-- name: CreateEquipment :one
INSERT INTO equipment (asset_tag, name, category) VALUES ($1, $2, $3)
RETURNING id, asset_tag, name, category, state;

-- name: ChangeEquipmentState :one
-- Moves between states other than borrowed; retired is final.
UPDATE equipment SET state = sqlc.arg(state)
WHERE id = sqlc.arg(id) AND state NOT IN ('borrowed', 'retired')
RETURNING id, asset_tag, name, category, state;

-- name: LockEquipment :one
SELECT id, name, state FROM equipment WHERE id = $1 FOR UPDATE;

-- name: SetEquipmentState :exec
UPDATE equipment SET state = $2 WHERE id = $1;

-- name: CreateLoan :one
INSERT INTO equipment_loans (equipment_id, borrower_id, due_at, note)
VALUES (sqlc.arg(equipment_id), sqlc.arg(borrower_id)::text::uuid, sqlc.arg(due_at), sqlc.arg(note))
RETURNING id, equipment_id, borrower_id::text AS borrower_id, checked_out_at, due_at, returned_at, note;

-- name: ReturnLoan :one
UPDATE equipment_loans SET returned_at = now() WHERE id = $1 AND returned_at IS NULL
RETURNING id, equipment_id, borrower_id::text AS borrower_id, checked_out_at, due_at, returned_at, note;

-- name: ListLoans :many
SELECT l.id, l.equipment_id, e.asset_tag, e.name, l.borrower_id::text AS borrower_id, u.full_name AS borrower_name,
       l.checked_out_at, l.due_at, l.returned_at, l.note
FROM equipment_loans l
JOIN equipment e ON e.id = l.equipment_id
JOIN users u ON u.id = l.borrower_id
WHERE (sqlc.narg(borrower_id)::text IS NULL OR l.borrower_id = sqlc.narg(borrower_id)::text::uuid)
ORDER BY l.checked_out_at DESC LIMIT 200;
