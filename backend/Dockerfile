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

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates wget poppler-utils libheif-examples \
    tesseract-ocr tesseract-ocr-eng tesseract-ocr-mon tesseract-ocr-kor \
    && command -v wget && command -v pdfinfo && command -v pdftoppm && command -v heif-convert \
    && for lang in eng mon kor; do tesseract --list-langs | grep -qx "$lang" || exit 1; done \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /eduline /eduline
COPY --from=web /app/apps/admin/dist /admin-web
ENV ADMIN_WEB_DIR=/admin-web
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/eduline"]
CMD ["serve"]
