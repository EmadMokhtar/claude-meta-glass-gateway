# 0014. Reject an image before Milestone 5

- Date: 2026-12-04
- Status: Accepted

## Context

The request body in the plan has an optional `image`, used from Milestone 5. In Milestone 1 the gateway cannot send
it to Claude. `locale` and `capabilities` are also in the body but not used before Milestone 6.

## Decision

We will answer `400 bad_request` when `image` is present and not null. We will accept `locale` and `capabilities`
and not use them. Unknown fields are ignored.

## Consequences

- The app learns at once that photos are not supported yet, instead of getting an answer that ignores the photo.
- An app that sends images needs the Milestone 5 gateway.
