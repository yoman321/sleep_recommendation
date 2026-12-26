# Run `make help` for the list.
-include .env
export

COMPOSE := docker compose -f deploy/compose.yaml

.PHONY: help setup web-setup web-dev mobile-setup mobile-dev worker-setup worker-run worker-once db-up db-down db-reset migrate migrate-down admin demo-snapshot run test test-unit test-full test-one smoke up down logs build fmt vet lint

help: ## List targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*## "}{printf "  %-13s %s\n", $$1, $$2}'

setup: ## Make .env from .env.example if missing, download Go modules, make the worker venv
	@[ -f .env ] || { cp .env.example .env && echo "made .env from .env.example"; }
	cd gateway && go mod download
	$(MAKE) worker-setup
	$(MAKE) web-setup
	$(MAKE) mobile-setup

# The web app (plans/web-app.md): its logic tests run under Node's own runner.
WEB_TEST := cd web && node --test 'tests/*.test.ts'

web-setup: ## Install the web app's packages from web/package-lock.json
	cd web && npm ci --no-fund --no-audit

web-dev: ## Run the web app on http://localhost:5173 (VITE_API_URL picks the gateway; default http://127.0.0.1:8080)
	cd web && node_modules/.bin/vite

# The phone app (plans/mobile-app.md): Expo, Node 26+. Its logic tests run
# under Node's own runner, like web's; it imports web/src/lib, never copies it.
MOBILE_TEST := cd mobile && node --test 'tests/*.test.ts'

mobile-setup: ## Install the phone app's packages from mobile/package-lock.json
	cd mobile && npm ci --no-fund --no-audit

mobile-dev: ## Run Metro for the phone app on 127.0.0.1:8091 (EXPO_PUBLIC_API_URL picks the gateway; default http://127.0.0.1:8090)
	cd mobile && node_modules/.bin/expo start --localhost --port 8091

# The Python worker (plans/oura-nights.md). Its own venv; wheels only, never a build from source.
PY := worker/.venv/bin/python

worker-setup: ## Make worker/.venv and install worker/requirements.txt
	[ -x $(PY) ] || python3 -m venv worker/.venv
	$(PY) -m pip install -q --only-binary=:all: -r worker/requirements.txt

worker-run: ## Run the worker loop (needs DATABASE_URL); Ctrl-C stops it
	cd worker && .venv/bin/python -m sleepworker run

worker-once: ## Run one worker pass, then exit
	cd worker && .venv/bin/python -m sleepworker once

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

# Reads DATABASE_URL once, read only, and writes demo/snapshot.jsonl (git ignores /demo/).
# FROM=<user id> picks the person when there are several; FORCE=1 replaces a snapshot.
demo-snapshot: ## Write the demo's fixed snapshot of one person's data (once): make demo-snapshot [FROM=<id>] [FORCE=1]
	cd gateway && go run ./cmd/gateway demo snapshot $(if $(FROM),--from-user $(FROM)) $(if $(FORCE),--force)

run: ## Run the gateway locally on 127.0.0.1:8080 (needs DATABASE_URL)
	cd gateway && go run ./cmd/gateway

admin: ## Run a gateway user, token or invite command: make admin ARGS='token create --user <id>'
	cd gateway && go run ./cmd/gateway $(ARGS)

build: ## Build the gateway binary into gateway/bin, and the web app into web/dist
	cd gateway && go build -o bin/gateway ./cmd/gateway
	cd web && node_modules/.bin/vite build --logLevel warn

test: ## Unit tests, plus database tests when TEST_DATABASE_URL is set
	cd gateway && go test ./...

test-unit: ## Fast: unit tests only, no database
	cd gateway && TEST_DATABASE_URL= go test -count=1 ./...
	cd worker && TEST_DATABASE_URL= .venv/bin/python -m pytest -q
	$(WEB_TEST)
	$(MOBILE_TEST)

test-full: ## Unit and database tests. Fails if TEST_DATABASE_URL is not set
	@[ -n "$(TEST_DATABASE_URL)" ] || { echo "TEST_DATABASE_URL is not set, so database tests would skip. See .env.example."; exit 1; }
	cd gateway && go test -count=1 ./...
	cd gateway && DATABASE_URL="$(TEST_DATABASE_URL)" go run ./cmd/gateway migrate
	cd worker && DATABASE_URL="$(TEST_DATABASE_URL)" .venv/bin/python -m pytest -q
	$(WEB_TEST)
	$(MOBILE_TEST)

test-one: ## One test, verbose, no cache: make test-one RUN=TestCRUD [PKG=./internal/api]
	@[ -n "$(RUN)" ] || { echo "usage: make test-one RUN=TestName [PKG=./internal/api]"; exit 1; }
	cd gateway && go test -count=1 -v -run '$(RUN)' $(or $(PKG),./...)

vet: ## Typecheck: go vet (compiles the tests too); byte-compile the worker; tsc over the web app and the phone app
	cd gateway && go vet ./...
	$(PY) -m compileall -q worker/sleepworker worker/tests
	cd web && node_modules/.bin/tsc --noEmit -p .
	cd mobile && node_modules/.bin/tsc --noEmit -p .

lint: ## Fail if any Go file is not gofmt-formatted, or the web or phone app has a banned call or outside URL
	@cd gateway && out=$$(gofmt -l .); [ -z "$$out" ] || { echo "not gofmt-formatted:"; echo "$$out"; exit 1; }
	@node web/scripts/lint.ts
	@node mobile/scripts/lint.ts

fmt: ## gofmt
	cd gateway && gofmt -w .

smoke: ## Exercise the running API with curl (needs the gateway on 127.0.0.1:8080, same DATABASE_URL)
	./scripts/smoke.sh

up: ## Build and run Postgres and the gateway in docker
	$(COMPOSE) up --build -d --wait

down: ## Stop the docker stack (data is kept)
	$(COMPOSE) down

logs: ## Follow gateway logs
	$(COMPOSE) logs -f gateway
