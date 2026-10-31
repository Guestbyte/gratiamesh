# Gratia load testing

See `k6/gratia-load.js` (multi-scenario) and `k6/gratia-chat-write.js` (PG write without LLM).

```bash
export GRATIA_LOAD_API_KEY='sl_…'   # never commit
export GRATIA_BASE_URL='https://gratiamesh.com'
export GRATIA_LOAD_MAX_VU='100'     # default in script is 100

**Write-only benchmark:** `gratia-load-chat-write-only.js` (chat session + playground message, no LLM). See [`docs/BENCHMARK_VPS_OVH.md`](../../docs/BENCHMARK_VPS_OVH.md).
docker run --rm -i -e GRATIA_LOAD_API_KEY -e GRATIA_BASE_URL \
  -v "$(pwd)/deploy/bare/scripts/load/k6:/scripts" \
  grafana/k6 run /scripts/gratia-load.js
```

Chat message writes use `POST /api/v1/playground/sessions/{id}/messages` (not `/chat/.../messages`).
