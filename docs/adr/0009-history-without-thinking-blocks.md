# 0009. Keep only answer text in the history

- Date: 2026-12-04
- Status: Accepted

## Context

The API ties thinking blocks to the exact conversation that produced them. After an earlier message is changed or
removed, a request that sends the old thinking blocks back is rejected (enforced for accounts created from 31 August 2026).
The gateway changes the history: the size limit removes old turns, and barge-in saves a partial answer.

## Decision

We will store only the text of each answer in the history, without thinking blocks.

## Consequences

- Requests never fail because of old thinking blocks.
- Claude does not see its earlier reasoning in later turns. At low effort (ADR 0008) there is little of it.
- Milestone 6 must check this again: within one tool call loop, the thinking blocks of the turn may be required.
