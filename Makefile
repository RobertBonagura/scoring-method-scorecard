DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/scorecard?sslmode=disable
GOOSE_DIR := db/migrations

# Where the Flutter client looks for the API. Override for an Android emulator,
# which cannot see the host's localhost: API_BASE_URL=http://10.0.2.2:8080
API_BASE_URL ?= http://localhost:8080

# Pinned so the browser origin is predictable: it has to match whatever
# CORS_ALLOWED_ORIGINS the server was started with, and Flutter would otherwise
# pick a random port every run.
CLIENT_PORT ?= 5100

.PHONY: db-up db-down db-psql migrate migrate-down sqlc run build test tidy \
	client-get client-run client-build client-analyze client-test \
	debug-client-install debug-client-dev debug-client-build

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

## client-get: install the Flutter client's pub dependencies
client-get:
	cd client && flutter pub get

## client-run: run the Flutter client in Chrome against the API on :8080
client-run:
	cd client && flutter run -d chrome --web-port=$(CLIENT_PORT) \
		--dart-define=API_BASE_URL=$(API_BASE_URL)

## client-build: compile the Flutter client for the web to client/build/web
client-build:
	cd client && flutter build web --dart-define=API_BASE_URL=$(API_BASE_URL)

## client-analyze: static analysis for the Flutter client
client-analyze:
	cd client && flutter analyze

## client-test: run the Flutter client's tests
client-test:
	cd client && flutter test

## debug-client-install: install the debug web client's npm dependencies
debug-client-install:
	cd debug-client && npm install

## debug-client-dev: run the debug web client on :5173 (proxies the API on :8080)
debug-client-dev:
	cd debug-client && npm run dev

## debug-client-build: typecheck and build the debug web client to debug-client/dist
debug-client-build:
	cd debug-client && npm run build
