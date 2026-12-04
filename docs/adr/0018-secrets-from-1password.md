# 0018. Read the secrets from 1Password with op run

- Date: 2026-12-04
- Status: Accepted

## Context

The plan's install guide puts `ANTHROPIC_API_KEY` and `GATEWAY_TOKEN` in a `.env` file. The owner keeps secrets
out of files and has the 1Password CLI (`op`).

## Decision

We will run the gateway with `op run --env-file=.env.op`. `.env.op` holds only `op://` references to the fields
`CMG_ANTHROPIC_API_KEY` and `CMG_GATEWAY_TOKEN`, in a vault and item set by `CMG_OP_VAULT` and `CMG_OP_ITEM`
(defaults: `Private`, `claude-meta-glass-gateway`). `.env` keeps only the settings that are not secret.
`just secrets=env run` keeps the old way for machines without 1Password.

## Consequences

- No secret is stored in a file on disk. `.env.op` has no values, so it is in Git.
- Running the gateway needs an unlocked 1Password.
- The gateway itself still reads only environment variables. Docker and other hosts are not affected.
