# CampusFlow

CampusFlow is a university operations platform. It runs the day-to-day work around teaching space and time: academic structure, faculty availability, room and lab bookings, exams, equipment, maintenance, and automatic timetable generation with review and publication.

It sits beside a university's student information system (Banner, Workday, PeopleSoft, SITS and others) instead of replacing it, exchanging data through CSV import and export, calendar feeds and single sign-on.

## Contents

- [Features](#features)
- [System design](#system-design)
- [Architecture](#architecture)
- [Repository layout](#repository-layout)
- [Getting started](#getting-started)
- [Working with other campus systems](#working-with-other-campus-systems)
- [Deploying](#deploying)
- [API](#api) · [Roles](#roles) · [Web app](#web-app) · [Database](#database) · [Scheduler](#scheduler)
- [Status and known limitations](#status)

## Features

| Area | What it covers |
| --- | --- |
| Academic structure | Schools, departments and institutes; programs by degree level; courses; sections by admission session; terms and the academic calendar |
| People | Users with six roles, student enrolment by registration number, faculty profiles, availability windows and workload limits |
| Facilities | Rooms and laboratories, reservations with database-enforced conflict checks |
| Timetabling | Constraint-based generation as background jobs, draft review, approval and publication, per-section weekly routines with PDF download |
| Exams | Exam scheduling and room allocation |
| Operations | Equipment inventory and checkout, maintenance requests, notifications and announcements |
| Oversight | Append-only audit log and usage reports |
| Integration | CSV import/export, iCalendar subscriptions, OpenID Connect single sign-on |

## System design

### Goals and constraints

- **Correctness over cleverness.** Double-booking a room, teacher or section must be impossible, not just unlikely. Conflicts are rejected by the database itself, not only by application code.
- **One source of truth.** PostgreSQL holds every record. Services do not share mutable state in memory, so the API and worker can run as several instances.
- **Slow work off the request path.** Timetable generation can take minutes, so it runs in a separate worker fed by a database-backed queue.
- **Secure by default.** The browser never sees an API token, every permission is checked in the API, each process gets its own least-privilege database role, and secrets live in files rather than environment variables.
- **Small to run.** A single `docker compose up` brings up the whole stack on one server; there is no message broker, cache or search cluster to operate.

### Key decisions

| Decision | Choice | Why |
| --- | --- | --- |
| Service shape | Modular monolith API + separate scheduling worker | Transactional workflows stay in one process and one database transaction; only the CPU-heavy solver is split out |
| Job queue | PostgreSQL table claimed with `FOR UPDATE SKIP LOCKED` | No extra infrastructure; jobs are transactional with the rest of the data; several workers can run safely |
| Conflict prevention | Exclusion constraint on room bookings (migration 005) plus solver hard constraints | Holds even with concurrent requests and multiple API instances |
| Data access | Hand-written SQL compiled to Go with sqlc | Type-safe queries without an ORM; CI fails if generated code drifts |
| Sessions | Signed JWT (HS256) in an httpOnly cookie held by the Next.js server, with server-side revocation and token versioning | Stateless checks, but logout, password changes and deactivation still take effect at once |
| Web ↔ API | Next.js server acts as a backend-for-frontend proxy with an allowlist | Token stays server-side; CSRF and origin checks happen in one place |
| Workflow state | Explicit status transitions (draft → approved → published → archived) checked in SQL | Two reviewers acting at once cannot both succeed; the loser gets 409 |

### Scaling

- **API**: stateless apart from PostgreSQL, so it scales horizontally behind the proxy. Login lockouts and revoked sessions are stored in the database, not in memory.
- **Worker**: add more worker containers; `SKIP LOCKED` hands each job to exactly one of them. Each job has a time limit and a lease, so a crashed worker's job is retried (up to three attempts).
- **Database**: the single scaling limit. Indexes cover the common lookups; read replicas and connection pooling (PgBouncer) are the next step if needed.
- **Request limits**: bodies are capped at 1 MB (2 MB at the proxy) and solver requests are capped in size (offerings, slots, rooms, unavailability), so one request cannot tie up a worker.

## Architecture

### Components

![CampusFlow architecture](docs/diagrams/architecture.svg)

| Component | Technology | Responsibility |
| --- | --- | --- |
| Caddy | Caddy 2 | The only published service (80/443). Terminates TLS with automatic certificates, sets the real client address, limits request size |
| Web app | Next.js, React, TypeScript, Tailwind CSS, TanStack Query | All pages; holds the session cookie and proxies an allowlist of API areas; SSO and calendar routes |
| API | Go, Gin, pgx, sqlc | Authentication, authorization, validation, every domain workflow, audit logging, queueing timetable jobs |
| Scheduler worker | Go | Claims queued jobs, runs the backtracking solver under a time limit, writes results back |
| PostgreSQL | PostgreSQL 16 | Source of truth for all records, the job queue, sessions and lockouts, append-only audit log |
| migrate | API binary, `migrate` command | Applies ordered SQL migrations as the schema owner, then exits |
| backup | `pg_dump` | Daily dump to a volume, keeps 14 days |

### API modules

The API is a modular monolith organised by capability, under `services/api/internal/`:

| Module | Owns |
| --- | --- |
| `auth`, `sso` | Passwords, sessions, tokens, lockouts, OpenID Connect sign-in |
| `users` | Accounts and role assignment |
| `academic` | Schools, departments, programs, courses, sections, terms, calendar, offerings, students |
| `faculty` | Teaching availability and workload limits |
| `facilities` | Rooms, laboratories and reservations |
| `schedules` | Timetable jobs, drafts, review and publication |
| `routine` | A section's weekly routine grid and its PDF |
| `exams` | Exam schedules and room allocation |
| `inventory`, `maintenance` | Equipment custody and loans; fault reports and their workflow |
| `notifications` | Alerts and announcements |
| `calendar` | Private iCalendar feeds |
| `imports` | All-or-nothing CSV import and CSV export |
| `analytics` | Usage reports |
| `audit` | Record of every successful change |
| `http`, `httpx`, `config`, `database`, `store` | Router and middleware, helpers, settings, migrations, generated queries |

Each module exposes a handler that registers its routes under `/api/v1`. Modules talk to the database through sqlc-generated queries in `store/dbgen`, never through each other's tables directly.

### Request flow

![Request flow](docs/diagrams/request-flow.svg)

Every request re-checks the account, so deactivating a user, changing a role or changing a password takes effect immediately.

### Timetable generation flow

![Timetable generation flow](docs/diagrams/timetable-flow.svg)

Hard constraints (never violated): no room, teacher or section is booked twice at once; an offering's sessions fall on different days; rooms are large enough and are labs where needed; teachers are only booked when available. Soft constraints lower a timetable's score, such as more than three classes on the same day.

### Data model

![Data model](docs/diagrams/data-model.svg)

The schema lives in `db/migrations` (`001`–`013`) and is applied in order. Notable database-level rules: overlapping bookings of a room are rejected by an exclusion constraint; only one timetable per term can be published; the audit log is append-only for the API's role.

### Security architecture

| Layer | Controls |
| --- | --- |
| Edge | TLS only, HSTS, request body limit, real client IP set by Caddy (client-sent `X-Forwarded-For` ignored) |
| Web app | Token in an httpOnly, SameSite=Strict `__Host-` cookie; CSRF check via `Sec-Fetch-Site`/`Origin`; API allowlist; strict CSP, `frame-ancestors 'none'`, nosniff |
| API | JWT with issuer, audience and expiry required; revocation on logout; token version bumped on password change; bcrypt with constant-time behaviour for unknown emails; 5-failure lockout; per-IP rate limit trusted only from the web container; role checks on every route; panic recovery without leaking details |
| Database | Three roles: `campus_migrator` owns the schema, `campus_api` reads and writes rows only, `campus_worker` touches only the job queue; append-only audit log |
| Runtime | Non-root containers, all capabilities dropped, read-only filesystems, `no-new-privileges`, memory and PID limits, distroless Go images; secrets as files under `/run/secrets` |
| Supply chain | Pinned GitHub Actions, `govulncheck`, staticcheck, Dependabot, `npm ci --ignore-scripts` |

### Deployment topology

![Deployment topology](docs/diagrams/deployment.svg)

A hosted alternative (Supabase for PostgreSQL, Render for the API and worker, Vercel for the web app) is described in [docs/deploy-cloud.md](docs/deploy-cloud.md).

## Repository layout

```text
apps/web/                 Next.js app: pages under app/(app), BFF routes under app/api, shared code in lib/
services/api/             Go HTTP API
  cmd/api/                entry point (serve, migrate, healthcheck)
  internal/<module>/      one package per capability (see API modules)
  internal/store/         SQL queries and sqlc-generated Go
services/scheduler/       Go timetable worker
  solver/                 constraint solver and validator
  jobs/, worker/          job model, queue claiming and leases
db/migrations/            ordered PostgreSQL schema
db/init/                  database role setup on first start
deploy/                   Caddyfile, CI compose file
docs/                     architecture notes, OpenAPI spec, accessibility, cloud deployment
scripts/                  secret generation, backup and restore test
docker-compose.yml        production-shaped stack
docker-compose.dev.yml    local ports for development
render.yaml               hosted deployment blueprint
```

## Getting started

Requires Go 1.26, Node.js 22, and Docker.

```bash
cp .env.example .env
make db-up            # creates secrets/ and starts PostgreSQL on localhost
cd apps/web && npm install && cd ../..
make check
```

`make db-up` runs `scripts/generate-secrets.sh`, which writes random passwords and the token signing key to `secrets/` (ignored by git). Put the database superuser password from `secrets/db_superuser_password` into `CAMPUSFLOW_DATABASE_URL` in `.env`, and set `CAMPUSFLOW_JWT_SECRET` (`openssl rand -hex 32`). To be able to sign in, also set the `CAMPUSFLOW_BOOTSTRAP_ADMIN_*` values; that account is created when the API starts.

Run the API with `make api-run`. For the web app, put `CAMPUSFLOW_API_URL=http://localhost:8080` in `apps/web/.env.local`, run `npm run dev` in `apps/web`, then open http://localhost:3000 and sign in with the bootstrap admin. Run the scheduler worker with `make worker-run`.

## Working with other campus systems

CampusFlow sits beside the student information system (Banner, Workday, PeopleSoft, SITS and others) instead of replacing it:

- **CSV import** (Import data, for administrators): schools, departments, programs, courses, sections, rooms, people and course offerings, from your SIS exports. Every import is all or nothing: check a file first to see each problem with its line number, and nothing is saved until every row is valid. Re-importing updates existing records, matched by code or email. Imports never change an existing account's role. People imported this way have no password; they sign in with single sign-on, or after an administrator sets one.
- **CSV export**: a published timetable downloads as one row per weekly class (course, section, teacher email, room code) to load back into the SIS.
- **Calendar subscriptions**: on the Account page anyone can create a private link that Google Calendar, Outlook and Apple Calendar subscribe to. It holds their weekly classes (repeating until the term ends and skipping holidays), published exams, room bookings and term dates, in the campus time zone (`CAMPUSFLOW_TIMEZONE`). Only a hash of the link is stored; it can be reset or turned off.
- **Single sign-on** with OpenID Connect (Microsoft Entra ID, Google Workspace, Okta, Keycloak, or Shibboleth with an OIDC front end): see the `CAMPUSFLOW_OIDC_*` settings in `.env.example`. Register CampusFlow with the redirect URL `https://<your domain>/api/sso/callback`. People sign in to existing accounts, matched by verified email; you can restrict sign-in to your email domains.

## Accessibility

The web app is checked against WCAG 2.1 AA with axe-core on every pull request, at desktop and phone widths. See [docs/accessibility.md](docs/accessibility.md) for what is covered and the manual testing still needed before publishing a VPAT.

## Deploying

`docker compose up -d --build` runs the production-shaped stack:

- **Caddy** is the only service published (ports 80/443). Set `CAMPUSFLOW_DOMAIN` in `.env` to the public host name and point DNS at the server; Caddy obtains and renews the TLS certificate. The web app, API and database are reachable only on the internal network.
- **Secrets** are files in `secrets/` (create them with `scripts/generate-secrets.sh`), mounted at `/run/secrets`; nothing secret is in environment variables or images. The bootstrap admin password is `secrets/bootstrap_admin_password`; change it after the first sign-in.
- **Database roles**: on first start the database gets three roles (`db/init/roles.sql`). `campus_migrator` owns the schema and runs migrations in the one-off `migrate` service; the API's `campus_api` can only read and write rows; the worker's `campus_worker` can only use the job queue. The audit log is append-only. For a database created before this, run `db/init/roles.sql` once by hand (see the comment at its top).
- **Containers** run as non-root users with all Linux capabilities dropped, read-only filesystems, `no-new-privileges` and memory limits. The Go services use distroless images.
- **Backups**: the `backup` service writes a `pg_dump` daily to the `campusflow-backups` volume and keeps 14 days. Copy that volume off the server (object storage or another machine), and check restores regularly with `scripts/restore-test.sh`. For point-in-time recovery, add WAL archiving (pgBackRest or WAL-G) to an object store.
- **Login rate limiting** is per client address, which Caddy reports and the web app passes on; the API trusts that header only from the web container.

### Hosted: Supabase, Render and Vercel

To run without your own server, the database can live on Supabase, the API and timetable worker on Render (`render.yaml`), and the web app on Vercel (root directory `apps/web`). See [docs/deploy-cloud.md](docs/deploy-cloud.md) for the steps and the settings each service needs.

## API

The implemented endpoints are documented in `docs/openapi.yaml`. Log in with `POST /api/v1/auth/login` and send the returned token as `Authorization: Bearer <token>`.

- Passwords are stored as bcrypt hashes. Tokens are signed JWTs (HS256) and are revoked on logout.
- Five failed logins lock an email for 15 minutes.
- Every request checks the account, so deactivating a user or changing their role takes effect at once.
- Nobody can hand out a role they could not manage: only a super admin creates admins, and a hod manages faculty and students.
- Bookings cannot start in the past.
- Users endpoints need the super_admin, department_admin or hod role. Creating rooms needs a manager role. A reservation belongs to the user who made it and can be cancelled only by them or a manager.
- Changing or resetting a password ends that account's sessions. With PostgreSQL, logouts and lockouts survive an API restart.

## Roles

| Role | Can do, beyond reading the catalog, booking rooms and reporting faults |
| --- | --- |
| super_admin | Everything, including the audit log |
| department_admin | Academic records, users below admin level, scheduling, exam publication, rooms, equipment, maintenance, announcements, reports |
| hod | Faculty and student users, offerings, workload, scheduling drafts, exam drafts, reports |
| faculty | Their own availability |
| student | Nothing further |
| facility_manager | Rooms, equipment, maintenance, reports |

Roles are university-wide: a department_admin or hod is not limited to their own department.

## Web app

The browser never holds the API token. Signing in goes through `/api/session` in the Next.js server, which keeps the token in an httpOnly, SameSite=Strict cookie. Pages call `/api/v1/...` on the same server, which adds the token and forwards only an allowlist of API areas (login and logout go through `/api/session`). Pages hide what a role cannot use, but the API enforces every permission itself.

## Database

- PostgreSQL is used when `CAMPUSFLOW_DATABASE_URL` is set; otherwise data is kept in memory and lost on restart.
- `campusflow-api migrate` applies any new files from `db/migrations` in order and records them in `schema_migrations`. In development the API does this itself on startup; with `CAMPUSFLOW_AUTO_MIGRATE=false` (as in Compose) it only checks the schema is current and refuses to start otherwise. Either way it refuses to run if an applied migration file was edited: add a new migration instead.
- Queries live in `services/api/internal/store/queries` and Go code is generated from them with [sqlc](https://sqlc.dev) (`make sqlc`). CI fails if the generated code is out of date.
- The database rejects overlapping bookings of the same room (migration 005), so double-booking is impossible even with several API instances.
- Tests that need PostgreSQL run when `CAMPUSFLOW_TEST_DATABASE_URL` is set and are skipped otherwise. Each test gets its own temporary database. CI always runs them.

## Status

- Every feature listed above has API endpoints and web pages.
- Departments, calendar, offerings, availability, exams, equipment, maintenance, notifications, the audit log, reports and timetable generation need PostgreSQL. Without it only sign-in, users, rooms and reservations work, in memory.
- Timetable generation runs as queued jobs: the API stores requests and the scheduler worker solves them. A job can be built from a term's offerings, rooms and availability, or from JSON. Completed jobs become draft timetables that are reviewed and published.

### Known limitations

- A student belongs to one section, so retakes and courses taken with another section are not modelled. Students who are not enrolled receive every exam notice.
- Residential halls, admissions, fees, results and grades are not covered.
- There is no per-department scoping of permissions.
- The default weekly teaching limit (18 sessions) is fixed in code; it can be changed per teacher.
- Published timetables are stored with their sessions in `timetables`; the older `timetable_slots` table is unused.
- There is no self-service password reset by email; an admin sets a new password.

## Setting up a university

Nothing about any particular university is built in. Enter records on the Academics page in this order: schools; departments and institutes; programs and courses; sections (one per batch and group); terms. Then create student accounts on the Users page and enrol each on the Students tab. Enrolled students see their own classes and exams first and are the ones told about them.

## Scheduler

The solver books every weekly session each offering needs, using backtracking with the hardest-to-place offerings first. It never double-books a room, faculty member or section, puts an offering's sessions on different days, and, when room and availability data is given, uses only rooms that are big enough (and labs where needed) at times the faculty member is available. A timetable loses points for each class beyond three on the same day.

Timetables are generated in the background:

1. `POST /api/v1/schedules/jobs` (super_admin, department_admin or hod) checks the request and queues it, returning 202.
2. The worker (`services/scheduler/cmd/worker`) claims jobs with `FOR UPDATE SKIP LOCKED`, so several workers can run safely. Each job has a time limit (`CAMPUSFLOW_WORKER_JOB_TIMEOUT`, default 2m).
3. `GET /api/v1/schedules/jobs/{id}` shows `completed` with the timetable, or `failed` with the reason.

If a worker dies, its lease expires and another worker retries the job; after three attempts the job is failed. On shutdown a worker hands its job back to the queue. The worker may log "relation does not exist" until the API has applied the migrations; it keeps retrying.

### Review and publication

1. A super_admin, department_admin or hod creates a draft from a completed job (`POST /api/v1/timetables`). The draft keeps a copy of the job's sessions.
2. A super_admin or department_admin approves or rejects it; rejecting needs a note. Only a super admin may approve a draft they created themselves.
3. An approved timetable is published (`POST /api/v1/timetables/{id}/publish`). The previous one for the term is archived in the same transaction, and the database allows only one published timetable per term.
4. Every signed-in user can read it with `GET /api/v1/terms/{id}/timetable`, or on the Schedule page.

Each step only applies from the expected status, so two reviewers acting at once cannot both succeed; the second gets 409.
