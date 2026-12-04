# 0001. Record every decision as an ADR

- Date: 2026-12-04
- Status: Accepted

## Context

Until now, decisions were one row each in `docs/decisions.md`: the decision and one sentence of reason.
A row is too short to keep the context, the options that we did not choose, and the consequences.
Later, nobody can tell why a choice was made or whether it is still right.

## Decision

We will record every decision in an ADR (architecture decision record) in `docs/adr/`.
A decision is every difference from `docs/PLAN.md`, and every choice of design, library, tool or behaviour
that someone could later question.

- One file per decision: `docs/adr/NNNN-short-title.md`, numbered in order. Copy `template.md`.
- Write the ADR in the same commit as the change that it explains.
- Add a line for it to the list in `docs/adr/README.md`.
- Do not change the decision in an accepted ADR. To change a decision, write a new ADR, and set the
  status of the old one to "Superseded by" the new one.

`docs/decisions.md` keeps the name mapping and the decisions made before this ADR. New decisions go only into ADRs.

## Consequences

- Each decision keeps its context and the alternatives, so it can be checked again later.
- Writing an ADR takes more time than one table row. Small decisions still get an ADR, but a short one is fine.
- The decisions before this ADR stay in `docs/decisions.md` as one-line rows, without the full context.
