#!/bin/sh
# Creates the secret files docker-compose.yml mounts at /run/secrets. Existing
# files are kept, so it is safe to re-run. Rotate a secret by deleting its
# file, re-running this script, and (for database passwords) running
# db/init/roles.sql again with the new values.
set -eu
dir="$(cd "$(dirname "$0")/.." && pwd)/secrets"
umask 077
mkdir -p "$dir"
chmod 700 "$dir"
for name in db_superuser_password db_migrator_password db_api_password db_worker_password jwt_secret bootstrap_admin_password; do
  file="$dir/$name"
  if [ ! -s "$file" ]; then
    openssl rand -hex 32 > "$file"
    echo "created secrets/$name"
  fi
  # Readable inside the containers, which run as their own users; the
  # directory itself stays private to you on this host.
  chmod 644 "$file"
done
# Single sign-on: left empty until you paste your identity provider's secret.
if [ ! -e "$dir/oidc_client_secret" ]; then
  : > "$dir/oidc_client_secret"
  echo "created secrets/oidc_client_secret (empty; fill it in to use single sign-on)"
fi
chmod 644 "$dir/oidc_client_secret"
echo "Bootstrap admin password: secrets/bootstrap_admin_password (change it after the first sign-in)."
