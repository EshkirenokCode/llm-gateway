# API reference

All examples use `http://localhost:8080`. Live upstream mode requires a tenant bearer key.

## Endpoints

| Method | Path | Access | Purpose |
| --- | --- | --- | --- |
| GET | `/` | Public | Playground; exposes enabled model IDs and provider mode |
| POST | `/v1/chat/completions` | Tenant key when configured | Text chat |
| GET | `/v1/usage` | Tenant key required | Own token totals, request counts and remaining quota |
| GET | `/v1/models` | Tenant key when configured | Enabled models |
| GET | `/healthz` | Public | Process liveness and build version |
| GET | `/readyz` | Public | Local readiness; fails during shutdown |
| GET | `/metrics` | Optional metrics key | Prometheus exposition |

## Chat requests

Send JSON to `POST /v1/chat/completions`.

| Field | Accepted value |
| --- | --- |
| `model` | An ID in `GATEWAY_MODELS` |
| `messages` | A nonempty array of messages |
| `messages[].role` | `system`, `user` or `assistant` |
| `messages[].content` | Text content |
| `stream` | Boolean, defaults to `false` |
| `max_tokens` | A nonnegative integer |
| `temperature` | A number between 0 and 2 |
| `stream_options.include_usage` | Boolean, requires `stream: true` |

The gateway rejects unknown fields. Tools, images, audio, multiple choices and the Responses API are not supported.

## Errors

Errors have the shape `{"error":{"message":"...","type":"..."}}`. API responses include an `X-Request-ID` header.

| HTTP status | Cause |
| --- | --- |
| `400` | Invalid request body, parameters or model |
| `401` | Missing or invalid bearer key |
| `408` | Request body read deadline |
| `413` | Request body larger than 1 MiB |
| `429` | Tenant request or concurrency limit |
| `502` | Failed or invalid upstream response |
| `504` | Upstream request deadline |

## Streaming

Set `stream` to `true` to receive server-sent events. Add `stream_options.include_usage` to receive a final usage event when the upstream supplies counts. Normal completion ends with `data: [DONE]`.

A stream can fail after HTTP headers have been sent. In that case the gateway emits an error event and closes without `[DONE]`. Clients must treat a missing sentinel as an incomplete response.

## Inspect tenant usage

```sh
curl http://localhost:8080/v1/usage \
  -H "Authorization: Bearer $TENANT_KEY"
```

The response contains only the authenticated tenant's data:

```json
{
  "tenant": "portfolio",
  "since": "2026-11-24T00:00:00Z",
  "totals": {
    "requests": 2,
    "rate_limited": 0,
    "completions": 2,
    "failed": 0,
    "canceled": 0,
    "usage_reported": 2,
    "prompt_tokens": 12,
    "completion_tokens": 30
  },
  "limits": {
    "requests_per_minute": 60,
    "requests_remaining": 58,
    "window_resets_at": "2026-11-24T00:01:00Z",
    "concurrency": 4,
    "in_flight": 0
  }
}
```

`requests` counts admitted API calls. Completion outcomes count valid chats that reached the provider. Token totals use the last reported usage snapshot once per chat, including interrupted streams if a snapshot arrived before the error.

`usage_reported` counts responses that included usage. Missing or null usage leaves token counters unchanged and is omitted from the completion response. An explicit report of zero tokens still counts as reported usage.

Counters reset on process restart and do not form a financial ledger. Anonymous demo mode returns `401` because it has no tenant account.
