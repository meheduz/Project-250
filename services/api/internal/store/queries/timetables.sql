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

-- name: BookingsOverTimetable :many
-- Bookings made before publication that a timetable's classes would land on:
-- same room, a day inside the term, and the same weekday and minutes in
-- campus time. Exams are included. At most 5, to name in the error.
SELECT r.id, f.code AS room_code, r.starts_at, r.purpose
FROM timetables t
JOIN academic_terms a ON a.id = t.term_id
CROSS JOIN LATERAL jsonb_array_elements(t.sessions) AS s(session)
JOIN facility_reservations r ON r.facility_id = (s.session -> 'slot' ->> 'room_id')::bigint
JOIN facilities f ON f.id = r.facility_id
WHERE t.id = sqlc.arg(timetable_id)
  AND (r.starts_at AT TIME ZONE sqlc.arg(zone)::text)::date BETWEEN a.starts_on AND a.ends_on
  AND r.ends_at > now()
  AND EXTRACT(ISODOW FROM r.starts_at AT TIME ZONE sqlc.arg(zone)::text)::int = (s.session -> 'slot' ->> 'weekday')::int
  AND (EXTRACT(HOUR FROM r.starts_at AT TIME ZONE sqlc.arg(zone)::text) * 60 + EXTRACT(MINUTE FROM r.starts_at AT TIME ZONE sqlc.arg(zone)::text))::int < (s.session -> 'slot' ->> 'end')::int
  AND CASE WHEN (r.ends_at AT TIME ZONE sqlc.arg(zone)::text)::date > (r.starts_at AT TIME ZONE sqlc.arg(zone)::text)::date THEN 1440
           ELSE (EXTRACT(HOUR FROM r.ends_at AT TIME ZONE sqlc.arg(zone)::text) * 60 + EXTRACT(MINUTE FROM r.ends_at AT TIME ZONE sqlc.arg(zone)::text))::int END
      > (s.session -> 'slot' ->> 'start')::int
ORDER BY r.starts_at
LIMIT 5;

-- name: UpdateDraftSessions :one
-- A manual change to a draft; reviewed timetables cannot change.
UPDATE timetables SET sessions = sqlc.arg(sessions), score = sqlc.arg(score), updated_at = now()
WHERE id = sqlc.arg(id) AND status = 'draft'
RETURNING *;
