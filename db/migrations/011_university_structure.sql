-- Schools above departments, degree levels, admission sessions and student
-- enrolment. Existing rows keep working: new columns have defaults or are null.

CREATE TABLE schools (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    code TEXT NOT NULL UNIQUE
);

-- Institutes teach like departments but need not belong to a school.
ALTER TABLE departments ADD COLUMN school_id BIGINT REFERENCES schools(id);
ALTER TABLE departments ADD COLUMN kind TEXT NOT NULL DEFAULT 'department'
    CHECK (kind IN ('department', 'institute'));

ALTER TABLE programs ADD COLUMN level TEXT NOT NULL DEFAULT 'undergraduate'
    CHECK (level IN ('undergraduate', 'masters', 'mphil', 'phd'));
ALTER TABLE programs ADD COLUMN semesters INTEGER NOT NULL DEFAULT 8 CHECK (semesters BETWEEN 1 AND 20);

-- session is the admission session of the batch, such as 2024-25. Section
-- names repeat from one batch to the next.
ALTER TABLE student_sections ADD COLUMN session TEXT NOT NULL DEFAULT '';
ALTER TABLE student_sections DROP CONSTRAINT student_sections_name_key;
ALTER TABLE student_sections ADD CONSTRAINT student_sections_name_key UNIQUE (program_id, session, name);

CREATE TABLE student_profiles (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    registration_no TEXT NOT NULL UNIQUE,
    section_id BIGINT NOT NULL REFERENCES student_sections(id)
);
CREATE INDEX student_profiles_section_idx ON student_profiles (section_id);
