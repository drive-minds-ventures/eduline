#!/bin/sh
# Runs inside the admin container: bring the local D1 tables up to date, then start the dev server.
# Settings come from the container's environment (compose.yaml), not from .dev.vars.
set -e
npx wrangler d1 migrations apply edulineteam --local
exec npx vite --host 0.0.0.0 --port 8082 --strictPort
