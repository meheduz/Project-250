#!/bin/sh
# Creates CampusFlow's database roles in a Supabase project, using the
# passwords in secrets/ (run scripts/generate-secrets.sh first). Safe to
# re-run: existing roles keep their grants and get the current passwords.
#
#   SUPABASE_DB_URL='postgresql://postgres.<ref>:<db password>@aws-0-<region>.pooler.supabase.com:5432/postgres?sslmode=require' \
#     scripts/supabase-roles.sh
#
# Use the "Session pooler" connection string from the project's Connect
# dialog, as the postgres user. Needs psql (brew install libpq).
set -eu
: "${SUPABASE_DB_URL:?set SUPABASE_DB_URL to the project's session pooler URL as postgres}"
root="$(cd "$(dirname "$0")/.." && pwd)"
for name in db_migrator_password db_api_password db_worker_password; do
  [ -s "$root/secrets/$name" ] || { echo "secrets/$name is missing: run scripts/generate-secrets.sh" >&2; exit 1; }
done
psql "$SUPABASE_DB_URL" -v ON_ERROR_STOP=1 \
  -v migrator_password="$(cat "$root/secrets/db_migrator_password")" \
  -v api_password="$(cat "$root/secrets/db_api_password")" \
  -v worker_password="$(cat "$root/secrets/db_worker_password")" \
  -f "$root/db/supabase/roles.sql"
echo "Roles ready. Connect as campus_migrator.<ref>, campus_api.<ref> and campus_worker.<ref> through the session pooler."
