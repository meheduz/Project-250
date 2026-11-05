# Contributing to CampusFlow

## Local setup

1. Install Go 1.23, Node.js 22, and Docker.
2. Copy `.env.example` to `.env`.
3. Start PostgreSQL with `make db-up`.
4. Install web dependencies with `npm install` in `apps/web`.
5. Run every check with `make check` (API build and tests, scheduler tests, web type check and tests).
6. To include the PostgreSQL tests, set `CAMPUSFLOW_TEST_DATABASE_URL` (for example to the Compose database) before `make check`.

## Database changes

- Never edit a migration that has been applied anywhere; add a new `NNN_name.sql` file in `db/migrations`.
- After changing migrations or files in `services/api/internal/store/queries`, run `make sqlc` and commit the generated code.

## Change workflow

Create a focused branch for each feature or fix. Keep changes within one domain boundary when possible. Add tests for validation rules, state transitions, and authorization decisions. Update the OpenAPI document when an HTTP contract changes.

## Commit conventions

Use a short imperative subject and a conventional prefix:

- `feat`: new product capability
- `fix`: defect correction
- `docs`: documentation-only change
- `test`: test coverage
- `chore`: tooling or maintenance

## Review checklist

- Does the change have focused tests?
- Are hard scheduling constraints validated before optimization?
- Are role and ownership checks enforced at the service boundary?
- Are database changes represented by an ordered migration?
- Is sensitive data excluded from logs and responses?
- Does the change preserve backward compatibility or document the migration?
