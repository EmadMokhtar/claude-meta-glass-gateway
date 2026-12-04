# 0010. Do not save a refused turn

- Date: 2026-12-04
- Status: Accepted

## Context

Claude can decline a request: the stream ends with `stop_reason: "refusal"`. The plan has no rule for this case.

## Decision

We will send the normal `done` event with `stop_reason: "refusal"`, and not save the turn in the history.

## Consequences

- A refused exchange does not influence the next turns.
- The app must handle `refusal` in `done`, for example with a spoken sentence of its own.
- Server-side refusal fallback is not used (ADR 0017).
