.PHONY: api-test api-build web-typecheck db-up db-down

api-test:
	go test ./services/api/...

api-build:
	go build ./services/api/...

web-typecheck:
	cd apps/web && npx tsc --noEmit

db-up:
	docker compose up -d postgres

db-down:
	docker compose down
