-- A department's most weekly sessions per teacher, set by its admin or head.
-- A teacher's own limit in faculty_profiles may only lower it.
ALTER TABLE departments ADD COLUMN max_weekly_sessions INTEGER
    CHECK (max_weekly_sessions BETWEEN 1 AND 60);

-- teacher_weekly_limit is the limit that applies to a teacher: the lower of
-- their own and their department's, or 18 when neither is set.
CREATE FUNCTION teacher_weekly_limit(personal INTEGER, department INTEGER) RETURNS INTEGER
LANGUAGE sql IMMUTABLE AS $$ SELECT COALESCE(LEAST(personal, department), 18) $$;
