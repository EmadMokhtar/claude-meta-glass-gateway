# 0007. Use the Anthropic Go SDK v2

- Date: 2026-12-04
- Status: Accepted

## Context

The plan says the gateway uses `github.com/anthropics/anthropic-sdk-go` and that the SDK sends
`anthropic-version: 2023-06-01` and `x-api-key`. The current SDK is major version 2, module path
`github.com/anthropics/anthropic-sdk-go/v2`. Version 2.0.0 was the first to use API version `2026-10-21`.

## Decision

We will use `anthropic-sdk-go/v2` v2.18.0. It sends `anthropic-version: 2026-10-21` and the API key as
`Authorization: Bearer`. The key is passed with `option.WithAPIKey`, so the SDK does not look for other credentials
in the environment.

## Consequences

- The headers differ from the plan. The SDK sets them; the gateway does not.
- API version `2026-10-21` removes `temperature`, `top_p` and `top_k`. The gateway sends none of them.
- The SDK needs Go 1.25 or later. This module uses Go 1.27.
