# Staff dashboard dev server for `docker compose up admin`: Vite with hot reload on :8082, passing the API's
# paths (/admin/v1, /v1) to the backend service. The API itself also serves the built dashboard at
# http://localhost:8080/admin; this is for working on the screens.
# Built from the repo root: the dashboard reads the API types from packages/api. It keeps its own lockfile.
FROM node:24-bookworm-slim
WORKDIR /app/apps/admin
COPY apps/admin/package.json apps/admin/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY packages/api /app/packages/api
COPY apps/admin ./
EXPOSE 8082
CMD ["npx", "vite", "--host", "0.0.0.0", "--port", "8082", "--strictPort"]
