# 0020. Limit each SSE write instead of the whole response

- Date: 2026-12-04
- Status: Accepted

## Context

CLAUDE.md says the `http.Server` must have no `WriteTimeout`, because an answer is a long SSE stream.
Without any limit, a phone that keeps the connection open but stops reading makes a write block for ever. The turn then
never ends, and its session stays busy, so every new turn gets `409 session_busy`. A code review found this.

## Decision

We will set a deadline of 10 seconds on each SSE write with `http.ResponseController.SetWriteDeadline`, and clear it
after a good write. A failed write ends the turn as interrupted.

## Consequences

- A stuck connection frees its session after at most 10 seconds.
- Clearing the deadline keeps it from hitting a later request on the same keep-alive connection.
- A long stream is still fine, because only one write is limited, not the whole response.
