-- Least-privilege roles for CampusFlow on Supabase. The Supabase version of
-- db/init/roles.sql: Supabase's "postgres" role is not a superuser, and
-- Supabase's own roles (anon, authenticated, service_role) need the public
-- schema, so this one does not take over or lock down that schema. Run it
-- once per project with scripts/supabase-roles.sh, which passes the
-- passwords as psql variables.
--
--   campus_migrator  creates the schema objects and runs migrations.
--   campus_api       the API: reads and writes rows, cannot change the schema.
--   campus_worker    the scheduler worker: only the job queue table.
\set ON_ERROR_STOP on

SELECT format('CREATE ROLE %I LOGIN', r) FROM unnest(ARRAY['campus_migrator', 'campus_api', 'campus_worker']) AS r
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = r) \gexec

ALTER ROLE campus_migrator PASSWORD :'migrator_password';
ALTER ROLE campus_api PASSWORD :'api_password' CONNECTION LIMIT 60;
ALTER ROLE campus_worker PASSWORD :'worker_password' CONNECTION LIMIT 10;

-- Stop runaway queries and abandoned transactions from holding locks.
ALTER ROLE campus_api SET statement_timeout = '30s';
ALTER ROLE campus_api SET lock_timeout = '10s';
ALTER ROLE campus_api SET idle_in_transaction_session_timeout = '60s';
ALTER ROLE campus_worker SET statement_timeout = '30s';
ALTER ROLE campus_worker SET lock_timeout = '10s';
ALTER ROLE campus_worker SET idle_in_transaction_session_timeout = '60s';
ALTER ROLE campus_migrator SET lock_timeout = '30s';

-- Supabase installs extensions in the "extensions" schema. The migrations'
-- own CREATE EXTENSION IF NOT EXISTS lines then do nothing, and the types
-- (citext) and operator classes (btree_gist) are found through search_path.
CREATE EXTENSION IF NOT EXISTS citext WITH SCHEMA extensions;
CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA extensions;
CREATE EXTENSION IF NOT EXISTS btree_gist WITH SCHEMA extensions;
GRANT USAGE ON SCHEMA extensions TO campus_migrator, campus_api, campus_worker;
ALTER ROLE campus_migrator SET search_path = public, extensions;
ALTER ROLE campus_api SET search_path = public, extensions;
ALTER ROLE campus_worker SET search_path = public, extensions;

-- Only the migrator may create objects in the schema.
GRANT USAGE, CREATE ON SCHEMA public TO campus_migrator;
GRANT USAGE ON SCHEMA public TO campus_api, campus_worker;

-- ALTER DEFAULT PRIVILEGES FOR ROLE needs membership in that role. On
-- PostgreSQL 16 and later the role that created campus_migrator holds it with
-- ADMIN OPTION only, so grant it explicitly.
GRANT campus_migrator TO postgres;

-- Tables the migrator creates are readable and writable by the API, and by
-- nobody else: Supabase's Data API roles get nothing. The worker gets its
-- tables by name in migration 012.
ALTER DEFAULT PRIVILEGES FOR ROLE campus_migrator IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO campus_api;
ALTER DEFAULT PRIVILEGES FOR ROLE campus_migrator IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO campus_api;
ALTER DEFAULT PRIVILEGES FOR ROLE campus_migrator IN SCHEMA public
    REVOKE ALL ON TABLES FROM anon, authenticated;
ALTER DEFAULT PRIVILEGES FOR ROLE campus_migrator IN SCHEMA public
    REVOKE ALL ON SEQUENCES FROM anon, authenticated;
ALTER DEFAULT PRIVILEGES FOR ROLE campus_migrator IN SCHEMA public
    REVOKE EXECUTE ON FUNCTIONS FROM anon, authenticated, PUBLIC;
