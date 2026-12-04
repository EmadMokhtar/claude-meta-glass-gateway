# 0011. Save an interrupted turn only when text was sent

- Date: 2026-12-04
- Status: Accepted

## Context

The plan says: when the app closes the connection (barge-in), save the text that was already sent as the assistant
message. If the app closes before any text arrives, that message would be empty, and the API rejects an empty text block.

## Decision

We will save an interrupted turn only when the app already received some text. Otherwise the turn is removed.

## Consequences

- The history always stays valid for the API.
- A question that the user interrupted before any answer is forgotten. The user usually asks again anyway.
