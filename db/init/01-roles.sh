#!/bin/sh
# Runs once, when the postgres container initialises an empty data volume.
# Passwords come from Docker secrets, never from the environment.
set -eu
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  -v db="$POSTGRES_DB" \
  -v migrator_password="$(cat /run/secrets/db_migrator_password)" \
  -v api_password="$(cat /run/secrets/db_api_password)" \
  -v worker_password="$(cat /run/secrets/db_worker_password)" \
  -f /docker-entrypoint-initdb.d/roles.sql.in
