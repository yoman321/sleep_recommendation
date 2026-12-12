# Run `make help` for the list.
-include .env
export

COMPOSE := docker compose -f deploy/compose.yaml

.PHONY: help setup db-up db-down db-reset migrate migrate-down run test test-unit test-full test-one smoke up down logs build fmt vet lint

help: ## List targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*## "}{printf "  %-13s %s\n", $$1, $$2}'

setup: ## Make .env from .env.example if missing, and download Go modules
	@[ -f .env ] || { cp .env.example .env && echo "made .env from .env.example"; }
	cd gateway && go mod download

db-up: ## Start Postgres only (docker), on localhost:55432
	$(COMPOSE) up -d --wait postgres

db-down: ## Stop Postgres (data is kept)
	$(COMPOSE) stop postgres

db-reset: ## Delete the local docker database volume and start fresh (asks first)
	@read -p "Delete all local sleep-planner data in the docker volume? [y/N] " a && [ "$$a" = y ]
	$(COMPOSE) down -v

migrate: ## Apply pending migrations
	cd gateway && go run ./cmd/gateway migrate

migrate-down: ## Roll back the latest migration
	cd gateway && go run ./cmd/gateway migrate down

run: ## Run the gateway locally on :8080 (needs DATABASE_URL)
	cd gateway && go run ./cmd/gateway

build: ## Build the gateway binary into gateway/bin
	cd gateway && go build -o bin/gateway ./cmd/gateway

test: ## Unit tests, plus database tests when TEST_DATABASE_URL is set
	cd gateway && go test ./...

test-unit: ## Fast: unit tests only, no database
	cd gateway && TEST_DATABASE_URL= go test -count=1 ./...

test-full: ## Unit and database tests. Fails if TEST_DATABASE_URL is not set
	@[ -n "$(TEST_DATABASE_URL)" ] || { echo "TEST_DATABASE_URL is not set, so database tests would skip. See .env.example."; exit 1; }
	cd gateway && go test -count=1 ./...

test-one: ## One test, verbose, no cache: make test-one RUN=TestCRUD [PKG=./internal/api]
	@[ -n "$(RUN)" ] || { echo "usage: make test-one RUN=TestName [PKG=./internal/api]"; exit 1; }
	cd gateway && go test -count=1 -v -run '$(RUN)' $(or $(PKG),./...)

vet: ## Typecheck: go vet (compiles the tests too)
	cd gateway && go vet ./...

lint: ## Fail if any Go file is not gofmt-formatted
	@cd gateway && out=$$(gofmt -l .); [ -z "$$out" ] || { echo "not gofmt-formatted:"; echo "$$out"; exit 1; }

fmt: ## gofmt
	cd gateway && gofmt -w .

smoke: ## Exercise the running API with curl (needs the gateway on :8080)
	./scripts/smoke.sh

up: ## Build and run Postgres and the gateway in docker
	$(COMPOSE) up --build -d --wait

down: ## Stop the docker stack (data is kept)
	$(COMPOSE) down

logs: ## Follow gateway logs
	$(COMPOSE) logs -f gateway
