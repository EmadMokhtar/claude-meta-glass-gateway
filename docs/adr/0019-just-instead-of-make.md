# 0019. Use just instead of make

- Date: 2026-12-04
- Status: Accepted

## Context

The plan lists a `Makefile` with run, test, lint and docker. The owner prefers [just](https://just.systems).

## Decision

We will keep the commands as recipes in a `justfile`, with the same names as the old make targets.

## Consequences

- No tab rules and no `.PHONY`. `just` lists the recipes with their descriptions.
- Everyone needs `just` installed (`brew install just`).
- The run recipes load `.env` with the shell, not with just's `dotenv-load`, so that `just test` never sees a key left
  in `.env` and never starts the real-API test by accident.
