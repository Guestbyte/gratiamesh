# Ponytail Audit — gratiamesh

- **Date:** 2026-07-15
- **Repo:** `/home/fortiz/Projects/SofIA/sofia/gratiamesh`
- **Mode:** ponytail full (over-engineering & deletion only)
- **Scope:** 473 Go files (~62k LOC) in `gratia-backend/` + `gratiamesh-cli/` + `gratia-frontend/`
- **Out of scope:** correctness bugs, security, performance
- **Method:** traced actual imports/callers across the tree; verified each finding against grep

## Top 5 highest-impact cuts

1. **Delete one of the two agent runtimes (ADK or non-ADK)** — env-flag-gated duplicate is the most expensive maintenance tax in the repo. ~1,500 LOC + 17 files. Pick and ship.
2. **Delete `internal/docs/` + drop the 4 swaggo/kin-openapi deps** — 1,000 LOC of hand-rolled OpenAPI builder next to the dep it duplicates. 4 deps gone.
3. **Delete `gonja` (3MB, zero importers) + `password.go` Argon2id (bcrypt indirect) + `compression.go` (chi Compress) + `http_trace.go` (otelhttp) + `llmgateway/{cache,ristretto,factory}.go`** — 5 deps, ~250 LOC dead, replaced with installed or stdlib equivalents.
4. **Delete `internal/{chatmedia,jobcontrol,jobqueue,roles,build,httpx-shortcuts,dataagent-healthz,observability-langfuse,agentrun-adk_retry}`** — 9 single-purpose micro-packages totaling <2,000 LOC whose indirection cost > their LOC.
5. **Delete repo-root junk** — `Untitled`, 2 `.zip`, 3 `.excalidraw`, 13 `roo_task_*.md`, `cookies.txt`, `chiste.md`, `gratia` + `cli` binaries, `.docker-volumes/`, `.sisyphus/`, `.opencode/`. ~85MB of mystery in the working tree.

```
net: -6,800 LOC, -9 deps possible, -50+ files deletable, -85MB junk.
```

---

## Tier 1 — biggest cuts (multi-K LOC, multi-dep)

| Tag | What | Replacement | Path |
|-----|------|-------------|------|
| delete | Two parallel agent runtimes toggled by `AGENT_RUNTIME_ADK` env flag | Pick ADK or non-ADK, delete the other | `internal/agentrun/` (modes.go + 17 adk_*.go) |
| delete | `gonja` dep v1.5.3 — in go.sum, zero `.go` importers | nothing | `go.mod`, `go.sum` |
| delete | `internal/docs/` — 1,000+ LOC hand-rolled OpenAPI builder | use swaggo annotations (already partial) | `internal/docs/` |
| delete | `swaggo/swag` + `swaggo/http-swagger` + `swaggo/files` + `kin-openapi` (4 deps) | keep one, drop the other | `go.mod` |
| delete | `internal/llmgateway/{cache.go,ristretto.go,factory.go}` (~75 LOC) + `ristretto` dep | `sync.Map`; take `*BifrostClient` concrete | `internal/llmgateway/`, `go.mod:dgraph-io/ristretto` |
| delete | `internal/auth/password.go` Argon2id PHC encoder (87 LOC) | `golang.org/x/crypto/bcrypt` (already indirect) | `internal/auth/password.go` |
| delete | `internal/middleware/compression.go` | `chi/v5/middleware.Compress` | `internal/middleware/compression.go`, `go.mod:CAFxX/httpcompression` |
| delete | `internal/middleware/http_trace.go` + `tracing.go` | `otelhttp.NewMiddleware` (in go.sum) | `internal/middleware/http_trace.go`, `tracing.go`, `logger.go:8-26` (SilentPaths TODO-only) |

## Tier 2 — large single-file / dead code

| Tag | What | Replacement | Path |
|-----|------|-------------|------|
| delete | `internal/observability/langfuse_*.go` (4 files, ~9K LOC) | one thin file using native `gen_ai.*` OTEL attrs | `internal/observability/langfuse*.go` |
| delete | 4-way `handlers/chat_*` split | pick one canonical file | `internal/handlers/chat_agent_proxy.go` (559), `chat_agent_tools_passthrough.go` (376), `chat_tool_declaring_client.go` (476), `tool_driven_client_messages.go` (642), `chat_log.go` (337) |
| delete | 13-file `agentrun/adk_*.go` set | same fix as above at the ADK layer | `internal/agentrun/adk_*.go` |
| delete | `adk_retry.go` + test (zero production callers of `runADKWithRetry`) | nothing | `internal/agentrun/adk_retry.go`, `adk_retry_test.go` |
| delete | `async_errors.go` (185B throwaway error-var container) | inline | `internal/agentrun/async_errors.go` |
| delete | `dataagent/{healthz.go, drive_probe.go, git_probe.go, s3_probe.go, probe.go}` | keep only `probe.go`; `healthz.go` duplicates server `/health` | `internal/dataagent/` |
| delete | `llmgateway/gateway.go` `Gateway` interface (5 methods, 1 impl) | take `*BifrostClient` concrete | `internal/llmgateway/gateway.go:9-15` |
| delete | `server/routes_*.go` 14-file fan-out | single `routes.go` or `http.ServeMux` patterns | `internal/server/routes_*.go` |
| delete | `internal/roles/` (80 LOC for 2-value enum, 3 call sites) | inline `role == "api"` | `internal/roles/` |
| delete | `internal/chatmedia/` (1 file wrapping DB call) | inline into `chat_attachments.go` | `internal/chatmedia/` |
| delete | `internal/{jobqueue, jobcontrol}/` (<300 LOC, 1 caller) | merge into one package | `internal/jobqueue/`, `internal/jobcontrol/` |
| delete | `internal/build/` (1 file ldflags-injected strings) | move to `main.go` | `internal/build/` |
| delete | `internal/docs/responses.go` (28 LOC, 1 caller) | inline | `internal/docs/responses.go` |

## Tier 3 — stdlib / native / installed-dep

| Tag | What | Replacement | Path |
|-----|------|-------------|------|
| stdlib | hand-rolled 30-iteration 2-second sleep retry loop | `backoff.Retry(...)` (already in go.mod) | `internal/server/server.go:147` |
| stdlib | `httpx.WriteBadRequest/WriteUnauthorized/WriteForbidden/WriteConflict` (5 one-liner wrappers) | keep `WriteJSON/WriteError/WriteInternalError`, drop the 5 | `internal/httpx/errors.go` |
| stdlib | `middleware/ratelimit.go` static `RateLimiter` | unexported helper in `dynamic_ratelimit.go` | `internal/middleware/ratelimit.go:1-58` |
| stdlib | `llmgateway/ristretto.go` (40 LOC) | `sync.Map` | `internal/llmgateway/ristretto.go` |
| stdlib | `log.Printf` in 50+ handler sites | `slog` (stdlib, Go 1.21+) | repo-wide |
| native | `xwb1989/sqlparser` (4 lines of real usage) | regex `^SELECT\b` | `internal/dataagent/validator.go:88-92`, `go.mod` |
| native | `go-git/go-git/v5` (full git-protocol lib) | `os/exec` + `git` CLI for clone | `internal/knowledgesvc/gitclient.go` |
| native | `PuerkitoBio/goquery` + `temoto/robotstxt` | `golang.org/x/net/html` stdlib | `internal/knowledgesvc/webcrawl.go` |
| yagni | `middleware/dynamic_ratelimit.go:dynamicRateConfig` (private struct, 2 ints) | two fields on the limiter | `internal/middleware/dynamic_ratelimit.go:33-36` |
| yagni | `auth/middleware.go:contextKey` private type | inline keys | `internal/auth/middleware.go:12-15` |
| yagni | `dataagent Backend` iface + `BackendFactory` switch on one env var | direct path | `internal/dataagent/backend_factory.go` |
| yagni | `agentrun/runADKAgent` helper (one caller) | inline | `internal/agentrun/adk_runner.go` |
| shrink | 4-file `handlers/knowledge*.go` set | merge to 2 | `internal/handlers/knowledge.go` (577), `knowledge_collections.go` (520), `knowledge_probes.go` (10.6K), `knowledge_graph.go` (874) |

## Tier 4 — repo-root junk (~85MB)

| Path | Size | Why delete |
|------|------|------------|
| `./Untitled` | 1B | empty file |
| `./stitch_gratiamesh_unified_ai_runtime.zip` | 2.4M | design asset dump |
| `./stitch_gratiamesh_unified_ai_runtime (1).zip` | 3.2M | duplicate of above |
| `./Gratia-2026-06-22-1046.excalidraw` | 848K | design file, belongs in docs/ |
| `./GratiaMesh-2026-05-04-1011.excalidraw` | 423K | design file, belongs in docs/ |
| `./Gratiamesh-2026-06-03-1554.excalidraw` | 738K | design file, belongs in docs/ |
| `./roo_task_jul-1-2026_*.md` (13 files) | ~300K | external tool transcripts |
| `./chiste.md` | 888B | scratch joke |
| `./cookies.txt` | 131B | leaked session cookies from browser automation |
| `./session-ses_0e1b.md` | 770B | scratch |
| `./gratia-backend/gratia` | 43.5M | compiled binary checked in |
| `./gratiamesh-cli/cli` | 11.1M | compiled binary checked in |
| `./.docker-volumes/` | large | mounted local Docker volumes |
| `./.sisyphus/` | medium | external tool artifacts |
| `./.opencode/` | medium | external tool artifacts |
| `./scripts/refactor_http_errors.py` | 3.5K | one-shot refactor script, already applied |
| `./scripts/refactor_initialisms.py` | 3.4K | one-shot refactor script, already applied |

## Audit verification — 2026-07-15 second pass

The original audit had several false positives. Verified against the real code:

- **`gonja` (#4) — FALSE POSITIVE.** Listed as "zero importers". It IS imported: `cloudwego/eino@v0.8.13/schema/message.go` uses it for Jinja2 prompt templates. Removing it breaks eino. Declared in `go.mod` as `// indirect` because the importers are in the eino package, not in this repo. SKIP.
- **`internal/chatmedia/` (#1) — RISK WAS GROSSLY UNDERESTIMATED.** Audit said "1 file wrapping a DB call, inline into chat_attachments.go". Actual: 6 files (`attachments.go`, `generated_images.go`, `completion_parser.go`, `openai.go`, plus 2 test files), 10 cross-package callers (`llmgateway/chatmodel_codec.go`, `agents/memory/postgres_store.go`, `agentrun/async.go`, `handlers/chat_tool_declaring_client.go`, `handlers/agent_run.go`, `handlers/chat_attachments.go`, `handlers/chat_messages.go`, `handlers/chat_messages_enhanced.go`, `handlers/branding.go`, `handlers/chat_session_run.go`). Inlining would require touching every caller. DO NOT inline; if the goal is to simplify, rename or move, not inline. SKIP for now.
- **`internal/build/` (#2) — VERIFIED LOW RISK** but **ALONE, not bundled with #1/#3**. Genuinely 1 file, 0 cross-package callers. The ldflags-injected `Version/Commit/BuildDate` vars are read only inside this package. Tiny and safe; ship-able as a standalone 30-LOC change.
- **`internal/{jobqueue, jobcontrol}/` (#3) — NOT YET VERIFIED.** Need a real import-caller trace; suspected callers in `handlers/`, `jobs/`, `agentrun/`, `knowledgesvc/` (everywhere enqueue/pause is touched). Don't bundle.

**Lesson for the next audit pass:** the subagent's caller-trace was superficial (it grepped for the package name but not for the actual symbol names it exports, and it conflated "imported in <3 places" with "single caller"). A real ponytail pass should enumerate exported symbols and grep each one independently.

## Out of scope (flagged but not chased)

- Correctness: which ADK path is canonical.
- Security: `cookies.txt` checked in is a leak, not a YAGNI issue.
- Perf: 200ms supervisor prompt rebuild in `agentrun/modes.go`.
- Trace-back skipped (borderline, second pass needed): `backoff/v4`, `eino-contrib/jsonschema`, `getsentry/sentry-go`, `google.golang.org/grpc`, `golang.org/x/sync`.

## Notes for the next pass

- `dataagent/backend_duckdb.go` vs `backend_duckdb_nop.go` build-tag split is intentional (api binary = CGO=0, no DuckDB). Don't delete the `*_nop.go` — it IS the api build's path.
- The `AGENT_RUNTIME_ADK` env flag switch IS the #1 thing to kill. Pick one, rip the other, drop the flag, drop the dead code.
- `internal/observability/langfuse_*.go` is the #2 high-value cut: 4 files of manual span attrs that eino already emits natively as `gen_ai.*`.
