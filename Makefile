.PHONY: api-test api-build api-run worker-run sqlc scheduler-test web-typecheck web-test check db-up db-down

api-test:
	cd services/api && go test ./...

api-build:
	cd services/api && go build ./...

# Runs the API with the settings from .env.
api-run:
	set -a; . ./.env; set +a; cd services/api && CAMPUSFLOW_MIGRATIONS_DIR=../../db/migrations go run ./cmd/api

# Runs the timetable worker with the settings from .env (start the API first).
worker-run:
	set -a; . ./.env; set +a; cd services/scheduler && go run ./cmd/worker

# Regenerates services/api/internal/store/dbgen after editing queries or migrations.
sqlc:
	cd services/api && sqlc generate
	cd services/scheduler && sqlc generate

scheduler-test:
	cd services/scheduler && go test ./...

web-typecheck:
	cd apps/web && npx tsc --noEmit

web-test:
	cd apps/web && npm test

check: api-build api-test scheduler-test web-typecheck web-test

db-up:
	scripts/generate-secrets.sh
	docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d postgres

db-down:
	docker compose down
