# Local checks

Start the mock provider:

```sh
go run ./cmd/gateway
```

Open http://localhost:8080 and send a message. The mock echoes the last user message. The page shows the response, request ID, elapsed time and estimated token usage. Disable streaming to check the JSON response path.

The same request works without the browser:

```sh
curl http://localhost:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"demo-model","messages":[{"role":"user","content":"hello"}]}'
```

Add `"stream":true` to receive SSE events. A completed stream ends with `data: [DONE]`. A request for a model outside `GATEWAY_MODELS` returns `400`.

For monitoring, start the Compose stack from the README and send a few requests. Open Grafana's LLM Gateway dashboard to check request counts and token metrics. For an automated container check, run `python3 tests/container_smoke.py` against a running mock gateway.

To test a real model, set the upstream URL, model ID and tenant key as described in the README. Use the tenant key in the playground, keeping the upstream key on the server.
