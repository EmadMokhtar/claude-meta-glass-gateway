# Architecture decision records

An ADR (architecture decision record) is a short file that says what was decided and why.
Every decision in this repository gets one; [0001](0001-record-decisions-as-adrs.md) explains the rules.
To write a new ADR, copy [template.md](template.md) and use the next number.

The mapping from the plan's working name "Lookout" to the names in the code is in [../decisions.md](../decisions.md).

| ADR | Title | Status |
| --- | --- | --- |
| [0001](0001-record-decisions-as-adrs.md) | Record every decision as an ADR | Accepted |
| [0002](0002-project-name-claude-meta-glass.md) | Name the project Claude Meta Glass | Accepted |
| [0003](0003-plan-copy-in-each-repository.md) | Keep a copy of the plan in each repository | Accepted |
| [0004](0004-contract-and-prompt-from-milestone-0.md) | Add the API contract and the system prompt in Milestone 0 | Accepted |
| [0005](0005-distroless-run-image.md) | Use a distroless image to run the gateway | Accepted |
| [0006](0006-pinned-golangci-lint.md) | Run a pinned golangci-lint built with the module's Go | Accepted |
| [0007](0007-anthropic-sdk-go-v2.md) | Use the Anthropic Go SDK v2 | Accepted |
| [0008](0008-low-effort-instead-of-disabled-thinking.md) | Send effort low instead of turning thinking off | Accepted |
| [0009](0009-history-without-thinking-blocks.md) | Keep only answer text in the history | Accepted |
| [0010](0010-refused-turn-not-saved.md) | Do not save a refused turn | Accepted |
| [0011](0011-interrupted-turn-saved-only-with-text.md) | Save an interrupted turn only when text was sent | Accepted |
| [0012](0012-size-limit-keeps-newest-turn.md) | Never remove the newest turn for the size limit | Accepted |
| [0013](0013-token-length-and-session-id-format.md) | Require a long token and a safe session ID | Accepted |
| [0014](0014-reject-image-before-milestone-5.md) | Reject an image before Milestone 5 | Accepted |
| [0015](0015-rate-limit-maps-to-overloaded.md) | Map a Claude rate limit to upstream_overloaded | Accepted |
| [0016](0016-fake-client-recordings.md) | Start the fake client with three recordings, without a tool call | Accepted |
| [0017](0017-not-in-milestone-1.md) | Leave the rate limit and refusal fallback out of Milestone 1 | Accepted |
| [0018](0018-secrets-from-1password.md) | Read the secrets from 1Password with op run | Accepted |
| [0019](0019-just-instead-of-make.md) | Use just instead of make | Accepted |
| [0020](0020-per-write-deadline-for-sse.md) | Limit each SSE write instead of the whole response | Accepted |
| [0021](0021-delete-keeps-running-turn-busy.md) | Keep a session busy when it is deleted during a turn | Accepted |
