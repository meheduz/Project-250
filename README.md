s# CampusFlow

CampusFlow is an intelligent university operations and resource management platform. It brings institutional administration, faculty coordination, facilities, examinations, inventory, and scheduling into one system.

The platform is designed to reduce manual coordination, prevent scheduling conflicts, and help universities use their people, rooms, laboratories, and equipment more effectively.

## Core capabilities

- Institutional, department, program, and course management
- Faculty profiles, availability, and teaching workload tracking
- Constraint-based timetable generation
- Classroom and laboratory registration and reservations
- Examination scheduling and room allocation
- Equipment inventory, borrowing, maintenance, and utilization tracking
- Operational analytics and centralized notifications

## Architecture

CampusFlow starts as a modular monolith with clear boundaries between business capabilities. The timetable generator runs as a background Go worker so resource-intensive optimization does not block normal API requests.

| Area | Technology | Responsibility |
| --- | --- | --- |
| Web application | Next.js, TypeScript, Tailwind CSS, shadcn/ui | User-facing workflows and dashboards |
| API | Go, Gin | Authentication, authorization, and domain APIs |
| Scheduler | Go | Timetable generation and constraint optimization |
| Database | PostgreSQL | Central transactional data store |
| Database access | pgx, sqlc | Typed and efficient PostgreSQL access |
| Deployment | Docker, Docker Compose | Reproducible local and production environments |

## Repository layout

```text
apps/web/              Next.js frontend
services/api/          Go HTTP API
services/scheduler/    Go timetable optimization worker
db/migrations/         PostgreSQL schema migrations
```

## Scheduling engine

The scheduling engine will enforce hard constraints such as faculty, room, and student-section conflicts, room capacity, laboratory compatibility, availability, and required weekly sessions.

It will optimize soft constraints such as faculty idle time, excessive consecutive classes, preferred teaching hours, session distribution, and classroom utilization. Candidate techniques include constraint propagation, backtracking, minimum remaining values, forward checking, and soft-constraint scoring.

## Development milestones

1. Repository foundation
2. Database schema and migrations
3. Authentication and role-based access control
4. Institutional, faculty, and facility management
5. Timetable generation and schedule approval
6. Examination, inventory, analytics, and notifications

## Current status

The repository currently contains the project foundation and the first PostgreSQL migration for roles, departments, and users. Application services are being added incrementally as each domain milestone is defined and tested.

## Project principles

- Keep domain modules isolated and easy to evolve.
- Validate hard scheduling constraints before optimizing preferences.
- Prefer explicit migrations and typed data access.
- Keep commits focused on meaningful project milestones.

