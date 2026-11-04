# Contributing to CampusFlow

## Local setup

1. Install Go 1.23, Node.js 22, Docker, and Docker Compose.
2. Copy `.env.example` to `.env` and adjust local values if needed.
3. Start PostgreSQL with `make db-up`.
4. Run API tests with `make api-test`.
5. Run the web type check with `make web-typecheck`.

## Change workflow

Create a focused branch for each feature or fix. Keep changes within one domain boundary when possible. Add tests for validation rules, state transitions, and authorization decisions. Update the OpenAPI document when an HTTP contract changes.

## Commit conventions

Use a short imperative subject and a conventional prefix:

- `feat`: new product capability
- `fix`: defect correction
- `docs`: documentation-only change
- `test`: test coverage
- `chore`: tooling or maintenance

Each commit should represent a meaningful milestone and should leave the repository understandable to the next contributor.

## Review checklist

- Does the change have focused tests?
- Are hard scheduling constraints validated before optimization?
- Are role and ownership checks enforced at the service boundary?
- Are database changes represented by an ordered migration?
- Is sensitive data excluded from logs and responses?
- Does the change preserve backward compatibility or document the migration?
