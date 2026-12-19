TEST_DATABASE_URL ?= postgres://peopleos:peopleos_dev@localhost:5432/peopleos_test?sslmode=disable
TEST_ISOLATION_DATABASE_URL ?= postgres://peopleos:peopleos_dev@localhost:5432/peopleos_iso_test?sslmode=disable
export TEST_DATABASE_URL TEST_ISOLATION_DATABASE_URL

.PHONY: build test-unit test-integration test-isolation db-up db-down migrate-up check lint vuln secrets demo demo-container demo-down perf

build:
	go build ./...

test-unit:
	go test ./internal/... ./cmd/... -count=1

test-integration:
	go test ./tests/integration/... -count=1

test-isolation:
	go test ./tests/isolation/... -count=1

db-up:
	docker compose up -d db

db-down:
	docker compose down

migrate-up:
	DATABASE_URL="$${ADMIN_DATABASE_URL:-$${DATABASE_URL}}" go run ./cmd/migrate up

lint:
	golangci-lint run ./...

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...

secrets:
	./scripts/check-secrets.sh

check: build test-unit test-integration test-isolation lint vuln secrets

demo:
	docker compose up --build

demo-local:
	./scripts/demo.sh

demo-container:
	./scripts/demo-container.sh

demo-down:
	docker compose down

perf:
	go run ./perf/smoke.go -url http://localhost:8080 -rate 50 -duration 60s -out /tmp/peopleos-perf.json
