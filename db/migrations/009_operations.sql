-- Exams, equipment and maintenance.

-- An exam holds its room through an ordinary reservation, so the overlap rule
-- from migration 005 covers exams and bookings together. The reservation is
-- removed when the exam is cancelled.
CREATE TABLE exams (
    id BIGSERIAL PRIMARY KEY,
    offering_id BIGINT NOT NULL REFERENCES course_offerings(id),
    section_id BIGINT NOT NULL REFERENCES student_sections(id),
    facility_id BIGINT NOT NULL REFERENCES facilities(id),
    reservation_id BIGINT CONSTRAINT exams_reservation_fkey REFERENCES facility_reservations(id),
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'cancelled')),
    created_by UUID NOT NULL REFERENCES users(id),
    CHECK (ends_at > starts_at),
    CHECK ((status = 'cancelled') = (reservation_id IS NULL)),
    -- A section cannot sit two exams at once.
    CONSTRAINT exams_section_no_overlap
        EXCLUDE USING gist (section_id WITH =, tstzrange(starts_at, ends_at) WITH &&)
        WHERE (status <> 'cancelled')
);

CREATE TABLE equipment (
    id BIGSERIAL PRIMARY KEY,
    asset_tag TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    category TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT 'available'
        CHECK (state IN ('available', 'borrowed', 'maintenance', 'retired'))
);

CREATE TABLE equipment_loans (
    id BIGSERIAL PRIMARY KEY,
    equipment_id BIGINT NOT NULL REFERENCES equipment(id),
    borrower_id UUID NOT NULL REFERENCES users(id),
    checked_out_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    due_at TIMESTAMPTZ NOT NULL,
    returned_at TIMESTAMPTZ,
    note TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX equipment_loans_one_open ON equipment_loans (equipment_id) WHERE returned_at IS NULL;
CREATE INDEX equipment_loans_borrower_idx ON equipment_loans (borrower_id);

CREATE TABLE maintenance_requests (
    id BIGSERIAL PRIMARY KEY,
    facility_id BIGINT NOT NULL REFERENCES facilities(id),
    reporter_id UUID NOT NULL REFERENCES users(id),
    assignee_id UUID REFERENCES users(id),
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    priority TEXT NOT NULL CHECK (priority IN ('low', 'normal', 'high', 'critical')),
    status TEXT NOT NULL DEFAULT 'open'
        CHECK (status IN ('open', 'assigned', 'in_progress', 'resolved', 'closed')),
    resolution TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
