-- Timetable generation jobs. The API inserts queued jobs; scheduler workers
-- claim them with FOR UPDATE SKIP LOCKED, run the solver and store the result.

CREATE TABLE schedule_jobs (
    id BIGSERIAL PRIMARY KEY,
    -- Not yet a foreign key to academic_terms: there is no API to create
    -- terms. Add the constraint in a later migration together with that API.
    term_id BIGINT NOT NULL CHECK (term_id > 0),
    requested_by UUID NOT NULL REFERENCES users(id),
    status TEXT NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued', 'running', 'completed', 'failed')),
    request JSONB NOT NULL,
    result JSONB,
    error TEXT,
    attempts INTEGER NOT NULL DEFAULT 0,
    -- A running job whose lease has passed is treated as abandoned (its
    -- worker died) and can be claimed again.
    lease_expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

CREATE INDEX schedule_jobs_claim_idx ON schedule_jobs (status, created_at);
CREATE INDEX schedule_jobs_requested_by_idx ON schedule_jobs (requested_by);
