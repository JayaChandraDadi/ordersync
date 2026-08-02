TEST_DATABASE_URL ?= postgres://ordersync:ordersync@localhost:5433/ordersync_test?sslmode=disable

.PHONY: test-db-reset test-integration test-all test-concurrency test-race

test-db-reset:
	docker compose up -d db
	@echo "Waiting for PostgreSQL..."
	@until docker compose exec -T db pg_isready -U ordersync -d ordersync >/dev/null 2>&1; do sleep 1; done
	docker compose exec -T db dropdb -U ordersync --if-exists ordersync_test
	docker compose exec -T db createdb -U ordersync ordersync_test
	docker compose exec -T db psql -v ON_ERROR_STOP=1 -U ordersync -d ordersync_test < migrations/001_init.up.sql

test-integration: test-db-reset
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -tags=integration -count=1 -v ./tests/integration

test-all:
	go test ./...
	$(MAKE) test-integration
test-concurrency: test-db-reset
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -tags=integration -race -count=1 -timeout=60s -v -run "Concurrent" ./tests/integration

test-race:
	go test -race ./...