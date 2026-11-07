-- name: Notify :exec
INSERT INTO notifications (user_id, kind, title, message)
SELECT u.id, sqlc.arg(kind), sqlc.arg(title), sqlc.arg(message)
FROM users u WHERE u.is_active AND u.id = ANY (sqlc.arg(user_ids)::text[]::uuid[]);

-- name: Announce :execrows
-- With role empty, every active user receives it.
INSERT INTO notifications (user_id, kind, title, message)
SELECT u.id, 'announcement', sqlc.arg(title), sqlc.arg(message)
FROM users u JOIN roles r ON r.id = u.role_id
WHERE u.is_active AND (sqlc.arg(role)::text = '' OR r.name = sqlc.arg(role)::text);

-- name: ListNotifications :many
SELECT id, kind, title, message, read_at, created_at FROM notifications
WHERE user_id = sqlc.arg(user_id)::text::uuid
ORDER BY created_at DESC, id DESC LIMIT 100;

-- name: UnreadCount :one
SELECT COUNT(*) FROM notifications WHERE user_id = sqlc.arg(user_id)::text::uuid AND read_at IS NULL;

-- name: MarkRead :execrows
UPDATE notifications SET read_at = COALESCE(read_at, now())
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id)::text::uuid;

-- name: MarkAllRead :exec
UPDATE notifications SET read_at = now() WHERE user_id = sqlc.arg(user_id)::text::uuid AND read_at IS NULL;

-- name: DeleteNotification :execrows
DELETE FROM notifications WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id)::text::uuid;

-- name: TermAudience :many
-- Who a term's timetable concerns: its teachers and the students enrolled in
-- its sections.
SELECT f.faculty_id::text AS id FROM course_offerings f WHERE f.term_id = sqlc.arg(term_id)
UNION
SELECT sp.user_id::text FROM course_offerings o JOIN student_profiles sp ON sp.section_id = o.section_id
WHERE o.term_id = sqlc.arg(term_id);
