.PHONY: run build test cover fmt vet swagger check

run:
	go run ./cmd/api

build:
	go build ./...

test:
	go test ./...

cover:
	go test ./internal/service/... -coverprofile=coverage.out
	go tool cover -func=coverage.out

fmt:
	gofmt -w .

vet:
	go vet ./...

swagger:
	go run github.com/swaggo/swag/cmd/swag init -g cmd/api/main.go -o docs --parseDependency --parseInternal

check: fmt vet test build
