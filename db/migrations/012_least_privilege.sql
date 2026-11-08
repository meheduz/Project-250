-- Permissions for the roles created by db/init/roles.sql. Each grant is
-- skipped when the role does not exist, as in development and test databases
-- that use a single owner.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'campus_worker') THEN
        -- The worker claims, completes and fails jobs; nothing else.
        GRANT SELECT, UPDATE ON schedule_jobs TO campus_worker;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'campus_api') THEN
        -- The audit log is append-only for the API.
        REVOKE UPDATE, DELETE, TRUNCATE ON audit_log FROM campus_api;
        -- Migrations are recorded by the migrator only.
        REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON schema_migrations FROM campus_api;
    END IF;
END $$;

-- Rejects changes to audit records for every role except a superuser who
-- first disables the trigger on purpose.
CREATE FUNCTION audit_log_is_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit_log is append-only: % is not allowed', TG_OP
        USING ERRCODE = 'insufficient_privilege';
END $$;

CREATE TRIGGER audit_log_no_update_delete
    BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION audit_log_is_append_only();

CREATE TRIGGER audit_log_no_truncate
    BEFORE TRUNCATE ON audit_log
    FOR EACH STATEMENT EXECUTE FUNCTION audit_log_is_append_only();
