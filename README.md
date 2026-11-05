# CampusFlow

CampusFlow is a university operations system: departments and courses, faculty availability, rooms and reservations, exams, equipment inventory, and timetable generation.

## Features

- Departments, programs, courses, and sections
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

Requires Go 1.23, Node.js 22, and Docker.

```bash
cp .env.example .env
make db-up
cd apps/web && npm install && cd ../..
make check
```

Before running anything, set your own values in `.env`: a database password, and `CAMPUSFLOW_JWT_SECRET` (generate one with `openssl rand -hex 32`). To be able to log in, also set the `CAMPUSFLOW_BOOTSTRAP_ADMIN_*` values; that account is created when the API starts.

Run the API with `make api-run`, and the dashboard with `npm run dev` in `apps/web`, then open http://localhost:3000. Run the scheduler worker with `make worker-run`. Or run the database, API and worker together with `docker compose up --build`.

## API

The implemented endpoints are documented in `docs/openapi.yaml`. Log in with `POST /api/v1/auth/login` and send the returned token as `Authorization: Bearer <token>`.

- Passwords are stored as bcrypt hashes. Tokens are signed JWTs (HS256) and are revoked on logout.
- Five failed logins lock an email for 15 minutes.
- Users endpoints need the super_admin, department_admin or hod role. Creating rooms needs a manager role. A reservation belongs to the user who made it and can be cancelled only by them or a manager.

## Database

- PostgreSQL is used when `CAMPUSFLOW_DATABASE_URL` is set; otherwise data is kept in memory and lost on restart.
- On startup the API applies any new files from `db/migrations` in order and records them in `schema_migrations`. It refuses to start if an applied migration file was edited: add a new migration instead.
- Queries live in `services/api/internal/store/queries` and Go code is generated from them with [sqlc](https://sqlc.dev) (`make sqlc`). CI fails if the generated code is out of date.
- The database rejects overlapping bookings of the same room (migration 005), so double-booking is impossible even with several API instances.
- Tests that need PostgreSQL run when `CAMPUSFLOW_TEST_DATABASE_URL` is set and are skipped otherwise. Each test gets its own temporary database. CI always runs them.

## Status

- Users, logins and facilities with reservations are stored in PostgreSQL.
- Only auth, users, facilities and timetable jobs have HTTP endpoints. Academic, calendar, faculty, exams, inventory, maintenance, notifications, analytics and audit exist as tested in-memory services without endpoints or database storage.
- Timetable generation runs as queued jobs: the API stores requests and the scheduler worker solves them. Generated timetables cannot be approved or published yet.
- The dashboard is not connected to the API yet, so it shows empty states.

## Scheduler

The solver books every weekly session each offering needs, using backtracking with the hardest-to-place offerings first. It never double-books a room, faculty member or section, puts an offering's sessions on different days, and, when room and availability data is given, uses only rooms that are big enough (and labs where needed) at times the faculty member is available. A timetable loses points for each class beyond three on the same day.

Timetables are generated in the background:

1. `POST /api/v1/schedules/jobs` (super_admin, department_admin or hod) checks the request and queues it, returning 202.
2. The worker (`services/scheduler/cmd/worker`) claims jobs with `FOR UPDATE SKIP LOCKED`, so several workers can run safely. Each job has a time limit (`CAMPUSFLOW_WORKER_JOB_TIMEOUT`, default 2m).
3. `GET /api/v1/schedules/jobs/{id}` shows `completed` with the timetable, or `failed` with the reason.

If a worker dies, its lease expires and another worker retries the job; after three attempts the job is failed. On shutdown a worker hands its job back to the queue. The worker may log "relation does not exist" until the API has applied the migrations; it keeps retrying.
