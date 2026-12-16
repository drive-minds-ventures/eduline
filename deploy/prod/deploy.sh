#!/usr/bin/env bash
# Deploys production by hand: deploy/prod/deploy.sh [ref]   (default: origin/main)
# Fetches, checks out the ref, rebuilds what changed and waits until everything is healthy. The API applies new
# migrations on start. A failed build leaves the running containers as they were.
set -euo pipefail

main() {
	cd "$(dirname "$(readlink -f "$0")")/../.."
	[[ -f .env ]] || { echo "no .env here: copy deploy/prod/env.example to .env and fill it in" >&2; exit 1; }
	local ref="${1:-origin/main}"
	git fetch --quiet --tags origin
	local target
	target=$(git rev-parse --verify "$ref^{commit}")
	echo "deploying $(git log --oneline -1 "$target")"
	deploy/prod/backup.sh # a dump in the object storage from just before, in case a migration goes wrong (stops here if it fails)
	git checkout --quiet --detach "$target"
	docker compose up -d --build --remove-orphans --wait --wait-timeout 600
	docker image prune -f >/dev/null
	echo "$target $(date -Is)" >>.git/eduline-deploys
	echo "deployed $(git rev-parse --short HEAD)"
}

main "$@"
