CREATE TABLE academic_terms (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    starts_on DATE NOT NULL,
    ends_on DATE NOT NULL,
    CHECK (ends_on > starts_on)
);

CREATE TABLE course_offerings (
    id BIGSERIAL PRIMARY KEY,
    course_id BIGINT NOT NULL REFERENCES courses(id),
    section_id BIGINT NOT NULL REFERENCES student_sections(id),
    faculty_id UUID NOT NULL REFERENCES users(id),
    term_id BIGINT NOT NULL REFERENCES academic_terms(id),
    weekly_sessions INTEGER NOT NULL CHECK (weekly_sessions > 0)
);

CREATE TABLE timetable_slots (
    id BIGSERIAL PRIMARY KEY,
    offering_id BIGINT NOT NULL REFERENCES course_offerings(id),
    facility_id BIGINT NOT NULL REFERENCES facilities(id),
    weekday SMALLINT NOT NULL CHECK (weekday BETWEEN 1 AND 7),
    starts_at TIME NOT NULL,
    ends_at TIME NOT NULL,
    CHECK (ends_at > starts_at)
);
