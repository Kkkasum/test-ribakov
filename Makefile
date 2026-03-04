include .env

LOCAL_BIN := $(CURDIR)/bin

MIGRATION_DIR := $(CURDIR)/resources/migrations

.bin-deps: export GOBIN := $(LOCAL_BIN)
.bin-deps:
	$(info Installing binary dependencies...)

	go install github.com/pressly/goose/v3/cmd/goose@latest

.migrate-up: export GOOSE_DRIVER := postgres
.migrate-up: export GOOSE_DBSTRING := postgres://postgres:postgres@localhost:5432/withdrawals?sslmode=disable
.migrate-up:
	$(info Migrating up...)

	goose up -dir $(MIGRATION_DIR)

.migrate-reset: export GOOSE_DRIVER := postgres
.migrate-reset: export GOOSE_DBSTRING := $(DATABASE_URL)
.migrate-reset:
	$(info Migration resetting...)

	goose reset -dir $(MIGRATION_DIR)

.docker-build:
	docker compose build

.docker-up:
	docker compose up -d

.docker-down:
	docker compose down

.PHONY: \
	.bin-deps \
	.migrate-up \
	.migrate-reset \
	.docker-build \
	.docker-up \
	.docker-down