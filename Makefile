# Claude Meta Glass gateway. Run `make help` to list the targets.

BINARY := bin/gateway
IMAGE  := claude-meta-glass-gateway:dev

.DEFAULT_GOAL := help
.PHONY: help run build test vet lint fmt check docker clean

help: ## List the targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  %-8s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

run: ## Run the gateway. Loads .env when it exists.
	@if [ -f .env ]; then set -a; . ./.env; set +a; fi; go run ./cmd/gateway

build: ## Build the binary into bin/
	CGO_ENABLED=0 go build -trimpath -o $(BINARY) ./cmd/gateway

test: ## Run all tests with the race detector
	go test -race -count=1 ./...

vet: ## Run go vet
	go vet ./...

lint: ## Run golangci-lint (install with: brew install golangci-lint)
	golangci-lint run

fmt: ## Format the code with gofmt and goimports
	golangci-lint fmt

check: vet lint test ## Run everything that must pass before a commit

docker: ## Build the Docker image
	docker build -t $(IMAGE) .

clean: ## Remove build output
	rm -rf bin
