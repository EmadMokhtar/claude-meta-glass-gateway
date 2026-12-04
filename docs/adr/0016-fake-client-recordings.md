# 0016. Start the fake client with three recordings, without a tool call

- Date: 2026-12-04
- Status: Accepted

## Context

The plan asks for a fake Claude client with three recorded streams: text only, a tool call, and an error in the
middle of the stream. Milestone 1 offers no tools to Claude.

## Decision

We will start with text only, error in the middle, and a thinking block followed by text (with an unknown event type).
The tool call recording comes with Milestone 6. The real SDK client is tested against a local server that replays these
recordings as raw SSE.

## Consequences

- The thinking recording proves that thinking blocks and unknown events are not passed to the app.
- Milestone 6 must add the tool call recording.
