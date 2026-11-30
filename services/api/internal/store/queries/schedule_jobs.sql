-- name: CreateScheduleJob :one
INSERT INTO schedule_jobs (term_id, requested_by, request)
VALUES ($1, $2, $3)
RETURNING id, term_id, requested_by, status, result, error, attempts, created_at, started_at, finished_at;

-- name: GetScheduleJob :one
SELECT id, term_id, requested_by, status, result, error, attempts, created_at, started_at, finished_at
FROM schedule_jobs WHERE id = $1;

-- name: ListScheduleJobs :many
SELECT id, term_id, requested_by, status, error, attempts, created_at, started_at, finished_at
FROM schedule_jobs
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: GetScheduleJobRequest :one
SELECT request FROM schedule_jobs WHERE id = $1;
