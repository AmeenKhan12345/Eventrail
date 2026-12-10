.PHONY: migrate-up migrate-down create-test-db test run-worker web-dev web-build web-test build

# Apply every migration that has not run yet. Requires DATABASE_URL.
migrate-up:
	migrate -path migrations -database "$(DATABASE_URL)" up

# Roll back only the latest migration. Requires DATABASE_URL.
migrate-down:
	migrate -path migrations -database "$(DATABASE_URL)" down 1

# Create the empty webhooks_test database used by store tests. Requires DATABASE_URL.
create-test-db:
	psql "$(DATABASE_URL)" -tc "SELECT 1 FROM pg_database WHERE datname = 'webhooks_test'" | grep -q 1 || psql "$(DATABASE_URL)" -c "CREATE DATABASE webhooks_test"

# Run all tests. Requires TEST_DATABASE_URL.
test:
	@test -n "$(TEST_DATABASE_URL)" || (echo "TEST_DATABASE_URL is required" && exit 1)
	go test -p 1 ./...

# Start the delivery worker. Requires DATABASE_URL and SIGNING_SECRET_KEY.
run-worker:
	go run ./cmd/worker

# Dashboard (web/) — Vite proxies /v1 to VITE_API_TARGET (default http://localhost:8080).
web-dev:
	cd web && npm run dev

web-build:
	cd web && npm run build

web-test:
	cd web && npm test

# Build the Vite UI then the API and worker binaries. The API embeds web/dist.
build: web-build
	mkdir -p bin
	go build -o bin/api ./cmd/api
	go build -o bin/worker ./cmd/worker
