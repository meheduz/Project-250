-- name: CreateUser :one
INSERT INTO users (email, full_name, role_id, department_id, password_hash)
VALUES (
    sqlc.arg(email),
    sqlc.arg(full_name),
    (SELECT id FROM roles WHERE name = sqlc.arg(role)),
    sqlc.narg(department_id),
    sqlc.arg(password_hash)
)
RETURNING id, created_at, updated_at, is_active;

-- name: GetUser :one
SELECT u.id, u.email, u.full_name, r.name AS role, u.department_id, u.is_active, u.created_at, u.updated_at, u.token_version
FROM users u JOIN roles r ON r.id = u.role_id
WHERE u.id = $1;

-- name: GetUserByEmail :one
SELECT u.id, u.email, u.full_name, r.name AS role, u.department_id, u.is_active, u.created_at, u.updated_at, u.password_hash, u.token_version
FROM users u JOIN roles r ON r.id = u.role_id
WHERE u.email = $1;

-- name: ListUsers :many
SELECT u.id, u.email, u.full_name, r.name AS role, u.department_id, u.is_active, u.created_at, u.updated_at
FROM users u JOIN roles r ON r.id = u.role_id
WHERE (sqlc.narg(role)::text IS NULL OR r.name = sqlc.narg(role))
  AND (sqlc.narg(department_id)::bigint IS NULL OR u.department_id = sqlc.narg(department_id))
  AND (sqlc.narg(active)::boolean IS NULL OR u.is_active = sqlc.narg(active))
  AND (sqlc.narg(query)::text IS NULL
       OR u.email ILIKE '%' || sqlc.narg(query) || '%'
       OR u.full_name ILIKE '%' || sqlc.narg(query) || '%')
ORDER BY u.created_at, u.id
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: UpdateUser :one
UPDATE users SET
    full_name = sqlc.arg(full_name),
    role_id = (SELECT id FROM roles WHERE name = sqlc.arg(role)),
    department_id = sqlc.narg(department_id),
    is_active = sqlc.arg(is_active),
    updated_at = now()
WHERE users.id = sqlc.arg(id)
RETURNING created_at, updated_at;

-- name: SetPassword :execrows
UPDATE users SET password_hash = sqlc.arg(password_hash), token_version = token_version + 1, updated_at = now()
WHERE id = sqlc.arg(id);
