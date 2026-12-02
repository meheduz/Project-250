# CampusFlow architecture

CampusFlow uses a modular monolith with a separate scheduling worker. The API owns transactional workflows and exposes versioned HTTP endpoints. Domain services are organized by capability rather than by transport layer.

## Module boundaries

- `auth` owns identity, sessions, and role claims.
- `users` owns user profiles and role assignments.
- `academic` owns departments, programs, courses, sections, terms, the academic calendar, and course offerings.
- `faculty` owns teaching availability and workload limits.
- `facilities` owns rooms, laboratories, and reservations.
- `exams` owns examination schedules and room allocation.
- `inventory` owns equipment custody and maintenance state.
- `maintenance` owns facility issue workflows.
- `notifications` owns user-facing operational alerts.
- `analytics` owns derived operational metrics.
- `audit` records administrative actions.

## Scheduling flow

1. An administrator submits a generation request for an academic term.
2. The API validates the request and queues a background job.
3. The worker runs a constraint-satisfaction search (`services/scheduler/solver`): dynamic most-constrained-first ordering, forward checking of every unassigned session's remaining slots, symmetry breaking between sessions of one offering, and restarts with a doubling node limit. Hard rules: teacher, section and room clashes, teacher availability, room capacity, lab sessions in lab rooms.
4. When a feasible timetable is found, local search improves the soft score for up to 10 seconds: teacher preferences (weighted), idle gaps and long runs in a teaching day, and room fit. The search reports three outcomes: a timetable, proven infeasible, or gave up within its budget.
5. A scheduler may move single sessions of the draft; each move is re-checked against every hard rule.
6. A head of department or administrator approves (not their own draft) or rejects.
7. Publishing is refused if a room reservation now overlaps a session; then the timetable is published and notifications are emitted. Exams cannot be booked over a published class.

## Data ownership

PostgreSQL is the source of truth for transactional records. Services should use explicit migrations and avoid sharing mutable state across module boundaries. Analytics may read normalized operational data but should not become the owner of source records.

## Security boundary

Authentication establishes the user identity. Authorization is enforced by the API using the actor role and resource ownership. Every successful request that changes something is written to the audit log, without its body.

## Database security

Every table has row-level security on (migration 018). Only the `campus_api` and `campus_worker` roles have a policy (`campusflow_app`), so Supabase's public `anon` and `authenticated` roles see nothing even if granted. New tables must get the same policy; see CONTRIBUTING.md.
