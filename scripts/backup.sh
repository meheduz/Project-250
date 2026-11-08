#!/bin/sh
# Takes a compressed pg_dump every BACKUP_INTERVAL seconds into /backups and
# deletes dumps older than BACKUP_RETENTION_DAYS. Runs in the "backup" Compose
# service. Copy /backups off this host (object storage, another server):
# a backup on the same disk does not survive losing the disk.
set -eu
: "${PGHOST:=postgres}" "${PGDATABASE:?}" "${PGUSER:?}"
: "${BACKUP_INTERVAL:=86400}" "${BACKUP_RETENTION_DAYS:=14}"
PGPASSWORD="$(cat "${PGPASSWORD_FILE:?}")"
export PGHOST PGDATABASE PGUSER PGPASSWORD

while true; do
  stamp="$(date -u +%Y%m%dT%H%M%SZ)"
  target="/backups/campusflow-$stamp.dump"
  if pg_dump --format=custom --compress=9 --file="$target.partial"; then
    mv "$target.partial" "$target"
    # Proves the archive is readable, not just that a file was written.
    pg_restore --list "$target" >/dev/null
    echo "backup ok: $target ($(du -h "$target" | cut -f1))"
  else
    rm -f "$target.partial"
    echo "backup FAILED at $stamp" >&2
  fi
  find /backups -name 'campusflow-*.dump' -mtime +"$BACKUP_RETENTION_DAYS" -delete
  sleep "$BACKUP_INTERVAL"
done
