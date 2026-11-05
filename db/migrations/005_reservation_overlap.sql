-- Reject overlapping reservations of the same facility in the database, so
-- concurrent requests cannot double-book a room.

CREATE EXTENSION IF NOT EXISTS btree_gist;

ALTER TABLE facility_reservations
    ADD CONSTRAINT facility_reservations_no_overlap
    EXCLUDE USING gist (
        facility_id WITH =,
        tstzrange(starts_at, ends_at) WITH &&
    );

CREATE INDEX facility_reservations_reserved_by_idx ON facility_reservations(reserved_by);
