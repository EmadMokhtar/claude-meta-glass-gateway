# Claude Meta Glass gateway. Run `just` to list the recipes.

binary := "bin/gateway"
image := "claude-meta-glass-gateway:dev"

golangci_lint_version := "v2.15.0"
# Build golangci-lint with this module's Go version. golangci-lint refuses
# to lint code that is newer than the Go it was built with. The shell runs
# `go env GOVERSION` when the recipe runs.
# To use your own binary instead: just golangci_lint=golangci-lint lint
golangci_lint := "GOTOOLCHAIN=$(go env GOVERSION) go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@" + golangci_lint_version

# Where ANTHROPIC_API_KEY and GATEWAY_TOKEN come from:
#   op  (default) from 1Password, through `op run` and .env.op
#   env from the shell or .env, for machines without 1Password
# Set it with `just secrets=env run` or `SECRETS=env just run`.
secrets := env("SECRETS", "op")
with_secrets := if secrets == "op" {
    "op run --env-file=.env.op --"
} else if secrets == "env" {
    ""
} else {
    error("secrets must be op or env, not " + secrets)
}

# The 1Password vault and item that hold the CMG_* fields. .env.op uses them.
export CMG_OP_VAULT := env("CMG_OP_VAULT", "Private")
export CMG_OP_ITEM := env("CMG_OP_ITEM", "claude-meta-glass-gateway")

# .env holds the settings that are not secret. The run recipes load it with
# the shell, so that `just test` never sees a key that was left in .env.
load_env := "if [ -f .env ]; then set -a; . ./.env; set +a; fi"

# List the recipes
default:
    @just --list

# Run the gateway. Settings from .env, secrets from 1Password (secrets=env to skip)
run:
    @{{ load_env }}; {{ with_secrets }} go run ./cmd/gateway

# Build the binary into bin/
build:
    CGO_ENABLED=0 go build -trimpath -o {{ binary }} ./cmd/gateway

# Run all tests with the race detector
test:
    go test -race -count=1 ./...

# Run the test that calls the real Claude API (costs a few hundred tokens)
test-integration:
    @{{ load_env }}; {{ with_secrets }} go test -race -count=1 -run Integration -v ./internal/claude/

# Run go vet
vet:
    go vet ./...

# Run golangci-lint (pinned version, no install needed)
lint:
    {{ golangci_lint }} run

# Format the code with gofmt and goimports
fmt:
    {{ golangci_lint }} fmt

# Run everything that must pass before a commit
check: vet lint test

# Build the Docker image
docker:
    docker build -t {{ image }} .

# Remove build output
clean:
    rm -rf bin
