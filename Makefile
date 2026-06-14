# ─── FileVault Makefile ──────────────────────────────────────────────────
# Common entrypoints. On Windows, run these from Git Bash or WSL, or invoke
# the underlying commands directly in PowerShell.

GOBIN := $(shell go env GOPATH)/bin
SERVICES := auth-service file-service version-service team-service conflict-service audit-service api-gateway

.PHONY: help proto build test run up down logs migrate tidy tools fmt

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

tools: ## Install codegen tools (buf + protoc plugins)
	GOTOOLCHAIN=local GOSUMDB=off go install github.com/bufbuild/buf/cmd/buf@v1.34.0
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1

proto: ## Regenerate Go code from .proto files
	$(GOBIN)/buf generate

tidy: ## Sync go.mod / go.sum
	go mod tidy

build: ## Build every service binary into ./bin
	@for svc in $(SERVICES); do \
		echo "building $$svc"; \
		go build -o bin/$$svc ./$$svc || exit 1; \
	done

test: ## Run all unit tests
	go test ./... -count=1

fmt: ## Format all Go code
	go fmt ./...

up: ## Build images and start the whole stack
	docker compose up --build -d

down: ## Stop the stack
	docker compose down

logs: ## Tail logs from all services
	docker compose logs -f

run: up ## Alias for `up`

migrate: ## Apply migrations against a running postgres container
	docker compose exec -T postgres psql -U $${POSTGRES_USER:-filevault} -d $${POSTGRES_DB:-filevault} < migrations/0001_init.sql
