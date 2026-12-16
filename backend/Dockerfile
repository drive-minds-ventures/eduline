# The Go API, with the staff dashboard's web app (apps/admin) built in and served at /admin.
# Built from the repo root: `docker build -f backend/Dockerfile .` (compose.yaml does this).

# The dashboard, built for the Go API (apps/admin `npm run build`). It keeps its own lockfile and reads
# the API types from packages/api.
FROM node:24-bookworm-slim AS web
WORKDIR /app/apps/admin
COPY apps/admin/package.json apps/admin/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY packages/api /app/packages/api
COPY apps/admin ./
ARG VITE_SENTRY_DSN
RUN npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /eduline ./cmd/eduline

FROM alpine:3.23
RUN apk add --no-cache ca-certificates
COPY --from=build /eduline /eduline
COPY --from=web /app/apps/admin/dist /admin-web
ENV ADMIN_WEB_DIR=/admin-web
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/eduline"]
CMD ["serve"]
