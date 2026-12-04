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
Every decision, including each difference from the plan, is an ADR (architecture decision record) in [docs/adr/](docs/adr/README.md).
The mapping from the plan's names to the names in the code is in [docs/decisions.md](docs/decisions.md).

## Status

| Milestone | State |
| --- | --- |
| 0. Setup: server with only `GET /healthz` | Done |
| 1. Text turns with Claude, sessions, SSE | Built, waiting for the human check |
| 5. Optional image in `POST /v1/turns` | Later |
| 6. `capture_photo` tool and tool results | Later |

## Requirements

- Go 1.27 or later
- [just](https://just.systems), the command runner: `brew install just`. Run `just` to list the recipes.
- No separate linter install. `just lint` builds the pinned [golangci-lint](https://golangci-lint.run) v2 with `go run`.
  The first run compiles it (about one minute). Later runs use Go's build cache.
- The [1Password CLI](https://www.1password.dev/cli/) (`op`), signed in. `just run` reads the two secrets from 1Password.
  Without 1Password, use `just secrets=env run` and put the secrets in `.env`.
- Docker, optional, for the container image
- A Claude API key, from Milestone 1. Create it in the Claude Console at platform.claude.com. Billing must be active. Set a spending limit.

## Run on your Mac

The two secrets live in 1Password, not in a file. In the 1Password app, create an item named
`claude-meta-glass-gateway` in the vault `Private`, with two password fields:

| Field | Value |
| --- | --- |
| `CMG_ANTHROPIC_API_KEY` | The Claude API key |
| `CMG_GATEWAY_TOKEN` | A random value of at least 32 characters. `openssl rand -hex 32` prints one. |

The file [`.env.op`](.env.op) holds only references to these fields (`op://vault/item/field`), so it is in Git.
`just run` passes it to `op run`, which reads the values and gives them to the gateway as environment variables.
Nothing is written to disk. For another vault or item name, set `CMG_OP_VAULT` and `CMG_OP_ITEM`, for example
`CMG_OP_VAULT=Work just run`.

This command prints the token, which checks that the reference works:

```bash
op read "op://Private/claude-meta-glass-gateway/CMG_GATEWAY_TOKEN"
```

The settings that are not secret go in `.env`:

```bash
cp .env.example .env
```

```bash
just run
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

## Just recipes

| Recipe | What it does |
| --- | --- |
| `just run` | Runs the gateway. Settings from `.env`, secrets from 1Password. `just secrets=env run` takes the secrets from `.env` or the shell instead. |
| `just build` | Builds the binary into `bin/gateway`. |
| `just test` | Runs all tests with the race detector. |
| `just test-integration` | Runs the one test that calls the real Claude API, with the key from 1Password. |
| `just vet` | Runs `go vet`. |
| `just lint` | Runs the pinned golangci-lint, built with this module's Go version. To use your own binary: `just golangci_lint=golangci-lint lint`. |
| `just fmt` | Formats the code with gofmt and goimports. |
| `just check` | Runs vet, lint and test. Run it before every commit. |
| `just docker` | Builds the Docker image `claude-meta-glass-gateway:dev`. |

## Run with Docker

```bash
just docker
```

`op run` puts the secrets in the environment of `docker`, and `-e NAME` without a value passes them into the container:

```bash
CMG_OP_VAULT=Private CMG_OP_ITEM=claude-meta-glass-gateway op run --env-file=.env.op -- docker run --rm -p 8080:8080 --env-file .env -e ANTHROPIC_API_KEY -e GATEWAY_TOKEN claude-meta-glass-gateway:dev
```

The image has no shell and runs as a non-root user.
For a public address, put a reverse proxy in front of it, for example Caddy. The proxy handles TLS (the encryption layer of HTTPS).
The proxy must not buffer responses, or the SSE answer arrives all at once.

## Configuration

All settings come from environment variables. The gateway checks all of them at start-up and lists every problem in one error.
The log line `gateway listening` shows the settings, without the two secrets.

| Variable | Default | Meaning |
| --- | --- | --- |
| `ANTHROPIC_API_KEY` | required | The Claude API key |
| `GATEWAY_TOKEN` | required | Long random string that the app must send, at least 32 characters |
| `CLAUDE_MODEL` | `claude-sonnet-5-5` | Model name |
| `MAX_TOKENS` | `400` | Upper limit for one answer |
| `SYSTEM_PROMPT_FILE` | `prompts/system.md` | Path of the system prompt |
| `LISTEN_ADDR` | `:8080` | Address and port |
| `SESSION_TTL` | `15m` | Idle time before a session is removed. TTL means time to live. |
| `MAX_HISTORY_MESSAGES` | `40` | History size limit. The oldest whole turns are removed first. At least 2. |
| `MAX_BODY_BYTES` | `8388608` | Largest request body, 8 MB |
| `UPSTREAM_TIMEOUT` | `60s` | Limit for one call to Claude |
| `LOG_CONTENT` | `false` | When true, logs contain the user's text. Images are never logged. |

## API

The contract with the app is [api/openapi.yaml](api/openapi.yaml).
This repository owns it. When the contract changes, the gateway changes first, and the iOS app follows.

| Method and path | What it does |
| --- | --- |
| `GET /healthz` | Liveness check, no token |
| `POST /v1/turns` | Sends the user's text and streams the answer as SSE events: `turn`, then `delta` pieces, then `done` or `error` |
| `DELETE /v1/sessions/{session_id}` | Forgets the conversation. Answers `204`. |

Every `/v1` request needs `Authorization: Bearer <GATEWAY_TOKEN>`.

Try it with `curl` while `just run` is running. Put the token in this terminal's environment first:

```bash
export GATEWAY_TOKEN="$(op read "op://Private/claude-meta-glass-gateway/CMG_GATEWAY_TOKEN")"
```

```bash
curl -N http://localhost:8080/v1/turns \
  -H "Authorization: Bearer $GATEWAY_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"session_id":"test-1","text":"Say hello in five words.","locale":"en-US"}'
```

## Tests

`just test` runs all tests with a fake Claude client. They need no key and no network.

One integration test calls the real Claude API. It runs only when `ANTHROPIC_API_KEY` is set, and costs a few hundred tokens.
This target gets the key from 1Password:

```bash
just test-integration
```

## Layout

```text
cmd/gateway/main.go   start-up: read config, build dependencies, start the HTTP server
internal/config/      environment variables, validation, defaults
internal/httpapi/     router, handlers, middleware (token, request ID, logging, body limit)
internal/turn/        one conversation turn: history, Claude call, SSE events, saving
internal/session/     in-memory session store with expiry and the size limit
internal/claude/      small interface over the Anthropic Go SDK, plus a fake for tests
internal/sse/         writes SSE events, flushes, sends the keep-alive comment
api/openapi.yaml      the contract with the app
prompts/system.md     the system prompt, loaded at start-up
docs/                 the plan, the ADRs (docs/adr/) and the name mapping
```

## Problems and fixes

| What you see | Likely cause | Fix |
| --- | --- | --- |
| The app cannot reach the gateway | Wrong address, or the phone is on another network | Check the address. For local use, the phone and the Mac must be on the same Wi-Fi. |
| The gateway answers `401` | The tokens do not match | Read the token again with `op read`. |
| `just run` fails with an `op` error | 1Password is locked, or the vault, item or field name is wrong | Unlock 1Password. Check the names with `op read`. |
| The gateway answers `409` with `session_busy` | A turn of the same session is still running | Wait for `done` or `error`, or close the first stream. |
| The gateway does not start: `GATEWAY_TOKEN must be at least 32 characters` | The token is too short | Create one with `openssl rand -hex 32`. |
| The answer arrives all at once | A proxy buffers the stream | Turn off response buffering in the proxy. |
