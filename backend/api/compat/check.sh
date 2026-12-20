#!/usr/bin/env bash
# Does this branch's API contract still work for app builds that are already on students' phones?
#
#   backend/api/compat/check.sh [base-ref]     (default origin/main; also `npm run api:compat` at the repo root)
#
# Compares backend/api/openapi.yaml with (1) the same file on the base ref and (2) every contract kept in
# backend/api/released/ (one per app build still supported). Only the student app's routes count: /v1 without
# /v1/auth/staff. The dashboard (/admin/v1) is served by the API and always deploys with it.
# A breaking change fails. See "Old app versions" in AGENTS.md for what to do then.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/../../.."
base="${1:-origin/main}"
spec=backend/api/openapi.yaml
dir=backend/api/compat
# OASDIFF="oasdiff" uses an installed binary; the default needs only Go.
read -r -a oasdiff <<<"${OASDIFF:-go run github.com/oasdiff/oasdiff@v1.46.0}"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

compare() { # compare <older contract> <label>
	echo "== $2"
	"${oasdiff[@]}" breaking "$1" "$spec" \
		--match-path '^/v1/' --unmatch-path '^/v1/auth/staff' \
		--severity-levels "$dir/severity.txt" --err-ignore "$dir/approved-breaks.txt" \
		--fail-on ERR --format "${OASDIFF_FORMAT:-text}"
}

failed=0
if git show "$base:$spec" >"$tmp/base.yaml" 2>/dev/null; then
	compare "$tmp/base.yaml" "against $base" || failed=1
else
	echo "no $spec on $base: skipping that comparison" >&2
fi
for released in backend/api/released/*.yaml; do
	[[ -e "$released" ]] || continue
	compare "$released" "against app build $(basename "$released" .yaml)" || failed=1
done

if [[ $failed -ne 0 ]]; then
	cat >&2 <<'MSG'

This change would break an app build that students already have. A new server must keep working with them:
add a new field or route instead of changing or removing one. See "Old app versions" in AGENTS.md.
An intended break needs the approver's yes and a line in backend/api/compat/approved-breaks.txt.
MSG
	exit 1
fi
