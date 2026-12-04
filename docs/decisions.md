# Decisions and differences from the plan

[PLAN.md](PLAN.md) is the plan from 2 December 2026. This file lists every place where this repository differs from the plan, with one sentence of reason.

> From 4 December 2026, every new decision is an ADR in [adr/](adr/README.md) ([ADR 0001](adr/0001-record-decisions-as-adrs.md)).
> This file keeps the name mapping and the decisions made before that. Do not add rows here.

## Name mapping

The plan uses the working name "Lookout". The project is now "Claude Meta Glass".

| Plan name | Name here |
| --- | --- |
| Lookout (the app) | Claude Meta Glass (display name), `ClaudeMetaGlass` (Xcode target) |
| `lookout/` working folder | `CMG/`, for example `~/Projects/CMG` |
| `lookout-gateway` | `claude-meta-glass-gateway` |
| `lookout-ios` | `claude-meta-glass-ios` |
| `LookoutKit` | `CMGKit` |
| `LookoutCore`, `LookoutAudio`, `LookoutSpeech`, `LookoutGateway`, `LookoutTriggers`, `LookoutGlasses` | `CMGCore`, `CMGAudio`, `CMGSpeech`, `CMGGateway`, `CMGTriggers`, `CMGGlasses` |
| `LookoutApp.swift` | `ClaudeMetaGlassApp.swift` |
| `Lookout.entitlements` | `ClaudeMetaGlass.entitlements` |
| `lookout://` | `claudemetaglass://` |
| "Hey Meta, open the Lookout app" | "Hey Meta, open the Claude Meta Glass app" |

## Differences

| Date | Difference | Reason |
| --- | --- | --- |
| 2026-12-04 | The project name is "Claude Meta Glass" instead of "Lookout" (decision D2). | The owner chose the name. |
| 2026-12-04 | A copy of the plan is in `docs/PLAN.md` in each repository, not only in the working folder. | Claude Code sessions in the cloud see only the repository, so the plan must be inside it. |
| 2026-12-04 | `api/openapi.yaml` and `prompts/system.md` exist from Milestone 0. The plan adds them in Milestone 1. | They are in the plan's repository layout. The contract has only `/healthz` for now, and the prompt is the plan's text. |
| 2026-12-04 | The run image is `gcr.io/distroless/static-debian13:nonroot`. | The plan names no base image. Distroless has no shell, which makes the image small and safe. |
| 2026-12-04 | `just lint` runs golangci-lint v2.15.0 with `go run` and `GOTOOLCHAIN` set to this module's Go version. Nobody installs the linter. | A linter built with an older Go refuses to lint this module, and goenv shims hide a newer binary on `PATH`. |
| 2026-12-04 | The gateway uses `github.com/anthropics/anthropic-sdk-go/v2` v2.18.0. It sends `anthropic-version: 2026-10-21` and the key as `Authorization: Bearer`, not `2023-06-01` and `x-api-key` as the plan says. | Version 2 is the current SDK, and the SDK sets these headers itself. |
| 2026-12-04 | Every call sends `output_config.effort: "low"` and leaves `thinking` out, instead of turning thinking off. | `claude-sonnet-5-5` rejects `thinking: {"type": "disabled"}` with a 400. At low effort it skips thinking on most simple requests, and the setting works on every current model, so `CLAUDE_MODEL` can still change (D6). Thinking tokens, when used, count toward `MAX_TOKENS`. |
| 2026-12-04 | The history keeps only the text of Claude's answers, without thinking blocks. | The size limit and barge-in change the history, and the API rejects old thinking blocks after such a change. |
| 2026-12-04 | A turn that ends with `stop_reason` `refusal` gets a normal `done` event but is not saved in the history. | The plan has no rule for it, and a saved refusal could affect the next turns. |
| 2026-12-04 | An interrupted turn is saved only when the app already received some text. Otherwise it is removed. | The API rejects an empty assistant message. |
| 2026-12-04 | The size limit never removes the newest turn, even when that turn alone is larger than `MAX_HISTORY_MESSAGES`. `MAX_HISTORY_MESSAGES` must be at least 2. | Removing the newest turn would empty the conversation the user is in. |
| 2026-12-04 | `GATEWAY_TOKEN` must be at least 32 characters. `session_id` must match `^[A-Za-z0-9._-]{1,128}$`. | A short token is easy to guess. The session ID goes into logs and URL paths. |
| 2026-12-04 | In Milestone 1, a request with an `image` that is not null gets `400 bad_request`. `locale` and `capabilities` are accepted and not used. | The app learns at once that images are not supported yet, instead of getting an answer that ignores the photo. |
| 2026-12-04 | A rate limit from Claude (HTTP 429) maps to the error code `upstream_overloaded`. | For the user both mean the same thing: try again later. |
| 2026-12-04 | The fake client has a text recording, an error-in-the-stream recording and a thinking recording. The tool call recording comes with Milestone 6. | Milestone 1 offers no tools to Claude. |
| 2026-12-04 | Not in Milestone 1: the rate limit per token from the "Security" section, and server-side refusal fallback. | The rate limit is not in the Milestone 1 list. Refusal fallback needs the beta endpoint and does not work for every model. |
| 2026-12-04 | On the Mac, `just run` reads the two secrets from 1Password with `op run` and `.env.op`, not from `.env` as the install guide says. The fields are `CMG_ANTHROPIC_API_KEY` and `CMG_GATEWAY_TOKEN`. `just secrets=env run` keeps the old way. | The owner keeps secrets out of files. `.env.op` holds only references, so it can be in Git. |
| 2026-12-04 | The commands are recipes in a `justfile` for [just](https://just.systems), not targets in a `Makefile`. | The owner prefers just. A justfile needs no tab rules or `.PHONY`, and `just` lists the recipes. |
