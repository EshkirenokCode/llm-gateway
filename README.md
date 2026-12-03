# llm-gateway

[![CI](https://github.com/EshkirenokCode/llm-gateway/actions/workflows/ci.yml/badge.svg)](https://github.com/EshkirenokCode/llm-gateway/actions/workflows/ci.yml)

A Go gateway for text chat APIs. Each application gets its own bearer key and request limits. The gateway forwards JSON or streamed responses, records reported token usage, and exports Prometheus metrics.

The binary includes a browser playground. A local mock lets you run it without provider credentials.

## Run locally

Requires Go 1.27.4 or newer.

```sh
go run ./cmd/gateway
```

Open http://localhost:8080. The default `mock` provider echoes your message without calling an external service.

```sh
curl http://localhost:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"demo-model","messages":[{"role":"user","content":"hello"}]}'
```

Add `"stream": true` for SSE. The playground supports both response modes, cancellation, and a JSON view of the last request. It keeps the tenant key and conversation in page memory.

<img src="docs/playground.jpg" alt="Chat playground with a completed request and request statistics" width="960">

## Connect a provider

Set `GATEWAY_PROVIDER=compatible`, the upstream base URL, enabled model IDs and tenant credentials. Upstream keys stay on the server. See [configuration](docs/configuration.md) for a complete example and all environment variables.

The API supports string-content messages with `system`, `user` and `assistant` roles. It does not support tools, images, audio, multiple choices or the Responses API. [API reference](docs/api.md) describes request parameters, errors, streaming and tenant usage.

## Run with monitoring

```sh
docker compose -f deploy/docker-compose.yml up -d --build
```

| Service | Address |
| --- | --- |
| Gateway and playground | http://localhost:8080 |
| Prometheus | http://localhost:9090 |
| Grafana | http://localhost:3000 |

Compose starts the mock provider and provisions the Grafana dashboard. Its demo login is `admin` / `admin`. All published ports bind to loopback.

Stop the stack with `docker compose -f deploy/docker-compose.yml down`. Add `-v` to discard monitoring data.

## Request handling

A request passes through tenant authentication, request and concurrency limits, validation and the model allowlist before reaching the provider. Each request makes one upstream attempt. The gateway does not retry a call that may already have been billed.

Disconnecting a client cancels the upstream call. Deadlines and size limits bound request bodies, upstream JSON and stream events. Tenant keys, prompts and responses are excluded from logs.

Token totals and request limits are process-local and reset on restart. They are not durable billing records or shared quotas across replicas. [Operations](docs/operations.md) covers deployment, metrics and shutdown behavior.

## Development

```sh
make test       # Go tests with the race detector
make test-web   # browser stream parser tests, requires Node.js 22+
make lint       # go vet
make vuln       # vulnerability scan, requires network access
make build      # bin/gateway
make docker     # non-root runtime image
```

Tests use local HTTP servers to check upstream errors, cancellation, deadlines and stream parsing. CI also builds the container and checks its HTTP endpoints. See [local checks](docs/demo.md) for manual verification.

The code is split between `cmd/gateway` for startup and shutdown, `internal/proxy` for HTTP and tenant controls, `internal/providers` for upstream adapters, and `internal/telemetry` for metrics. `internal/config` validates startup settings.

## License

[Apache-2.0](LICENSE).
