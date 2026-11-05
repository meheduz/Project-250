-- name: ClaimJob :one
-- Takes the oldest queued job, or a running job whose worker's lease ran out.
UPDATE schedule_jobs SET
    status = 'running',
    attempts = attempts + 1,
    started_at = now(),
    finished_at = NULL,
    error = NULL,
    lease_expires_at = now() + make_interval(secs => sqlc.arg(lease_seconds)::double precision)
WHERE id = (
    SELECT id FROM schedule_jobs
    WHERE status = 'queued' OR (status = 'running' AND lease_expires_at < now())
    ORDER BY created_at, id
    FOR UPDATE SKIP LOCKED
    LIMIT 1
)
RETURNING id, request, attempts;

-- name: CompleteJob :execrows
UPDATE schedule_jobs SET status = 'completed', result = $3, error = NULL, finished_at = now(), lease_expires_at = NULL
WHERE id = $1 AND attempts = $2 AND status = 'running';

-- name: FailJob :execrows
UPDATE schedule_jobs SET status = 'failed', error = $3, finished_at = now(), lease_expires_at = NULL
WHERE id = $1 AND attempts = $2 AND status = 'running';

-- name: ReleaseJob :execrows
-- Puts a job back in the queue, for example when the worker shuts down.
UPDATE schedule_jobs SET status = 'queued', started_at = NULL, lease_expires_at = NULL
WHERE id = $1 AND attempts = $2 AND status = 'running';
