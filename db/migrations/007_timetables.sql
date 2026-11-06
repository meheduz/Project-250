-- Timetable review and publication. A timetable is created from a completed
-- generation job and moves draft -> approved | rejected, approved -> published,
-- and published -> archived when a newer timetable for the same term is
-- published.
--
-- The sessions are a snapshot of the job's result, so later changes to the job
-- cannot alter a reviewed timetable. They use the solver's plain ids; moving
-- them into timetable_slots (migration 004) needs course offerings and terms
-- to have an API first.

CREATE TABLE timetables (
    id BIGSERIAL PRIMARY KEY,
    job_id BIGINT NOT NULL UNIQUE REFERENCES schedule_jobs(id),
    term_id BIGINT NOT NULL CHECK (term_id > 0),
    status TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'approved', 'rejected', 'published', 'archived')),
    sessions JSONB NOT NULL,
    score INTEGER NOT NULL,
    created_by UUID NOT NULL REFERENCES users(id),
    reviewed_by UUID REFERENCES users(id),
    reviewed_at TIMESTAMPTZ,
    review_note TEXT,
    published_by UUID REFERENCES users(id),
    published_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((status IN ('draft')) = (reviewed_by IS NULL)),
    CHECK ((status IN ('published', 'archived')) = (published_by IS NOT NULL))
);

-- At most one published timetable per term.
CREATE UNIQUE INDEX timetables_one_published_per_term ON timetables (term_id) WHERE status = 'published';
CREATE INDEX timetables_term_idx ON timetables (term_id, created_at DESC);
