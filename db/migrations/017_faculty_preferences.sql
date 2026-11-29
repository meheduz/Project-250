-- A teacher's soft teaching preferences. The timetable solver may break
-- them, but each class outside them costs penalty points (weight each), so
-- timetables that respect them win.
CREATE TABLE faculty_preferences (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    -- Preferred campus weekdays, 1 (Monday) to 7; empty means any day.
    preferred_weekdays SMALLINT[] NOT NULL DEFAULT '{}'
        CHECK (preferred_weekdays <@ ARRAY[1, 2, 3, 4, 5, 6, 7]::SMALLINT[]),
    -- Preferred teaching hours in minutes after midnight; both null means any time.
    preferred_start INTEGER CHECK (preferred_start BETWEEN 0 AND 1439),
    preferred_end INTEGER CHECK (preferred_end BETWEEN 1 AND 1440),
    weight INTEGER NOT NULL DEFAULT 1 CHECK (weight BETWEEN 1 AND 10),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((preferred_start IS NULL) = (preferred_end IS NULL)),
    CHECK (preferred_end > preferred_start)
);
