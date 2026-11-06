-- name: CreateTimetable :one
INSERT INTO timetables (job_id, term_id, sessions, score, created_by)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetTimetable :one
SELECT * FROM timetables WHERE id = $1;

-- name: ListTimetables :many
SELECT id, job_id, term_id, status, score, created_by, reviewed_by, reviewed_at, review_note,
       published_by, published_at, created_at, updated_at, jsonb_array_length(sessions)::int AS session_count
FROM timetables
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: GetPublishedTimetable :one
SELECT * FROM timetables WHERE term_id = $1 AND status = 'published';

-- Each transition only applies from the expected status, so two reviewers
-- acting at once cannot both succeed.

-- name: ReviewTimetable :one
UPDATE timetables
SET status = sqlc.arg(new_status), reviewed_by = sqlc.arg(reviewer), reviewed_at = now(),
    review_note = sqlc.narg(note), updated_at = now()
WHERE id = sqlc.arg(id) AND status = 'draft'
RETURNING *;

-- name: ArchivePublishedTimetable :execrows
UPDATE timetables SET status = 'archived', updated_at = now()
WHERE term_id = $1 AND status = 'published';

-- name: PublishTimetable :one
UPDATE timetables
SET status = 'published', published_by = sqlc.arg(publisher), published_at = now(), updated_at = now()
WHERE id = sqlc.arg(id) AND status = 'approved'
RETURNING *;
