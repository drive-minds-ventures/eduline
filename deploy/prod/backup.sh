#!/usr/bin/env bash
# Dumps the production database to ~/backups (custom format: pg_restore reads it) and keeps the last 14 days.
# Run nightly by the eduline-backup timer (setup.sh) and before every deploy. Restore into an empty database:
#   docker compose exec -T db pg_restore -U eduline -d eduline --clean --if-exists < ~/backups/<file>.dump
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")/../.."
dir="${BACKUP_DIR:-$HOME/backups}"
mkdir -p "$dir"
chmod 700 "$dir"
if ! docker compose ps --status running --services 2>/dev/null | grep -qx db; then
	echo "db isn't running: nothing to back up"
	exit 0
fi
file="$dir/eduline-$(date +%Y%m%d-%H%M%S).dump"
docker compose exec -T db pg_dump -U eduline -Fc eduline >"$file.tmp"
mv "$file.tmp" "$file"
find "$dir" -name 'eduline-*.dump' -mtime +14 -delete
echo "backup: $file ($(du -h "$file" | cut -f1))"
