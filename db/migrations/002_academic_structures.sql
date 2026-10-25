CREATE TABLE programs (
    id BIGSERIAL PRIMARY KEY,
    department_id BIGINT NOT NULL REFERENCES departments(id),
    name TEXT NOT NULL,
    code TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE courses (
    id BIGSERIAL PRIMARY KEY,
    department_id BIGINT NOT NULL REFERENCES departments(id),
    code TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    credits NUMERIC(3,1) NOT NULL CHECK (credits > 0),
    requires_lab BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE student_sections (
    id BIGSERIAL PRIMARY KEY,
    program_id BIGINT NOT NULL REFERENCES programs(id),
    name TEXT NOT NULL,
    semester INTEGER NOT NULL CHECK (semester > 0),
    student_count INTEGER NOT NULL CHECK (student_count > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX courses_department_id_idx ON courses(department_id);
CREATE INDEX sections_program_id_idx ON student_sections(program_id);
