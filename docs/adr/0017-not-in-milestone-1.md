# 0017. Leave the rate limit and refusal fallback out of Milestone 1

- Date: 2026-12-04
- Status: Accepted

## Context

The plan's "Security" section asks for a rate limit per token, for example 30 turns per minute. It is not in the
Milestone 1 task list. Separately, current models can decline a request, and the API offers a server-side fallback to
another model for some refusal categories.

## Decision

We will build neither in Milestone 1.

## Consequences

- A leaked token can cost money without a limit until the rate limit exists. It should come before the gateway gets
  a public address.
- Refusal fallback needs the beta Messages endpoint and works only for some models, which conflicts with switching
  `CLAUDE_MODEL` freely (D6). A refused turn ends with `stop_reason: "refusal"` (ADR 0010).
