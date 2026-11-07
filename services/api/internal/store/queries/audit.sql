-- name: RecordAudit :exec
INSERT INTO audit_log (actor_id, method, route, path, status)
VALUES (NULLIF(sqlc.arg(actor_id)::text, '')::uuid, sqlc.arg(method), sqlc.arg(route), sqlc.arg(path), sqlc.arg(status));

-- name: ListAudit :many
SELECT a.id, COALESCE(a.actor_id::text, '')::text AS actor_id, u.full_name AS actor_name, a.method, a.route, a.path, a.status, a.created_at
FROM audit_log a LEFT JOIN users u ON u.id = a.actor_id
WHERE (sqlc.narg(query)::text IS NULL OR a.path ILIKE '%' || sqlc.narg(query)::text || '%'
    OR u.full_name ILIKE '%' || sqlc.narg(query)::text || '%')
ORDER BY a.created_at DESC, a.id DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);
