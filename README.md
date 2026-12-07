# CampusFlow

CampusFlow is a university operations system: departments and courses, faculty availability, rooms and reservations, exams, equipment inventory, and timetable generation.

## Features

- Schools, departments and institutes
- Programs by degree level, courses, and sections by admission session
- Student enrolment by registration number
- Faculty profiles, availability windows, and workload
- Room and laboratory reservations with conflict checks
- Exam scheduling and room allocation
- Equipment inventory, checkout, and maintenance requests
- Notifications, audit log, and usage reports
- Timetable generation that rejects room, faculty, and section clashes

## Stack

| Part | Technology |
| --- | --- |
| Web | Next.js, React, TypeScript, Tailwind CSS |
| API | Go, Gin |
| Scheduler | Go, run as a background worker |
| Database | PostgreSQL (schema in `db/migrations`) |
| Local services | Docker Compose |

## Layout

```text
apps/web/              Next.js dashboard
services/api/          Go HTTP API
services/scheduler/    Go timetable worker
db/migrations/         PostgreSQL schema
docs/                  Architecture notes and OpenAPI spec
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
