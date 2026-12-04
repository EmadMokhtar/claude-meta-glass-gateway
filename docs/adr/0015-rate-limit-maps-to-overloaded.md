# 0015. Map a Claude rate limit to upstream_overloaded

- Date: 2026-12-04
- Status: Accepted

## Context

The plan's error codes have `upstream_overloaded` and `upstream_error`, but nothing for a rate limit (HTTP 429)
from the Claude API.

## Decision

We will map both overload (529, `overloaded_error`) and rate limit (429, `rate_limit_error`) to `upstream_overloaded`.

## Consequences

- For the user both mean the same thing: try again in a moment.
- The gateway log keeps the original error, so the two cases can still be told apart.
