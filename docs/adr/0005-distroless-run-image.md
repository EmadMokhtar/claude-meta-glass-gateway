# 0005. Use a distroless image to run the gateway

- Date: 2026-12-04
- Status: Accepted

## Context

The plan asks for a Docker image but names no base image. The gateway is one static Go binary with `CGO_ENABLED=0`.

## Decision

We will build in `golang:1.27-alpine` and run in `gcr.io/distroless/static-debian13:nonroot`.

## Consequences

- The image is small, has no shell and no package manager, and runs as a non-root user.
- Nobody can open a shell in the container to debug it. Logs must be enough.
- Alternatives: `alpine` (has a shell, larger attack surface) and `scratch` (no CA certificates, no non-root user).
