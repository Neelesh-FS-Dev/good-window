# Shared test database for integration tests. Packages run serially (-p 1) because they reset the schema.
TEST_DB ?= postgres://goodwind:goodwind@127.0.0.1:25432/goodwind_test?sslmode=disable

.PHONY: test vet build up down

test:
	cd api && TEST_DATABASE_URL="$(TEST_DB)" go test -race -count=1 -p 1 ./...

vet:
	cd api && go vet ./...

build:
	cd api && go build -o ../bin/api ./cmd/api && go build -o ../bin/worker ./cmd/worker

up:
	docker compose up --build

down:
	docker compose down -v
