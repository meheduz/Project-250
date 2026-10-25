# CampusFlow

CampusFlow is a university operations and resource management platform.

## Initial architecture

- `apps/web` — Next.js and TypeScript frontend
- `services/api` — Go and Gin backend API
- `services/scheduler` — Go timetable optimization worker
- `db` — PostgreSQL schema and migrations

The system will be developed as a modular monolith first, with scheduling work isolated in a background worker so timetable generation does not block normal API requests.

## Development milestones

1. Repository foundation
2. Database schema and migrations
3. Authentication and role-based access control
4. Institutional, faculty, and facility management
5. Timetable generation and schedule approval

