.PHONY: run test lint build infra-up infra-down infra-logs migrate-up migrate-status migrate-down

run:
	go run ./cmd/api

test:
	go test ./...

lint:
	go vet ./...

build:
	go build -o bin/hookrelay-api ./cmd/api
	go build -o bin/hookrelay-migrate ./cmd/migrate

infra-up:
	docker compose up -d

infra-down:
	docker compose down

infra-logs:
	docker compose logs -f

migrate-up:
	go run ./cmd/migrate up

migrate-status:
	go run ./cmd/migrate status

migrate-down:
	go run ./cmd/migrate down
