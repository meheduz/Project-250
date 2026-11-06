-- Academic structure, calendar and faculty availability. The base tables come
-- from migrations 001, 002 and 004; nothing wrote to the ones from 002 and 004
-- before this, so the new constraints cannot fail on existing rows.

ALTER TABLE academic_terms ADD CONSTRAINT academic_terms_name_key UNIQUE (name);
ALTER TABLE academic_terms ADD CONSTRAINT academic_terms_no_overlap
    EXCLUDE USING gist (daterange(starts_on, ends_on, '[]') WITH &&);

ALTER TABLE student_sections ADD CONSTRAINT student_sections_name_key UNIQUE (program_id, name);
ALTER TABLE course_offerings ADD CONSTRAINT course_offerings_unique UNIQUE (course_id, section_id, term_id);
ALTER TABLE course_offerings ADD CONSTRAINT course_offerings_sessions_max CHECK (weekly_sessions <= 7);
CREATE INDEX course_offerings_term_idx ON course_offerings (term_id);
CREATE INDEX course_offerings_faculty_idx ON course_offerings (faculty_id);

CREATE TABLE academic_events (
    id BIGSERIAL PRIMARY KEY,
    term_id BIGINT NOT NULL REFERENCES academic_terms(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('holiday', 'deadline', 'exam_period', 'event')),
    event_date DATE NOT NULL
);

-- max_weekly_sessions limits the offerings a teacher can be given in a term.
CREATE TABLE faculty_profiles (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    max_weekly_sessions INTEGER NOT NULL CHECK (max_weekly_sessions BETWEEN 1 AND 60)
);

-- Times are minutes after midnight. A teacher with no windows is treated as
-- available at any time.
CREATE TABLE faculty_availability (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    weekday SMALLINT NOT NULL CHECK (weekday BETWEEN 1 AND 7),
    start_minute INTEGER NOT NULL CHECK (start_minute BETWEEN 0 AND 1439),
    end_minute INTEGER NOT NULL CHECK (end_minute BETWEEN 1 AND 1440),
    CHECK (end_minute > start_minute),
    CONSTRAINT faculty_availability_no_overlap
        EXCLUDE USING gist (user_id WITH =, weekday WITH =, int4range(start_minute, end_minute) WITH &&)
);
