.PHONY: run test lint build

run:
	go run ./cmd/api

test:
	go test ./...

lint:
	go vet ./...

build:
	go build -o bin/hookrelay-api ./cmd/api
