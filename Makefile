SHELL := /bin/bash
WEB := frontend/apps/web
MOBILE := frontend/apps/mobile
TOOLS := $(CURDIR)/bin
SQLC_VERSION := v1.32.0
export PATH := $(TOOLS):$(PATH)

# Superuser login that may create databases. Each integration test gets its own.
TEST_DATABASE_URL ?= postgres://postgres:local-superuser@localhost:5432/postgres?sslmode=disable
TEST_REDIS_URL ?= redis://localhost:6379/9

LOAD_ENV := set -a; source .env; set +a;

.DEFAULT_GOAL := help
.PHONY: help setup services services-scanner dev test test-integration test-e2e smoke lint format migrate-up migrate-down seed generate openapi check-generated images app test-dedicated test-monitoring test-recovery test-load test-rollback build

help: ## Show this list
	@grep -hE '^[a-z0-9-]+:.*##' $(MAKEFILE_LIST) | sed -E 's/:.*## /\t/' | expand -t 20

setup: ## Create .env, install tools and dependencies
	@test -f .env || { sed "s|^ENCRYPTION_KEY=$$|ENCRYPTION_KEY=$$(openssl rand -base64 32)|" .env.example > .env; echo "created .env"; }
	GOBIN=$(TOOLS) go install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)
	cd backend && go mod download
	cd $(WEB) && pnpm install --frozen-lockfile
	cd $(MOBILE) && pnpm install --frozen-lockfile

services: ## Start PostgreSQL, Redis, file storage and the test mailbox
	docker compose up -d --wait postgres redis storage mail

services-scanner: ## Start the virus scanner too, and test the connection to it
	docker compose --profile scanner up -d --wait scanner
	cd backend && TEST_CLAMAV_ADDR=localhost:3310 go test -count=1 -run RealClamAV ./internal/document

dev: services migrate-up ## Run api, worker and web with your local code
	@$(LOAD_ENV) trap 'kill 0' EXIT; \
	(cd backend && go run ./cmd/api) & \
	(cd backend && OPS_ADDR=:9091 go run ./cmd/worker) & \
	(cd $(WEB) && pnpm dev) & \
	wait

test: ## Run unit tests
	cd backend && go test $$(go list ./... | grep -v /tests)
	cd $(WEB) && pnpm test
	cd $(MOBILE) && pnpm test

test-integration: ## Run tests against PostgreSQL, Redis and file storage
	cd backend && CI=1 TEST_DATABASE_URL='$(TEST_DATABASE_URL)' TEST_REDIS_URL='$(TEST_REDIS_URL)' go test -race -count=1 ./tests/

test-e2e: ## Run browser tests on a throwaway database (after `make build services`)
	cd $(WEB) && pnpm test:e2e

smoke: ## Check the containers of `docker compose --profile app`
	bash infrastructure/docker/smoke.sh

lint: ## Check style and types
	cd backend && golangci-lint run ./...
	cd $(WEB) && pnpm lint && pnpm typecheck
	cd $(MOBILE) && pnpm lint && pnpm typecheck

format: ## Rewrite files in the standard style
	cd backend && golangci-lint fmt
	cd $(WEB) && pnpm format
	cd $(MOBILE) && pnpm format

migrate-up: ## Apply pending migrations
	@$(LOAD_ENV) cd backend && go run ./cmd/migrate up

migrate-down: ## Reverse the newest migration
	@$(LOAD_ENV) cd backend && go run ./cmd/migrate down

seed: ## Add invented development data
	@$(LOAD_ENV) cd backend && go run ./cmd/migrate seed

generate: openapi ## Regenerate database code and API types
	cd backend && sqlc generate

openapi: ## Regenerate the web client's types and API.md from backend/api/openapi.yaml
	cd $(WEB) && pnpm generate:api
	cd backend && go run ./tools/apidoc

check-generated: generate ## Fail if generated files are out of date
	git diff --exit-code -- API.md backend/internal/dbgen $(WEB)/lib/api/schema.d.ts

RELEASE ?= development
images: ## Build the images of a release: make images RELEASE=0.11.0
	docker build -q --build-arg RELEASE=$(RELEASE) -t communityos-backend:$(RELEASE) -f infrastructure/docker/backend.Dockerfile backend
	docker build -q -t communityos-web:$(RELEASE) -f infrastructure/docker/web.Dockerfile $(WEB)

app: ## Build a signed Android app: make app APP=resident (settings: docs/operations/apps.md)
	bash $(MOBILE)/build.sh $(APP)

test-dedicated: ## Set up, upgrade, back up and restore a separate installation on this machine
	bash infrastructure/dedicated/test.sh

test-trial: ## Set up the trial for the first users on this machine: docs/runbooks/trial.md
	bash infrastructure/trial/test.sh

test-recovery: ## Lose a database on purpose and put it back twice (after `make build services`)
	bash infrastructure/recovery/drill.sh

test-rollback: ## Run the previous release on this schema: make test-rollback PREVIOUS=<commit>
	bash infrastructure/recovery/rollback.sh $(PREVIOUS)

test-load: ## Fill a database with 200 societies and use it like 1,000 people (after `make build services`)
	bash backend/tools/loadtest/test.sh fill
	bash backend/tools/loadtest/test.sh run

test-monitoring: ## Try the monitoring on the containers of `docker compose --profile app`
	bash infrastructure/monitoring/test.sh

build: ## Build every binary and the web application
	mkdir -p bin && cd backend && go build -trimpath -o ../bin/ ./cmd/... ./tools/...
	cd $(WEB) && pnpm build
