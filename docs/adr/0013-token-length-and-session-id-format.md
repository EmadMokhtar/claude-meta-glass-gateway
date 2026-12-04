# 0013. Require a long token and a safe session ID

- Date: 2026-12-04
- Status: Accepted

## Context

The plan says the gateway token is a "long random string" but sets no minimum. The plan does not say what a
session ID may contain, and the gateway writes session IDs into logs and URL paths.

## Decision

We will refuse to start with a `GATEWAY_TOKEN` shorter than 32 characters.
We will accept only session IDs that match `^[A-Za-z0-9._-]{1,128}$`; a UUID matches.

## Consequences

- A short token cannot be used by mistake. `openssl rand -hex 32` prints 64 characters.
- A session ID cannot inject lines into the logs.
- The app must create session IDs in this format.
