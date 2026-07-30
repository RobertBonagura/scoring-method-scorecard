DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/scorecard?sslmode=disable
GOOSE_DIR := db/migrations

.PHONY: db-up db-down db-psql migrate migrate-down sqlc run build test tidy \
	client-install client-dev client-build

## db-up: start Postgres and wait until it accepts connections
db-up:
	docker compose up -d --wait postgres

## db-down: stop Postgres (keeps the volume)
db-down:
	docker compose down

## db-psql: open a psql shell inside the container
db-psql:
	docker compose exec postgres psql -U postgres -d scorecard

## migrate: apply all pending migrations
migrate:
	GOOSE_DRIVER=postgres GOOSE_DBSTRING="$(DATABASE_URL)" go tool goose -dir $(GOOSE_DIR) up

## migrate-down: roll back the most recent migration
migrate-down:
	GOOSE_DRIVER=postgres GOOSE_DBSTRING="$(DATABASE_URL)" go tool goose -dir $(GOOSE_DIR) down

## sqlc: regenerate internal/store from db/queries + db/migrations
sqlc:
	go tool sqlc generate

## run: start the API server
run:
	DATABASE_URL="$(DATABASE_URL)" go run ./cmd/api

## build: compile the API server to ./bin/api
build:
	go build -o bin/api ./cmd/api

## test: run all tests
test:
	go test ./...

## tidy: tidy module dependencies
tidy:
	go mod tidy

## client-install: install the debug web client's npm dependencies
client-install:
	cd client && npm install

## client-dev: run the debug web client on :5173 (proxies the API on :8080)
client-dev:
	cd client && npm run dev

## client-build: typecheck and build the debug web client to client/dist
client-build:
	cd client && npm run build
