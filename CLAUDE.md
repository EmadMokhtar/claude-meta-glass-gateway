# CLAUDE.md

Go HTTP service between the Claude Meta Glass iPhone app and the Claude API.
It holds the Claude API key, keeps conversation history in memory, and streams answers to the app as SSE.

## Read first

- `docs/PLAN.md`: the full project plan. It uses the working name "Lookout". `docs/decisions.md` maps the old names to the names in the code.
- `docs/adr/`: one ADR (architecture decision record) per decision. Read the list in `docs/adr/README.md`.
- `docs/decisions.md`: the mapping from the plan's names to the names in the code.
- `api/openapi.yaml`: the contract with the iOS app (repository `EmadMokhtar/claude-meta-glass-ios`). This repository owns it. Change it here first; the iOS client follows.

## Status

Milestone 1 is done (human check passed on 2026-12-04): `POST /v1/turns` for text with SSE, sessions in memory,
`DELETE /v1/sessions/{session_id}`. The next gateway milestone is 5, the optional image in `POST /v1/turns`.

## Commands

- `just run`: run the gateway. Settings come from `.env`; the two secrets come from 1Password through `op run` and
  `.env.op`. `just secrets=env run` skips 1Password.
- `just test-integration`: the one test that calls the real Claude API, with the key from 1Password
- `just test`: `go test -race` for all packages. The integration test in `internal/claude` runs only when
  `ANTHROPIC_API_KEY` is set.
- `just lint`: golangci-lint v2, config in `.golangci.yml`. The justfile pins the version and builds it with
  `go run` and this module's Go toolchain, so no install is needed. golangci-lint refuses to lint code
  newer than the Go that built it. A shim from goenv or an old brew binary can fail for this reason.
- `just check`: vet, lint and test. Run it before every commit.
- `just docker`: build the image

## How to work

- Work on one milestone at a time. Stop at the end of the milestone and wait for the human check.
- Read the milestone and the design section it refers to in `docs/PLAN.md` before you write code.
- Keep the decisions D1 to D11 of the plan. If one looks wrong, stop and explain. Do not change the design silently.
- Do not write Anthropic Go SDK calls from memory. Read the README of `github.com/anthropics/anthropic-sdk-go` first.
- Write the tests with the fake Claude client before the handlers.
- Small commits, one topic each.
- Say clearly what you could not test.
- Record every decision in an ADR in `docs/adr/`, in the same commit as the change. A decision is every difference
  from the plan, and every choice of design, library, tool or behaviour that someone could later question.
  Copy `docs/adr/template.md`, use the next number, and add the ADR to the list in `docs/adr/README.md`.
  Never change the decision of an accepted ADR: write a new ADR that supersedes it. Rules: `docs/adr/0001-record-decisions-as-adrs.md`.

## Go rules

- Standard library first: `net/http`, `log/slog`, `context`, `encoding/json`.
- The only required dependency is the Anthropic Go SDK.
- Pass `context.Context` through every call. A closed client connection must cancel the call to Claude.
- Wrap errors with `%w`. No global variables for state.
- Keep `http.Server` without `WriteTimeout`: answers are long SSE streams. Use contexts for time limits.
- Table-driven tests. Use `httptest` for handlers.

## Secrets and privacy

- `ANTHROPIC_API_KEY` and `GATEWAY_TOKEN` come only from the environment. Never log them. Never commit them.
- `.env` is in `.gitignore`. Do not read or print `.env`.
- Locally the secrets live in 1Password, in the fields `CMG_ANTHROPIC_API_KEY` and `CMG_GATEWAY_TOKEN`.
  `.env.op` holds only `op://` references and is in Git. Never put a secret value in `.env.op`.
  Do not run `op read` or `op run` yourself: they show or pass the real secrets.
- Compare the gateway token in constant time (`crypto/subtle`).
- Never log images. Log the user's text only when `LOG_CONTENT=true`.
