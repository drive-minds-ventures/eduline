#!/usr/bin/env bash
# Deploys production by hand: deploy/prod/deploy.sh [ref] [backend]   (default: origin/main)
# Fetches, checks out the ref, rebuilds what changed and waits until everything is healthy. The API applies new
# migrations on start. A failed build leaves the running containers as they were.
# The ref "previous" is the commit that ran before the current one: deploy/prod/deploy.sh previous backend
# goes back one deploy (README, "Going back"). A deploy that was gone back from doesn't count, so running it
# twice goes back two deploys, never forward to the bad one again.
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
		ref=$(previous_deploy "$(git rev-parse HEAD)")
		[[ -n "$ref" ]] || { echo "no earlier deploy in .git/eduline-deploys: name the commit or tag instead" >&2; exit 1; }
	fi
	target=$(git rev-parse --verify "$ref^{commit}")
	echo "deploying $(git log --oneline -1 "$target")"
	deploy/prod/backup.sh # a dump in the object storage from just before, in case a migration goes wrong (stops here if it fails)
	git checkout --quiet --detach "$target"
	if [[ "$service" == backend ]]; then
		# The API makes contracts through topdf, so the two go together (a version from before it has no such service).
		local -a services=(backend)
		if docker compose config --services | grep -qx topdf; then services+=(topdf); fi
		docker compose build "${services[@]}"
		docker compose up -d --no-deps --no-build --wait --wait-timeout 90 "${services[@]}"
	else
		docker compose up -d --build --remove-orphans --wait --wait-timeout 600
		docker image prune -f >/dev/null
	fi
	echo "$target $(date -Is)" >>.git/eduline-deploys
	echo "deployed $(git rev-parse --short HEAD)"
	if [[ ! -x deploy/prod/smoke.sh ]]; then
		echo "this version is older than the smoke check (deploy/prod/smoke.sh): nothing checked, look at it yourself" >&2
	elif ! deploy/prod/smoke.sh; then
		echo "The new version is running, but the smoke check failed. To go back: deploy/prod/deploy.sh previous${service:+ $service}" >&2
		exit 1
	fi
}

# previous_deploy NOW: the commit that ran before NOW, from the deploy log (one "<commit> <time>" per deploy).
# The log is replayed as a stack. A new commit goes on top; a commit already in it means someone went back to it, so
# the deploys above it come off. A bad deploy that was gone back from is never picked again.
previous_deploy() {
	[[ -f .git/eduline-deploys ]] || return 0
	awk -v now="$1" '
		{ for (i = n; i > 0 && s[i] != $1; i--); if (i > 0) n = i; else s[++n] = $1 }
		END { while (n > 0 && s[n] == now) n--; if (n > 0) print s[n] }
	' .git/eduline-deploys 2>/dev/null
}

main "$@"
