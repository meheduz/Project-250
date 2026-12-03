-- Row-level security as a second lock on every table. On Supabase the public
-- schema is also reachable through its Data API (the anon and authenticated
-- roles); with RLS on and no policy for those roles they see nothing even if
-- a grant slips in later. The app's own roles get one permissive policy, so
-- nothing changes for CampusFlow. Table owners (campus_migrator, or the single
-- owner in development and tests) bypass RLS as before.
DO $$
DECLARE
    t TEXT;
    app TEXT := concat_ws(', ',
        CASE WHEN EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'campus_api') THEN 'campus_api' END,
        CASE WHEN EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'campus_worker') THEN 'campus_worker' END);
BEGIN
    FOR t IN
        SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = current_schema() AND c.relkind = 'r' AND c.relname <> 'schema_migrations'
    LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        IF app <> '' THEN
            EXECUTE format('DROP POLICY IF EXISTS campusflow_app ON %I', t);
            EXECUTE format('CREATE POLICY campusflow_app ON %I TO %s USING (true) WITH CHECK (true)', t, app);
        END IF;
    END LOOP;
END $$;
