# 0012. Never remove the newest turn for the size limit

- Date: 2026-12-04
- Status: Accepted

## Context

The plan limits the history to `MAX_HISTORY_MESSAGES` and removes the oldest whole turns first. In Milestone 6 one
turn can hold several messages (tool call and result), so the newest turn alone can be larger than the limit.

## Decision

We will never remove the newest turn, even when it alone is larger than the limit.
`MAX_HISTORY_MESSAGES` must be at least 2, the size of one text turn.

## Consequences

- The conversation the user is in never becomes empty.
- The history can be larger than the limit for one turn.
