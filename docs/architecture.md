# CampusFlow architecture

CampusFlow uses a modular monolith with a separate scheduling worker. The API owns transactional workflows and exposes versioned HTTP endpoints. Domain services are organized by capability rather than by transport layer.

## Module boundaries

- `auth` owns identity, sessions, and role claims.
- `users` owns user profiles and role assignments.
- `academic` owns departments, programs, courses, and sections.
- `faculty` owns teaching availability and workload preferences.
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
3. The scheduler checks hard constraints such as faculty, section, room, capacity, and laboratory conflicts.
4. A feasible solution is scored against soft constraints.
5. Administrators review and approve the result.
6. The approved timetable is published and notifications are emitted.

## Data ownership

PostgreSQL is the source of truth for transactional records. Services should use explicit migrations and avoid sharing mutable state across module boundaries. Analytics may read normalized operational data but should not become the owner of source records.

## Security boundary

Authentication establishes the user identity. Authorization is enforced again at the service boundary using the actor role and resource ownership. Audit entries should be written for administrative changes, schedule publication, reservation changes, and inventory custody transitions.
