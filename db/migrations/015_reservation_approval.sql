-- Room bookings by students wait for a facility manager or administrator.
-- A pending booking already holds its time, so the overlap rule from
-- migration 005 still applies to it; rejecting a booking deletes it.
ALTER TABLE facility_reservations
    ADD COLUMN status TEXT NOT NULL DEFAULT 'approved' CHECK (status IN ('pending', 'approved')),
    ADD COLUMN decided_by UUID REFERENCES users(id),
    ADD COLUMN decided_at TIMESTAMPTZ;

CREATE INDEX facility_reservations_pending_idx ON facility_reservations(starts_at) WHERE status = 'pending';
