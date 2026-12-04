# Claude Meta Glass gateway

A small Go HTTP service between the Claude Meta Glass iPhone app and the Claude API.
The app sends the user's spoken question as text, and later a photo from the glasses.
The gateway calls Claude and streams the answer back to the app.

The gateway:

- holds the Claude API key, so the key never goes on the phone;
- keeps the conversation history in memory;
- streams the answer as SSE (server-sent events: the server sends small pieces over one open HTTP connection).

The iPhone app is in [claude-meta-glass-ios](https://github.com/EmadMokhtar/claude-meta-glass-ios).
The full design is in [docs/PLAN.md](docs/PLAN.md).
Differences from the plan are in [docs/decisions.md](docs/decisions.md).

## Status

| Milestone | State |
| --- | --- |
| 0. Setup: server with only `GET /healthz` | Done |
| 1. Text turns with Claude, sessions, SSE | Next |
| 5. Optional image in `POST /v1/turns` | Later |
| 6. `capture_photo` tool and tool results | Later |

## Requirements

- Go 1.27 or later
- No separate linter install. `make lint` builds the pinned [golangci-lint](https://golangci-lint.run) v2 with `go run`.
  The first run compiles it (about one minute). Later runs use Go's build cache.
- Docker, optional, for the container image
- A Claude API key, from Milestone 1. Create it in the Claude Console at platform.claude.com. Billing must be active. Set a spending limit.

## Run on your Mac

```bash
cp .env.example .env
```

```bash
openssl rand -hex 32
```

The second command prints a random value. Edit `.env`. Set `ANTHROPIC_API_KEY`, and set `GATEWAY_TOKEN` to that random value.
Milestone 0 does not use these two values yet.

```bash
make run
```

In a second terminal:

```bash
curl http://localhost:8080/healthz
```

Expected answer: `{"status":"ok"}`.

The phone on the same Wi-Fi reaches the gateway at `http://<address of the Mac>:8080`.
This command prints the Mac's address on the Wi-Fi network:

```bash
ipconfig getifaddr en0
```

## Make targets

| Target | What it does |
| --- | --- |
| `make run` | Runs the gateway. Loads `.env` when it exists. |
| `make build` | Builds the binary into `bin/gateway`. |
| `make test` | Runs all tests with the race detector. |
| `make vet` | Runs `go vet`. |
| `make lint` | Runs the pinned golangci-lint, built with this module's Go version. To use your own binary: `make lint GOLANGCI_LINT=golangci-lint`. |
| `make fmt` | Formats the code with gofmt and goimports. |
| `make check` | Runs vet, lint and test. Run it before every commit. |
| `make docker` | Builds the Docker image `claude-meta-glass-gateway:dev`. |

## Run with Docker

```bash
make docker
```

```bash
docker run --rm -p 8080:8080 --env-file .env claude-meta-glass-gateway:dev
```

The image has no shell and runs as a non-root user.
For a public address, put a reverse proxy in front of it, for example Caddy. The proxy handles TLS (the encryption layer of HTTPS).
The proxy must not buffer responses, or the SSE answer arrives all at once.

## Configuration

All settings come from environment variables. Milestone 0 reads only `LISTEN_ADDR`.

| Variable | Default | Meaning |
| --- | --- | --- |
| `ANTHROPIC_API_KEY` | required | The Claude API key |
| `GATEWAY_TOKEN` | required | Long random string that the app must send |
| `CLAUDE_MODEL` | `claude-sonnet-5-5` | Model name |
| `MAX_TOKENS` | `400` | Upper limit for one answer |
| `SYSTEM_PROMPT_FILE` | `prompts/system.md` | Path of the system prompt |
| `LISTEN_ADDR` | `:8080` | Address and port |
| `SESSION_TTL` | `15m` | Idle time before a session is removed. TTL means time to live. |
| `MAX_HISTORY_MESSAGES` | `40` | History size limit |
| `MAX_BODY_BYTES` | `8388608` | Largest request body, 8 MB |
| `UPSTREAM_TIMEOUT` | `60s` | Limit for one call to Claude |
| `LOG_CONTENT` | `false` | When true, logs contain the user's text. Images are never logged. |

## API

The contract with the app is [api/openapi.yaml](api/openapi.yaml).
This repository owns it. When the contract changes, the gateway changes first, and the iOS app follows.

## Layout

```text
cmd/gateway/main.go   start-up: read config, build dependencies, start the HTTP server
internal/config/      environment variables, validation, defaults
internal/httpapi/     router, handlers, middleware
api/openapi.yaml      the contract with the app
prompts/system.md     the system prompt, loaded at start-up (Milestone 1)
docs/                 the plan and the list of decisions
```

Milestone 1 adds `internal/turn`, `internal/session`, `internal/claude` and `internal/sse`.

## Problems and fixes

| What you see | Likely cause | Fix |
| --- | --- | --- |
| The app cannot reach the gateway | Wrong address, or the phone is on another network | Check the address. For local use, the phone and the Mac must be on the same Wi-Fi. |
| The gateway answers `401` (from Milestone 1) | The tokens do not match | Copy the token again. |
| The answer arrives all at once | A proxy buffers the stream | Turn off response buffering in the proxy. |
