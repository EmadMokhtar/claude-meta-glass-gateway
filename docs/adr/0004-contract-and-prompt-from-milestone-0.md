# 0004. Add the API contract and the system prompt in Milestone 0

- Date: 2026-12-04
- Status: Accepted

## Context

The plan adds `api/openapi.yaml` and `prompts/system.md` in Milestone 1, but they are in its repository layout from the start.

## Decision

We will add both files in Milestone 0: the contract with only `/healthz`, and the plan's prompt text.

## Consequences

- The iOS repository can point to the contract from its first day.
- Milestone 1 extends the files instead of creating them.
