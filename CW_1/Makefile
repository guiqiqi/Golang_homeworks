DATABASE_URL ?= postgres://order_service:order_service@localhost:5432/order_service?sslmode=disable
TEST_DATABASE_URL ?= postgres://order_service:order_service@localhost:5432/order_service_test?sslmode=disable
GO ?= go
SWAG_COMMAND = $(GO) tool swag
MIGRATE_COMMAND = $(GO) run -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@v4.18.3 -path migrations -database "$(DATABASE_URL)"
MIGRATE_TEST_COMMAND = $(GO) run -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@v4.18.3 -path migrations -database "$(TEST_DATABASE_URL)"

.PHONY: run build test test-integration test-integration-race test-all cover fmt vet swagger check migrate-up migrate-down migrate-test-up migrate-test-down migrate-version db-up db-down compose-up

run:
	$(GO) run ./cmd/api

build:
	$(GO) build ./...

test:
	$(GO) test ./...

test-integration:
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" $(GO) test -tags=integration ./internal/repository/postgres -count=1 -v

test-integration-race:
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" $(GO) test -race -tags=integration ./internal/repository/postgres -count=1 -v

test-all: test test-integration

cover:
	$(GO) test ./... -coverprofile=coverage.out
	$(GO) tool cover -func=coverage.out

fmt:
	gofmt -w .

vet:
	$(GO) vet ./...

swagger:
	$(SWAG_COMMAND) init -g cmd/api/main.go -o docs --parseDependency --parseInternal

check: fmt vet test build

migrate-up:
	$(MIGRATE_COMMAND) up

migrate-down:
	$(MIGRATE_COMMAND) down 1

migrate-test-up:
	$(MIGRATE_TEST_COMMAND) up

migrate-test-down:
	$(MIGRATE_TEST_COMMAND) down 1

migrate-version:
	$(MIGRATE_COMMAND) version

db-up:
	docker compose up -d postgres

db-down:
	docker compose down

compose-up:
	docker compose up -d --build
