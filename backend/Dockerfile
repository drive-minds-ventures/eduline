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

FROM golang:1.27-alpine AS source
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend ./

FROM source AS build
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /eduline ./cmd/eduline

FROM source AS ocr-build
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /ocr ./cmd/ocr

FROM debian:bookworm-slim AS ocr
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates poppler-utils libheif-examples \
    tesseract-ocr tesseract-ocr-eng tesseract-ocr-mon tesseract-ocr-kor \
    && command -v pdfinfo && command -v pdftoppm && command -v heif-convert \
    && for lang in eng mon kor; do tesseract --list-langs | grep -qx "$lang" || exit 1; done \
    && rm -rf /var/lib/apt/lists/*
COPY --from=ocr-build /ocr /ocr
ENV GOMAXPROCS=1 GOMEMLIMIT=96MiB
USER 10001:10001
ENTRYPOINT ["/ocr"]

FROM source AS topdf-build
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /topdf ./cmd/topdf

# Word contracts to PDF, for the API (internal/docxpdf). Fonts: Liberation has Times New Roman's and Arial's widths, so
# lines and pages break where they do in Word; Nanum is for the Korean, DejaVu for the bullets.
FROM ubuntu:24.04 AS topdf
RUN apt-get update && apt-get install -y --no-install-recommends libreoffice-writer-nogui \
    fonts-liberation fonts-nanum fonts-dejavu-core \
    && command -v soffice && rm -rf /var/lib/apt/lists/*
COPY --from=topdf-build /topdf /topdf
USER 10001:10001
EXPOSE 8070
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 CMD ["/topdf", "-check"]
ENTRYPOINT ["/topdf"]

# Keep the API as the default target for existing deployments.
FROM alpine:3.23 AS api
RUN apk add --no-cache ca-certificates
COPY --from=build /eduline /eduline
COPY --from=web /app/apps/admin/dist /admin-web
ENV ADMIN_WEB_DIR=/admin-web
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/eduline"]
CMD ["serve"]
