# Staff dashboard dev server for `docker compose up admin` (Vite + the Worker in local workerd, on :8082).
# Built from the repo root: the dashboard reads the API types from packages/api. It keeps its own lockfile.
FROM node:24-bookworm-slim

# workerd won't start without the system CA certificates, which the slim image leaves out.
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*

WORKDIR /app/apps/admin
COPY apps/admin/package.json apps/admin/package-lock.json ./
RUN npm ci
COPY packages/api /app/packages/api
COPY apps/admin ./

# Settings come from the environment (compose.yaml), not .dev.vars, which never goes into the image.
ENV CLOUDFLARE_INCLUDE_PROCESS_ENV=true WRANGLER_SEND_METRICS=false
EXPOSE 8082
# Bring the local D1 tables up to date, then start the dev server. Inline rather than a .sh file, which a
# Windows checkout would give CRLF line endings that sh can't run.
CMD ["sh", "-c", "npx wrangler d1 migrations apply edulineteam --local && exec npx vite --host 0.0.0.0 --port 8082 --strictPort"]
