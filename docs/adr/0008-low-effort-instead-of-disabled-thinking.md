# 0008. Send effort low instead of turning thinking off

- Date: 2026-12-04
- Status: Accepted

## Context

The plan says: do not turn on extended thinking, so that the first spoken word comes fast.
On `claude-sonnet-5-5`, the plan's model (D6), `thinking: {"type": "disabled"}` returns a 400, and leaving
`thinking` out runs adaptive thinking. `{"type": "between_tools"}` turns thinking off, but only on Claude Sonnet 5.5.

## Decision

We will send `output_config.effort: "low"` on every call and leave `thinking` out.
At low effort the model skips thinking on most simple requests.

## Consequences

- The setting works on the plan's two models (`claude-sonnet-5-5`, and `claude-haiku-5-5` as D6's alternative) and on
  other models from Claude 4.6 on, so `CLAUDE_MODEL` can still change with one variable (D6).
- Thinking can still happen on a hard question. It adds delay, and its tokens count toward `MAX_TOKENS` (400), so an
  answer can be cut. Measure time to first token on real use; if it is too slow, `between_tools` is the Sonnet 5.5-only option.
- Claude Haiku 4.5 and Sonnet 4.5 reject `effort`. With one of them in `CLAUDE_MODEL`, every call fails with
  `upstream_error`, so they need a code change first.
