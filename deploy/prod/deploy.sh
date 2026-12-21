#!/usr/bin/env bash
# Deploys production by hand: deploy/prod/deploy.sh [ref] [backend]   (default: origin/main)
# Fetches, checks out the ref, rebuilds what changed and waits until everything is healthy. The API applies new
# migrations on start. A failed build leaves the running containers as they were.
# The ref "previous" is the commit that ran before the current one: deploy/prod/deploy.sh previous backend
# goes back one deploy (README, "Going back").
# Afterwards it runs deploy/prod/smoke.sh; if that fails the new version stays up, and you decide.
set -euo pipefail

main() {
	cd "$(dirname "$(readlink -f "$0")")/../.."
	[[ -f .env ]] || { echo "no .env here: copy deploy/prod/env.example to .env and fill it in" >&2; exit 1; }
	local ref="${1:-origin/main}"
	local service="${2:-}"
	[[ -z "$service" || "$service" == backend ]] || { echo "usage: $0 [ref] [backend]" >&2; exit 2; }
	git fetch --quiet --tags origin
	local target
	if [[ "$ref" == previous ]]; then
		# The newest line of the deploy log that isn't the commit running now.
		ref=$(awk -v now="$(git rev-parse HEAD)" '$1 != now { last = $1 } END { print last }' .git/eduline-deploys 2>/dev/null)
		[[ -n "$ref" ]] || { echo "no earlier deploy in .git/eduline-deploys: name the commit or tag instead" >&2; exit 1; }
	fi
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
	if ! deploy/prod/smoke.sh; then
		echo "The new version is running, but the smoke check failed. To go back: deploy/prod/deploy.sh previous${service:+ $service}" >&2
		exit 1
	fi
}

main "$@"
