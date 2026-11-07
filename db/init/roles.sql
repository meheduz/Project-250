-- Least-privilege roles for CampusFlow. Run once per database as a superuser,
-- with psql variables for the passwords:
--   psql -v db=campusflow -v migrator_password=... -v api_password=... \
--        -v worker_password=... -f roles.sql
-- docker compose runs it automatically (init/01-roles.sh) when it creates a
-- new database volume. For an existing volume, run it by hand once.
--
--   campus_migrator  owns the schema and runs migrations (a one-off step).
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

-- Extensions the migrations use need a superuser to create; the migrations'
-- own CREATE EXTENSION IF NOT EXISTS lines then do nothing.
CREATE EXTENSION IF NOT EXISTS citext;
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS btree_gist;

REVOKE ALL ON DATABASE :"db" FROM PUBLIC;
GRANT CONNECT ON DATABASE :"db" TO campus_migrator, campus_api, campus_worker;

-- Only the migrator may create objects in the schema.
REVOKE ALL ON SCHEMA public FROM PUBLIC;
ALTER SCHEMA public OWNER TO campus_migrator;
GRANT USAGE ON SCHEMA public TO campus_api, campus_worker;

-- Tables the migrator creates later are readable and writable by the API.
-- The worker gets its tables by name in migration 012.
ALTER DEFAULT PRIVILEGES FOR ROLE campus_migrator IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO campus_api;
ALTER DEFAULT PRIVILEGES FOR ROLE campus_migrator IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO campus_api;

-- Objects that already exist (an older database migrated as another user).
DO $$
DECLARE item record;
BEGIN
    FOR item IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' LOOP
        EXECUTE format('ALTER TABLE public.%I OWNER TO campus_migrator', item.tablename);
    END LOOP;
    FOR item IN SELECT sequencename FROM pg_sequences WHERE schemaname = 'public' LOOP
        EXECUTE format('ALTER SEQUENCE public.%I OWNER TO campus_migrator', item.sequencename);
    END LOOP;
END $$;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO campus_api;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO campus_api;
