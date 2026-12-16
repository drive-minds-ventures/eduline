#!/usr/bin/env bash
# Dumps the production database into the object storage (S3_*, folder db-backups: backup-store in
# compose.prod.yaml) and keeps the last BACKUP_KEEP_DAYS days there (default 14). Nothing stays on this server: the
# dump waits in a temporary folder only until its upload is checked. Run nightly by the eduline-backup timer
# (setup.sh) and before every deploy, which stops if this fails.
#
# List:     docker compose run --rm backup-store
# Restore:  docker compose run --rm -T backup-store sh -c 'rclone cat "$BACKUP_DEST/<file>.dump"' \
#             | docker compose exec -T db pg_restore -U eduline -d eduline --clean --if-exists
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")/../.."
keep_days="${BACKUP_KEEP_DAYS:-$(sed -n 's/^BACKUP_KEEP_DAYS=//p' .env 2>/dev/null | tail -1)}"
keep_days="${keep_days:-14}"
[[ $keep_days =~ ^[1-9][0-9]*$ ]] || { echo "BACKUP_KEEP_DAYS must be a whole number of days" >&2; exit 1; }

# Not `| grep -q`: under pipefail, grep stopping early can fail the pipe and skip the backup.
if ! grep -qx db <<<"$(docker compose ps --status running --services 2>/dev/null)"; then
	echo "db isn't running: nothing to back up"
	exit 0
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
name="eduline-$(date +%Y%m%d-%H%M%S).dump"

docker compose exec -T db pg_dump -U eduline -Fc eduline >"$tmp/$name"
# Only a dump pg_restore can read back counts as a backup.
docker compose exec -T db pg_restore --list <"$tmp/$name" >/dev/null
size=$(stat -c %s "$tmp/$name")

store() { docker compose run --rm -T --no-deps -v "$tmp:/backup:ro" backup-store sh -c "$1"; }
# check compares the MD5 too where the store gives one, not only the size. copyto never deletes anything.
store "rclone copyto --retries 5 /backup/$name \"\$BACKUP_DEST/$name\" \
	&& rclone check --one-way --include $name /backup \"\$BACKUP_DEST\""
stored=$(store "rclone size --json --include $name \"\$BACKUP_DEST\"" | sed -n 's/.*"bytes":\([0-9]*\).*/\1/p')
[[ $stored == "$size" ]] || { echo "backup: $name in the object storage is ${stored:-0} bytes, not $size" >&2; exit 1; }

# Old dumps: only files named like these, only in the backup folder.
store "rclone delete --min-age ${keep_days}d --include 'eduline-*.dump' \"\$BACKUP_DEST\""
# Dumps that the script's earlier version kept on this server go after the same number of days.
if [[ -d $HOME/backups ]]; then
	find "$HOME/backups" -maxdepth 1 -name 'eduline-*.dump' -mtime "+$keep_days" -delete
fi

echo "backup: $name ($(numfmt --to=iec "$size")) in the object storage"
