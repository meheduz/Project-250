# PostgreSQL 16 Production Security Hardening and Data Protection (CampusFlow: Go API + worker)

Method note: I fetched two primary sources live (the postgresql.org security page and the Docker Hub postgres image page, Dec 2026). Everything else comes from well-known primary documentation, cited by URL, and was not re-fetched in this session. The report writer should treat those parts as "standard documented behavior", not re-verified quotes.

## Least-privilege roles (migration/owner vs app vs worker)

### Takeaway
Split the roles three ways. Use a NOLOGIN owner role that owns the schema and all objects. Give a separate LOGIN migrator role membership in the owner role, and use it only when migrations run. The API and worker get their own LOGIN roles with only DML grants. Use ALTER DEFAULT PRIVILEGES so that tables created by future migrations are granted automatically. The worker should be granted only the job tables and the few domain tables it actually reads or writes.

### Cited Findings
- Since PG15, PUBLIC no longer has CREATE on schema `public`, and `public` is owned by `pg_database_owner`. Older advice to run `REVOKE CREATE ON SCHEMA public FROM PUBLIC` is now a no-op on 15+. It is still worth running explicitly in case the database was upgraded from an older version. — [PG15 release notes](https://www.postgresql.org/docs/release/15.0/); [DDL schemas: usage patterns](https://www.postgresql.org/docs/16/ddl-schemas.html#DDL-SCHEMAS-PATTERNS)
- `ALTER DEFAULT PRIVILEGES [FOR ROLE owner] IN SCHEMA app GRANT ... TO role` applies only to objects created later by that role. Migrations must therefore create objects as the owner (`SET ROLE app_owner`), or the defaults will not fire. — [ALTER DEFAULT PRIVILEGES](https://www.postgresql.org/docs/16/sql-alterdefaultprivileges.html)
- PG16 changed role administration: the CREATEROLE grantor now gets ADMIN OPTION only on the roles it creates. It also added the `INHERIT`/`SET` options on GRANT role. — [PG16 release notes](https://www.postgresql.org/docs/release/16.0/); [GRANT](https://www.postgresql.org/docs/16/sql-grant.html)
- Predefined roles `pg_read_all_data`, `pg_write_all_data` (PG14+) and `pg_monitor` are available. They are useful for backup and monitoring accounts but too broad for the app. — [Predefined roles](https://www.postgresql.org/docs/16/predefined-roles.html)
- Example SQL (derived from the docs above):
```sql
CREATE ROLE campus_owner NOLOGIN;
CREATE ROLE campus_migrator LOGIN PASSWORD :'mig_pw' IN ROLE campus_owner; -- PG16: GRANT campus_owner TO campus_migrator WITH SET TRUE
CREATE ROLE campus_api LOGIN PASSWORD :'api_pw' CONNECTION LIMIT 40;
CREATE ROLE campus_worker LOGIN PASSWORD :'wrk_pw' CONNECTION LIMIT 10;
REVOKE ALL ON DATABASE campusflow FROM PUBLIC;
GRANT CONNECT ON DATABASE campusflow TO campus_api, campus_worker, campus_migrator;
CREATE SCHEMA app AUTHORIZATION campus_owner;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA app TO campus_api, campus_worker;
ALTER DEFAULT PRIVILEGES FOR ROLE campus_owner IN SCHEMA app
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO campus_api;
ALTER DEFAULT PRIVILEGES FOR ROLE campus_owner IN SCHEMA app
  GRANT USAGE, SELECT ON SEQUENCES TO campus_api;
-- worker: explicit per-table grants only (no default privileges)
GRANT SELECT, INSERT, UPDATE ON app.jobs, app.timetable_runs TO campus_worker;
GRANT SELECT ON app.rooms, app.courses TO campus_worker;
ALTER ROLE campus_api SET search_path = app;
ALTER ROLE campus_worker SET search_path = app;
```

### Inferences
- Migrations should move out of API startup into a one-shot Compose service or CI job that connects as `campus_migrator` and runs `SET ROLE campus_owner`. Then the long-running API never holds DDL rights. If startup migrations must stay, give the API two DSNs and make sure the migrator credentials are not reachable after boot.
- The superuser created by the postgres image (POSTGRES_USER) should be used only for bootstrap and break-glass access, never by either service.
- Least privilege also covers the audit table: give the app roles INSERT and SELECT only (see the audit section).

### Gaps
- I did not inspect the CampusFlow schema to list exactly which tables the worker needs.

## TLS, authentication, pg_hba, network exposure

### Takeaway
Use scram-sha-256 everywhere, which is already the image default on PG14+. Write pg_hba with `hostssl` lines restricted to the app subnet and named roles, and end it with a reject line. Clients should use `sslmode=verify-full` with a CA file. Inside a private Compose network, TLS is defense in depth. On a managed provider or any network you don't fully control, it is mandatory. Do not publish 5432 on the host.

### Cited Findings
- The `sslmode` values: `require` encrypts but does not verify the server, so a man-in-the-middle is possible. `verify-ca` checks the chain. `verify-full` also checks the hostname, and the docs recommend it for security-sensitive environments. — [libpq SSL support, table 34.1](https://www.postgresql.org/docs/16/libpq-ssl.html)
- Server-side settings are `ssl=on`, `ssl_cert_file`, `ssl_key_file` (the key must be mode 0600 and owned by postgres, or root-owned at 0640), `ssl_min_protocol_version` (default TLSv1.2), and `password_encryption=scram-sha-256` (the default since PG14). — [SSL TCP/IP](https://www.postgresql.org/docs/16/ssl-tcp.html); [runtime config: connection](https://www.postgresql.org/docs/16/runtime-config-connection.html)
- pg_hba is evaluated top-down and the first match wins. `hostssl` matches only TLS connections and `hostnossl` only non-TLS ones. — [pg_hba.conf](https://www.postgresql.org/docs/16/auth-pg-hba-conf.html)
- The Docker image defaults `POSTGRES_HOST_AUTH_METHOD` to scram-sha-256 on PG14+ and warns against `trust`. — [Docker Hub postgres](https://hub.docker.com/_/postgres) (fetched)
- MD5 passwords are deprecated. PG18 emits warnings and documents that MD5 will be removed in a future release. A 2026 CVE (CVE-2026-6478, fixed in 16.14) involved an MD5 password timing side-channel. — [PG18 release notes](https://www.postgresql.org/docs/release/18.0/); [security page](https://www.postgresql.org/support/security/) (fetched)
- pgx accepts libpq-style DSNs, including `sslmode=verify-full sslrootcert=/run/secrets/pg_ca.crt`. — [pgconn ParseConfig docs](https://pkg.go.dev/github.com/jackc/pgx/v5/pgconn#ParseConfig)
- Example pg_hba.conf:
```
local   all  postgres                     peer
hostssl campusflow campus_api,campus_worker,campus_migrator 172.20.0.0/16 scram-sha-256
host    all  all  0.0.0.0/0  reject
host    all  all  ::/0       reject
```
- Docker Compose: leaving out `ports:` on the db service, or binding `127.0.0.1:5432:5432` for local development only, keeps the database reachable only on the internal network. Marking the network `internal: true` blocks egress. — [Compose networking](https://docs.docker.com/compose/how-tos/networking/)

### Inferences
- For Compose: generate a private CA, put the server cert and key in Docker secrets or a read-only mount, and use the service DNS name (e.g. `db`) as the cert's SAN so verify-full works.
- `sslmode=disable` inside Compose is defensible only if the host is single-tenant and the network is internal. Still, verify-full costs little and makes moving to a managed database seamless.

### Gaps
- I did not fetch the CIS PostgreSQL 16 Benchmark text, which requires registration. Its section numbers are not cited.

## Backups and recovery

### Takeaway
The current setup, a named volume with no backups, is the single largest risk. Use physical base backups plus continuous WAL archiving (pgBackRest or WAL-G) to object storage, with encryption and retention. Add periodic logical `pg_dump` exports for portability. Test restores on a schedule. On a managed provider, enable PITR (typically 7–35 days) and still keep an independent logical export.

### Cited Findings
- `pg_dump` gives a consistent logical snapshot but no point-in-time recovery. Restore time grows with database size. — [Backup and restore](https://www.postgresql.org/docs/16/backup.html)
- Continuous archiving (a base backup plus WAL) enables PITR to any timestamp or LSN. — [Continuous archiving and PITR](https://www.postgresql.org/docs/16/continuous-archiving.html)
- PG17 adds incremental `pg_basebackup` and `pg_combinebackup`. This is a reason to plan a 16 to 17/18 upgrade. — [PG17 release notes](https://www.postgresql.org/docs/release/17.0/)
- pgBackRest supports full, differential and incremental backups, parallelism, S3/GCS/Azure repositories, repository encryption (`repo1-cipher-type=aes-256-cbc`), retention settings (`repo1-retention-full`), and `verify`. — [pgBackRest user guide](https://pgbackrest.org/user-guide.html); [config reference](https://pgbackrest.org/configuration.html)
- WAL-G supports S3/GCS/Azure, libsodium/OpenPGP encryption, and delta backups. — [WAL-G PostgreSQL docs](https://github.com/wal-g/wal-g/blob/master/docs/PostgreSQL.md)
- Barman (EDB) is a backup server that pulls backups, with streaming WAL and cloud upload via barman-cloud. — [Barman docs](https://docs.pgbarman.org/)
- Client CVEs affect restores. pg_dump and pg_restore had several code-execution CVEs in 2025–2026 (e.g. CVE-2025-8714/8715, CVE-2026-116314), and PG added `\restrict` in dump output. Restore only trusted dumps, using patched client tools. — [security page](https://www.postgresql.org/support/security/) (fetched)
- pgBackRest example:
```ini
[global]
repo1-type=s3
repo1-s3-bucket=campusflow-pg-backup
repo1-s3-region=eu-central-1
repo1-path=/pgbackrest
repo1-cipher-type=aes-256-cbc
repo1-retention-full=4
start-fast=y
[main]
pg1-path=/var/lib/postgresql/data
# postgresql.conf: archive_mode=on, archive_command='pgbackrest --stanza=main archive-push %p'
```

### Inferences
- Reasonable targets for a university scheduling system: RPO of 5 minutes or less (set `archive_timeout=60` with WAL archiving) and RTO under 1–4 hours. Run a weekly full backup with daily differentials and keep 30 days. Do a monthly automated restore into a scratch container, then run row-count and checksum queries against it.
- Put the backup bucket in a different account or region from production, with object lock (WORM) for ransomware resistance, and keep the encryption key outside the bucket.
- Enable `--data-checksums` (`POSTGRES_INITDB_ARGS`) at initdb so corruption is detected. PG18 enables checksums by default.

### Gaps
- Managed-provider retention limits (RDS, Cloud SQL, Azure Flexible, Neon, Supabase) were not verified live this session. Check each provider's documentation.

## Audit log integrity

### Takeaway
Make the audit table append-only for the app roles. Grant only INSERT and SELECT, add a BEFORE UPDATE/DELETE/TRUNCATE trigger that raises an exception, and have the owner role own the table. For tamper evidence, add a hash chain column and/or ship rows to external storage. Use pgaudit for database-level session and object auditing, which is separate from the application's audit trail.

### Cited Findings
- Privileges are per command, and the table owner and superusers bypass grants. Triggers stop the owner only until the owner disables them. — [Privileges](https://www.postgresql.org/docs/16/ddl-priv.html)
- Statement-level triggers can fire on TRUNCATE. — [CREATE TRIGGER](https://www.postgresql.org/docs/16/sql-createtrigger.html)
- pgaudit provides `pgaudit.log = 'ddl, role, write'` and object auditing via `pgaudit.role`. It is loaded through `shared_preload_libraries`. Version 16.x of the extension targets PG16. — [pgaudit README](https://github.com/pgaudit/pgaudit)
- Example SQL:
```sql
REVOKE ALL ON app.audit_log FROM campus_api, campus_worker;
GRANT INSERT, SELECT ON app.audit_log TO campus_api;
GRANT USAGE ON SEQUENCE app.audit_log_id_seq TO campus_api;
CREATE FUNCTION app.audit_immutable() RETURNS trigger LANGUAGE plpgsql AS
$$BEGIN RAISE EXCEPTION 'audit_log is append-only'; END$$;
CREATE TRIGGER audit_no_mod BEFORE UPDATE OR DELETE ON app.audit_log
  FOR EACH ROW EXECUTE FUNCTION app.audit_immutable();
CREATE TRIGGER audit_no_trunc BEFORE TRUNCATE ON app.audit_log
  FOR EACH STATEMENT EXECUTE FUNCTION app.audit_immutable();
```
- Because ALTER DEFAULT PRIVILEGES grants UPDATE and DELETE on new tables, revoke them explicitly on audit_log in the migration that creates it.

### Inferences
- Retention purges should be a separate, owner-run job. For example, partition by month and drop old partitions, which bypasses the row trigger.
- The official postgres image does not include pgaudit. You need a custom image (apt `postgresql-16-pgaudit` from PGDG) or a managed provider; RDS, Cloud SQL and Azure support pgaudit.

### Gaps
- No primary source was found for a standard hash-chaining pattern in Postgres. That design is my inference.

## Protecting personal data

### Takeaway
Encrypt at rest at the volume or disk level (LUKS or a cloud disk, which managed providers do by default), and encrypt backups. Community PostgreSQL 16 has no built-in TDE. Column-level encryption in the Go app (AES-GCM with a KMS-managed key) is worth it only for a few high-sensitivity fields, because it breaks indexing and search. Password hashes should already be argon2id or bcrypt and need no further encryption. RLS is useful for department scoping but adds complexity, and relying on it needs per-request `SET LOCAL`. Define and enforce retention.

### Cited Findings
- The docs list encryption options: password storage, column encryption with pgcrypto, data partition encryption, network encryption, and client-side encryption. With pgcrypto, keys pass through the server and can land in logs. — [Encryption options](https://www.postgresql.org/docs/16/encryption-options.html)
- pgcrypto had a heap overflow CVE (CVE-2026-2005, fixed in 16.12) and a silent-cleartext issue with OpenSSL-disabled ciphers (CVE-2026-14663, fixed in 16.15). Both are arguments for app-side encryption over pgcrypto. — [security page](https://www.postgresql.org/support/security/) (fetched)
- RLS: `ENABLE ROW LEVEL SECURITY` plus `CREATE POLICY ... USING (department_id = current_setting('app.dept')::int)`. Table owners and BYPASSRLS roles skip policies unless `FORCE ROW LEVEL SECURITY` is set. — [Row security policies](https://www.postgresql.org/docs/16/ddl-rowsecurity.html)
- Several 2024–2026 CVEs involve RLS bypass or leakage, e.g. CVE-2024-10976, CVE-2026-14666, and CVE-2026-120154 (ON CONFLICT reads despite RLS, fixed in 16.16). RLS needs current patches. — [security page](https://www.postgresql.org/support/security/) (fetched)
- `log_statement`/`log_min_duration_statement` and error logs can capture personal data in parameters. Set `log_parameter_max_length` and `log_parameter_max_length_on_error` deliberately. — [runtime config: logging](https://www.postgresql.org/docs/16/runtime-config-logging.html)

### Inferences
- With pgxpool, RLS context must be set per transaction (`SELECT set_config('app.dept', $1, true)` inside the transaction), or it can leak between pooled connections. The policy should still be backed by checks in the Go application layer.
- Retention: add `deleted_at` or anonymization jobs for graduated students and departed staff. GDPR-style storage limitation applies where relevant.

### Gaps
- Commercial or forked TDE (EDB, Percona pg_tde, Cybertec) was not evaluated.

## Operational settings and patching (CVEs)

### Takeaway
Set timeouts per role, cap connections per role, and keep the sum of pool sizes below `max_connections`. Pin the image to the newest minor, which is 16.16 as of Dec 2026, and update every quarterly release. PG16 is supported until November 2028. Plan an upgrade to 17 or 18.

### Cited Findings
- Per-role timeouts, e.g. `ALTER ROLE campus_api SET statement_timeout='5s'; SET idle_in_transaction_session_timeout='30s'; SET lock_timeout='3s'`. Give the worker a longer statement_timeout. PG17 adds `transaction_timeout`. — [Client connection defaults](https://www.postgresql.org/docs/16/runtime-config-client.html)
- Other levers: `ROLE ... CONNECTION LIMIT n`, `max_connections`, and `superuser_reserved_connections`. — [CREATE ROLE](https://www.postgresql.org/docs/16/sql-createrole.html)
- pgxpool `pool_max_conns` can go in the DSN. — [pgxpool](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#ParseConfig)
- Versioning policy: a major version is supported for 5 years, minor releases ship at least quarterly, and running the latest minor is advised. 16 has EOL Nov 2028. — [Versioning](https://www.postgresql.org/support/versioning/)
- Security page (fetched Dec 2026): latest minors are 18.7, 17.12, 16.16 and 15.20, and PG19 was released Nov 19, 2026. 16.16 fixes a large batch of CVEs. Many are CVSS 8.8 arbitrary-code-execution bugs that require an authenticated SQL user, e.g. type confusion, use-after-free and buffer overflows in plpgsql, tsvector, to_char and regexp. Others include RLS bypasses and client tool (pg_dump, pg_restore, psql) injection issues. Earlier notable ones: CVE-2025-1094 (quoting APIs, 16.7), CVE-2024-10979 (PL/Perl env, 16.5), CVE-2024-7348 (pg_dump, 16.4), CVE-2026-6479 (SSL/GSS DoS, 16.14). — [security page](https://www.postgresql.org/support/security/)
  - Caveat: the 2026 CVE IDs on the page use unusually large numbers (e.g. CVE-2026-120154). I am reporting them exactly as the fetch returned them. Verify the IDs before quoting.

### Inferences
- Because most of these CVEs need authenticated SQL access, least privilege matters: no CREATE on schemas, no untrusted procedural languages (PL/Perl), and no extensions beyond what is needed. Patching remains essential, since even a low-privilege app role can trigger many of them.
- Use Dependabot or Renovate on `postgres:16.x-bookworm` tags, preferably pinned by digest.

### Gaps
- Minor-version support across managed providers was not verified.

## Postgres Docker image hardening

### Takeaway
Pass credentials through `POSTGRES_PASSWORD_FILE` with Compose secrets. Use the bootstrap superuser only for initialization, and create the app roles in an init script or a migration. Pin the image version and digest, enable data checksums, drop host port publishing, keep pg_hba strict, and run with `no-new-privileges` and minimal capabilities.

### Cited Findings
- `_FILE` variants exist only for POSTGRES_PASSWORD, POSTGRES_USER, POSTGRES_DB and POSTGRES_INITDB_ARGS. Init scripts in `/docker-entrypoint-initdb.d` run only when the data directory is empty. The image supports `--user` with the caveat about /etc/passwd. In PG18 images, PGDATA moved to `/var/lib/postgresql/18/docker` and the volume mount moved to `/var/lib/postgresql`, which matters for the upgrade. — [Docker Hub postgres](https://hub.docker.com/_/postgres) (fetched)
- Compose secrets mount at `/run/secrets/<name>`. — [Compose secrets](https://docs.docker.com/compose/how-tos/use-secrets/)
- Example:
```yaml
services:
  db:
    image: postgres:16.16-bookworm   # pin digest too
    environment:
      POSTGRES_USER_FILE: /run/secrets/pg_super_user
      POSTGRES_PASSWORD_FILE: /run/secrets/pg_super_password
      POSTGRES_INITDB_ARGS: "--data-checksums --auth-host=scram-sha-256"
    secrets: [pg_super_user, pg_super_password]
    security_opt: ["no-new-privileges:true"]
    volumes: ["pgdata:/var/lib/postgresql/data", "./pg/pg_hba.conf:/etc/postgresql/pg_hba.conf:ro"]
    command: ["postgres", "-c", "hba_file=/etc/postgresql/pg_hba.conf", "-c", "ssl=on",
              "-c", "ssl_cert_file=/run/secrets/pg_server_crt", "-c", "ssl_key_file=/run/secrets/pg_server_key"]
    # no ports: section
secrets:
  pg_super_password: { file: ./secrets/pg_super_password }
```

### Inferences
- The app roles' passwords also need delivery through secrets to the API and worker, by building the DSN from files at startup rather than putting it in environment variables or `.env` in git.
- The secret file mounted for the TLS key must have permissions the postgres UID accepts (0600). Compose file secrets keep host permissions, so you may need an entrypoint that copies the key and runs chmod.

### Gaps
- I did not verify whether the official image currently runs cleanly with `read_only: true` plus tmpfs for /var/run/postgresql.
