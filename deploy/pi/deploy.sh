#!/usr/bin/env bash
# Deploys origin/$DEPLOY_BRANCH (default main) on the Pi when it has moved: resets this checkout to it and
# rebuilds the stack (compose.pi.yaml). Run by the eduline-deploy systemd timer every 2 minutes;
# by hand: deploy/pi/deploy.sh [--force]. Logs: journalctl -u eduline-deploy -f
#
# This checkout is the Pi's alone: `git reset --hard` throws away local changes. Develop somewhere else.
set -euo pipefail

# Everything is inside main(), so bash has read the whole script before `git reset` can rewrite it.
main() {
	cd "$(dirname "$(readlink -f "$0")")/../.."
	local branch="${DEPLOY_BRANCH:-main}" state=.git/eduline-deployed
	git fetch --quiet origin "$branch"
	local target deployed
	target=$(git rev-parse "origin/$branch")
	deployed=$(cat "$state" 2>/dev/null || true)
	if [[ "$target" == "$deployed" && "${1:-}" != "--force" ]]; then
		return 0
	fi

	echo "deploying $(git log --oneline -1 "$target")"
	git reset --hard --quiet "$target"
	# A failed build leaves the running containers as they were, and the next run tries again.
	docker compose up -d --build --remove-orphans --wait --wait-timeout 300
	echo "$target" >"$state"
	docker image prune -f >/dev/null
	echo "deployed $(git rev-parse --short HEAD)"
}

main "$@"
