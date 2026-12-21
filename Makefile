.PHONY: run test lint build infra-up infra-down infra-logs

run:
	go run ./cmd/api

test:
	go test ./...

lint:
	go vet ./...

build:
	go build -o bin/hookrelay-api ./cmd/api

infra-up:
	docker compose up -d

infra-down:
	docker compose down

infra-logs:
	docker compose logs -f
