# 0006. Run a pinned golangci-lint built with the module's Go

- Date: 2026-12-04
- Status: Accepted

## Context

`go.mod` says `go 1.27.0`. golangci-lint refuses to lint code that is newer than the Go that built it.
On the owner's Mac, goenv put a `golangci-lint` shim on `PATH` that works only for the Go version that installed it,
so `make lint` failed. `go run ...@v2.15.0` from an older Go builds the linter with go1.26, which is also too old.

## Decision

We will run golangci-lint v2.15.0 with `go run`, and set `GOTOOLCHAIN` to the module's Go version
(`go env GOVERSION`). Nobody installs the linter. `just golangci_lint=golangci-lint lint` uses a local binary instead.

## Consequences

- `just lint` works the same on every machine with Go, also in the cloud.
- The first run compiles the linter (about one minute). Later runs use Go's build cache.
- Updating the linter means changing one version string.
