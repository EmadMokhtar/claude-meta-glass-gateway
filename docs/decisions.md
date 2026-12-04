# Name mapping

[PLAN.md](PLAN.md) is the plan from 2 December 2026. It uses the working name "Lookout".
This file maps the plan's names to the names in the code.

Every decision, including each difference from the plan, is an ADR in [adr/](adr/README.md).
This file had a table of decisions until 4 December 2026; those rows are now ADRs 0002 to 0019.

The project is now "Claude Meta Glass" ([ADR 0002](adr/0002-project-name-claude-meta-glass.md)).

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
