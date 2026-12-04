# Decisions and differences from the plan

[PLAN.md](PLAN.md) is the plan from 2 December 2026. This file lists every place where this repository differs from the plan, with one sentence of reason.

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
| 2026-12-04 | `make lint` runs golangci-lint v2.15.0 with `go run` and `GOTOOLCHAIN` set to this module's Go version. Nobody installs the linter. | A linter built with an older Go refuses to lint this module, and goenv shims hide a newer binary on `PATH`. |
