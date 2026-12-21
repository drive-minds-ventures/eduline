# Loads .env if present.
ifneq (,$(wildcard .env))
include .env
export
endif

.PHONY: up down run migrate seed seed-training staff migration routes token test test-docker lint fmt build

up:            ## Postgres from the root compose.yaml (for `make run` on the host)
	docker compose -f ../compose.yaml up -d db
down:
	docker compose -f ../compose.yaml down
test-docker:   ## vet + migrate + test against a throwaway Postgres
	docker compose -f ../compose.yaml -p eduline-test --profile test run --rm backend-test
run:           ## API with the inline job worker
	go run ./cmd/eduline serve
migrate:
	go run ./cmd/eduline migrate up
seed:          ## the 3 demo students, the dashboard's staff account + training sample data (password demo1234)
	go run ./cmd/eduline seed-demo
seed-training: ## sample Korean language courses, classes, sessions, attendance & progress
	go run ./cmd/eduline seed-training
staff:         ## make staff email=you@example.com role=admin  (sign up in the app first)
	go run ./cmd/eduline grant-staff $(email) $(role)
migration:     ## make migration name=add_x
	go run github.com/pressly/goose/v3/cmd/goose@latest -dir migrations create $(name) sql
routes:
	go run ./cmd/eduline routes
token:         ## make token id=<uuid> email=<email>
	go run ./cmd/eduline devtoken $(id) $(email)
test:
	go test ./...
lint:          ## go vet + golangci-lint (.golangci.yml); fmt fixes formatting
	go vet ./...
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run ./...
fmt:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 fmt ./...
build:
	CGO_ENABLED=0 go build -o bin/eduline ./cmd/eduline
