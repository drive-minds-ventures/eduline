#!/usr/bin/env bash
# Checks a running API the way an old app build uses it: deploy/prod/smoke.sh [url]
#
#   deploy/prod/smoke.sh                          # https://$API_DOMAIN from .env
#   deploy/prod/smoke.sh http://localhost:8080
#
# It sends the app's version headers as the oldest build still supported (SMOKE_APP_VERSION; default
# APP_MIN_VERSION_IOS, else the oldest contract in backend/api/released/, else 1.2.5), so a server that stopped
# serving that build fails here and not on a student's phone. With SMOKE_EMAIL and
# SMOKE_PASSWORD in .env (a test student, e.g. one from `eduline seed-test-students`) it also signs in and reads
# the profile, the journey and the document box, then signs out. It changes nothing but that sign-in.
# deploy.sh runs it after every deploy. Exit 0 = all checks passed.
set -uo pipefail

cd "$(dirname "$(readlink -f "$0")")/../.."

# Only the settings this script reads, so nothing else in .env reaches the environment.
setting() {
	local v="${!1:-}"
	if [[ -z "$v" && -f .env ]]; then
		v=$(grep -E "^$1=" .env | tail -1 | cut -d= -f2-)
		# A quoted value is taken whole (it may hold " #"); only an unquoted one can have a comment after it.
		if [[ "$v" =~ ^\"([^\"]*)\" || "$v" =~ ^\'([^\']*)\' ]]; then
			v="${BASH_REMATCH[1]}"
		else
			v=$(printf '%s' "$v" | sed -E 's/[[:space:]]+#.*$//; s/[[:space:]]+$//')
		fi
	fi
	printf '%s' "$v"
}

url="${1:-}"
if [[ -z "$url" ]]; then
	domain=$(setting API_DOMAIN)
	[[ -n "$domain" ]] || { echo "usage: $0 <url>   (or set API_DOMAIN in .env)" >&2; exit 2; }
	url="https://$domain"
fi
url="${url%/}"

# The oldest build the server should still serve: the minimum if one is set, else the oldest released contract.
version=$(setting SMOKE_APP_VERSION)
[[ -n "$version" ]] || version=$(setting APP_MIN_VERSION_IOS)
if [[ -z "$version" ]]; then
	version=$(ls backend/api/released/*.yaml 2>/dev/null | sed -E 's|.*/(.*)\.yaml$|\1|' | sort -V | head -1)
fi
version="${version:-1.2.5}"
email=$(setting SMOKE_EMAIL)
password=$(setting SMOKE_PASSWORD)

failed=0
body=$(mktemp)
trap 'rm -f "$body"' EXIT

# call METHOD PATH [TOKEN] [JSON]: the status goes to $status and the answer to the file $body.
call() {
	local args=(-sS -o "$body" -w '%{http_code}' --max-time 20 -X "$1" "$url$2"
		-H "X-App-Version: $version" -H 'X-App-Platform: ios')
	: >"$body" # never show the answer of the request before
	[[ -n "${3:-}" ]] && args+=(-H "Authorization: Bearer $3")
	[[ -n "${4:-}" ]] && args+=(-H 'Content-Type: application/json' --data "$4")
	status=$(curl "${args[@]}" 2>/dev/null) || status=000
}

# check NAME WANT-STATUS [TEXT-IN-ANSWER]: what the answer must be. Tokens are never printed.
check() {
	if [[ "$status" != "$2" ]]; then
		echo "FAIL  $1: status $status, want $2  $(tr -d '\n' <"$body" | sed -E 's/"(access|refresh)Token":"[^"]*"/"\1Token":"…"/g' | head -c 200)"
		failed=1
	elif [[ -n "${3:-}" ]] && ! grep -q -- "$3" "$body"; then
		echo "FAIL  $1: the answer has no $3"
		failed=1
	else
		echo "ok    $1"
	fi
}

# field NAME: a string field of the JSON answer.
field() { sed -nE 's/.*"'"$1"'":"([^"]*)".*/\1/p' "$body" | head -1; }

echo "smoke check of $url as app build $version"

call GET /readyz
check "the server is up (/readyz)" 200 '"ok":true'

call GET /v1/app/version
check "build $version is still served (/v1/app/version)" 200 '"updateRequired":false'

call GET /v1/groups
check "sign-up's group list" 200

if [[ -z "$email" || -z "$password" ]]; then
	echo "skip  sign-in, journey and document box: set SMOKE_EMAIL and SMOKE_PASSWORD in .env (a test student)"
else
	esc() { printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'; }
	call POST /v1/auth/login "" "{\"email\":\"$(esc "$email")\",\"password\":\"$(esc "$password")\"}"
	check "sign in" 200 '"accessToken"'
	access=$(field accessToken)
	refresh=$(field refreshToken)
	if [[ -n "$access" ]]; then
		call GET /v1/me "$access"
		check "profile" 200 '"hasProfile"'
		call GET /v1/application-status "$access"
		check "journey" 200 '"linked"'
		call GET /v1/documents "$access"
		check "document box" 200 '"groups"'
		call POST /v1/auth/refresh "" "{\"refreshToken\":\"$refresh\"}"
		check "token refresh" 200 '"accessToken"'
		# If the refresh failed, sign out with the token from the sign-in, so the session doesn't stay open.
		renewed=$(field refreshToken)
		refresh="${renewed:-$refresh}"
		call POST /v1/auth/logout "" "{\"refreshToken\":\"$refresh\"}"
		check "sign out" 204
	fi
fi

if [[ $failed -ne 0 ]]; then
	echo "smoke check FAILED"
	exit 1
fi
echo "smoke check passed"
