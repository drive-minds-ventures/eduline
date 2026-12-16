#!/usr/bin/env bash
# Deploys production by hand: deploy/prod/deploy.sh [ref] [backend]   (default: origin/main)
# Fetches, checks out the ref, rebuilds what changed and waits until everything is healthy. The API applies new
# migrations on start. A failed build leaves the running containers as they were.
set -euo pipefail

main() {
	cd "$(dirname "$(readlink -f "$0")")/../.."
	[[ -f .env ]] || { echo "no .env here: copy deploy/prod/env.example to .env and fill it in" >&2; exit 1; }
	local ref="${1:-origin/main}"
	local service="${2:-}"
	[[ -z "$service" || "$service" == backend ]] || { echo "usage: $0 [ref] [backend]" >&2; exit 2; }
	git fetch --quiet --tags origin
	local target
	target=$(git rev-parse --verify "$ref^{commit}")
	echo "deploying $(git log --oneline -1 "$target")"
	deploy/prod/backup.sh # a dump in the object storage from just before, in case a migration goes wrong (stops here if it fails)
	git checkout --quiet --detach "$target"
	if [[ "$service" == backend ]]; then
		docker compose build backend
		docker compose up -d --no-deps --no-build --wait --wait-timeout 90 backend
	else
		docker compose up -d --build --remove-orphans --wait --wait-timeout 600
		docker image prune -f >/dev/null
	fi
	echo "$target $(date -Is)" >>.git/eduline-deploys
	echo "deployed $(git rev-parse --short HEAD)"
}

main "$@"
