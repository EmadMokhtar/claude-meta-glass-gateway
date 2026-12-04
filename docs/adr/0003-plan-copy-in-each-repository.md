# 0003. Keep a copy of the plan in each repository

- Date: 2026-12-04
- Status: Accepted

## Context

The plan expects one working folder with the plan and both repositories inside it.
Claude Code sessions in the cloud see only one repository, not the working folder.

## Decision

We will keep a copy of the plan in `docs/PLAN.md` in each repository.

## Consequences

- Every session can read the plan.
- Two copies can drift apart. A change to the plan must go into both repositories.
