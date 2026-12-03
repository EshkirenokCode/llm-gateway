# Configuration

The gateway reads environment variables once at startup. It does not load `.env` files. Invalid settings prevent startup.

## Environment variables

| Variable | Default | Meaning |
| --- | --- | --- |
| `GATEWAY_PROVIDER` | `mock` | `mock` or `compatible` |
| `GATEWAY_UPSTREAM_URL` | empty | Compatible API base URL |
| `GATEWAY_UPSTREAM_KEY` | empty | Upstream bearer credential, if needed |
| `GATEWAY_MODELS` | `demo-model` | Comma-separated model allowlist |
| `GATEWAY_TENANTS` | empty | JSON array of `{name,key,rpm,concurrency}` |
| `GATEWAY_METRICS_KEY` | empty | Optional bearer key for `/metrics` |
| `GATEWAY_HTTP_ADDR` | `:8080` | Listen address |
| `GATEWAY_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `GATEWAY_REQUEST_TIMEOUT` | `60s` | Total API deadline, including streaming |
| `GATEWAY_READ_HEADER_TIMEOUT` | `10s` | Header read deadline |
| `GATEWAY_SHUTDOWN_TIMEOUT` | `15s` | Drain deadline |

## Tenant limits

Each tenant needs a unique name and key. Keys must contain at least 24 printable ASCII characters without whitespace. Both `rpm` and `concurrency` must be positive.

Admitted chat and model-list requests consume the minute allowance, including chat requests that fail validation. A full minute allowance returns `429` with the remaining window in `Retry-After`. A full concurrency limit returns `429` with a one-second retry interval.

The minute window starts with the tenant's first request. Limits apply to one process and reset on restart. `/v1/usage` requires a valid tenant key but consumes no quota, so it remains available while the tenant is blocked.

## Connect an upstream

Set the API base URL, including its prefix. The example below connects to a local model server that implements `/v1/chat/completions`. Replace the model ID with one that server has installed.

```sh
export GATEWAY_PROVIDER=compatible
export GATEWAY_UPSTREAM_URL=http://127.0.0.1:11434/v1
export GATEWAY_MODELS=your-installed-model
# Generate the gateway tenant key; keep the output private.
export TENANT_KEY="$(openssl rand -hex 32)"
export GATEWAY_TENANTS="[{\"name\":\"portfolio\",\"key\":\"$TENANT_KEY\",\"rpm\":60,\"concurrency\":4}]"
# If the upstream requires authentication:
# export GATEWAY_UPSTREAM_KEY=...
go run ./cmd/gateway
```

Enter `TENANT_KEY` in the playground or pass it as a bearer token in your client. The upstream key stays on the server. Compatible mode refuses to start without tenant credentials.

Compose starts the mock provider. To connect a live upstream, pass the upstream and tenant variables in `gateway.environment`; `127.0.0.1` inside its container refers to that container, not the host.
