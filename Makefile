# Claude Meta Glass gateway. Run `make help` to list the targets.

BINARY := bin/gateway
IMAGE  := claude-meta-glass-gateway:dev

GOLANGCI_LINT_VERSION := v2.15.0
# Build golangci-lint with this module's Go version. golangci-lint refuses
# to lint code that is newer than the Go it was built with.
# To use your own binary instead: make lint GOLANGCI_LINT=golangci-lint
GOLANGCI_LINT ?= GOTOOLCHAIN=$(shell go env GOVERSION) go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

# Where ANTHROPIC_API_KEY and GATEWAY_TOKEN come from:
#   SECRETS=op  (default) from 1Password, through `op run` and .env.op
#   SECRETS=env from the shell or .env, for machines without 1Password
SECRETS ?= op
# The 1Password vault and item that hold the CMG_* fields. .env.op uses them.
CMG_OP_VAULT ?= Private
CMG_OP_ITEM  ?= claude-meta-glass-gateway
export CMG_OP_VAULT CMG_OP_ITEM

ifeq ($(SECRETS),op)
WITH_SECRETS := op run --env-file=.env.op --
else ifeq ($(SECRETS),env)
WITH_SECRETS :=
else
$(error SECRETS must be op or env, not "$(SECRETS)")
endif

.DEFAULT_GOAL := help
.PHONY: help run build test test-integration vet lint fmt check docker clean

help: ## List the targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  %-17s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

# .env holds the settings that are not secret. op run gets the two secrets;
# its values win over any copy left in .env.
run: ## Run the gateway. Settings from .env, secrets from 1Password (SECRETS=env to skip)
	@if [ -f .env ]; then set -a; . ./.env; set +a; fi; $(WITH_SECRETS) go run ./cmd/gateway

build: ## Build the binary into bin/
	CGO_ENABLED=0 go build -trimpath -o $(BINARY) ./cmd/gateway

test: ## Run all tests with the race detector
	go test -race -count=1 ./...

test-integration: ## Run the test that calls the real Claude API (costs a few hundred tokens)
	@if [ -f .env ]; then set -a; . ./.env; set +a; fi; $(WITH_SECRETS) go test -race -count=1 -run Integration -v ./internal/claude/

vet: ## Run go vet
	go vet ./...

lint: ## Run golangci-lint (pinned version, no install needed)
	$(GOLANGCI_LINT) run

fmt: ## Format the code with gofmt and goimports
	$(GOLANGCI_LINT) fmt

check: vet lint test ## Run everything that must pass before a commit

docker: ## Build the Docker image
	docker build -t $(IMAGE) .

clean: ## Remove build output
	rm -rf bin
