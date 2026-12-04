# 0021. Keep a session busy when it is deleted during a turn

- Date: 2026-12-04
- Status: Accepted

## Context

`DELETE /v1/sessions/{session_id}` can arrive while a turn of that session is running. Removing the session at once
let the next `POST /v1/turns` start a second turn for the same session, which breaks the one-turn-at-a-time rule.
A code review found this.

## Decision

We will clear the history of a busy session and keep it busy until the running turn ends. That turn saves nothing.

## Consequences

- Two turns never run at the same time in one session. A new turn gets `409 session_busy` until the old one ends.
- The deleted conversation never comes back.
