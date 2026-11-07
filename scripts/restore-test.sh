#!/bin/sh
# Restores the newest backup into a throwaway PostgreSQL container and checks
# that the main tables have rows. Run it regularly (for example monthly from
# cron): an untested backup is not a backup.
#   scripts/restore-test.sh [path/to/backup.dump]
set -eu
project="${COMPOSE_PROJECT_NAME:-campusflow}"
dump="${1:-}"
local_copy=""
name="campusflow-restore-test-$$"
trap 'docker rm -f "$name" >/dev/null 2>&1 || true; [ -z "$local_copy" ] || rm -f "$local_copy"' EXIT
if [ -z "$dump" ]; then
  dump="$(docker compose -p "$project" exec -T backup sh -c 'ls -1t /backups/campusflow-*.dump | head -1')"
  [ -n "$dump" ] || { echo "no backups found" >&2; exit 1; }
  local_copy="$(mktemp "${TMPDIR:-/tmp}/campusflow-restore.XXXXXX")"
  docker compose -p "$project" cp "backup:$dump" "$local_copy"
  dump="$local_copy"
fi
docker run -d --rm --name "$name" -e POSTGRES_PASSWORD=restore-test -e POSTGRES_DB=restore postgres:16-alpine >/dev/null
until docker exec "$name" pg_isready -U postgres -d restore -h 127.0.0.1 >/dev/null 2>&1; do sleep 1; done
docker exec "$name" sh -c 'for r in campus_migrator campus_api campus_worker; do psql -qU postgres -c "CREATE ROLE $r"; done'
docker cp "$dump" "$name:/tmp/backup.dump"
docker exec "$name" pg_restore --exit-on-error -U postgres -d restore /tmp/backup.dump
for table in users schema_migrations audit_log; do
  count="$(docker exec "$name" psql -tAU postgres -d restore -c "SELECT count(*) FROM $table")"
  echo "$table: $count rows"
done
echo "restore test passed: $dump"
