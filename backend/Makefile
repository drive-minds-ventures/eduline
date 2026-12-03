# Loads .env if present.
ifneq (,$(wildcard .env))
include .env
export
endif

.PHONY: up down run migrate migration routes token test lint build

up:            ## Postgres + MinIO
	docker compose up -d db minio
down:
	docker compose down
run:           ## API with the inline job worker
	go run ./cmd/eduline serve
migrate:
	go run ./cmd/eduline migrate up
migration:     ## make migration name=add_x
	go run github.com/pressly/goose/v3/cmd/goose@latest -dir migrations create $(name) sql
routes:
	go run ./cmd/eduline routes
token:         ## make token id=<uuid> email=<email>
	go run ./cmd/eduline devtoken $(id) $(email)
test:
	go test ./...
lint:
	go vet ./...
build:
	CGO_ENABLED=0 go build -o bin/eduline ./cmd/eduline
