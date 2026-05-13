# Estado Actual del POC — GratiaMesh v2

> Última actualización: 2026-05-13
> Post-T8: BifrostChatModel implementado, agentes conectados a LLM real

## TL;DR

- **Compila**: ✅ `go build ./...` limpio
- **Tests**: ✅ 32 tests en 7 paquetes, todo PASS
- **Stack levantado**: ✅ 4 contenedores (`make dev`)
- **Auth funcional**: ✅ Login con cookie JWT
- **Chat completions raw**: ✅ Proxy a Bifrost con streaming SSE
- **Agents CRUD**: ✅ Crear, listar, actualizar, eliminar
- **Agent run con LLM**: ⚠️ Funciona si el agente tiene `llm_id` válido en `gratia.llms`
- **LLM management**: ❌ **NO hay handlers REST** para `/api/v1/llm/*` (tabla existe, sqlc generado, pero sin HTTP)
- **RAG / Knowledge search**: ❌ Stub — retriever existe pero no hay embeddings reales
- **River workers**: ❌ Stub — workers definidos pero sin River client real

---

## Stack Operativo

```
Servicio          Puerto    Estado
─────────────────────────────────────────
gratiamesh        :8080     ✅ UP (Go binary + Astro UI embebida)
bifrost           :8082     ✅ UP (LLM Gateway, PG ConfigStore)
gratia-db (PG17)  :5432     ✅ UP (pgvector, pg_trgm, pgcrypto)
tika              :9998     ✅ UP (extracción documentos)
```

Levantar: `cd v2 && make dev`

---

## Qué SÍ puedes probar manualmente HOY

### 1. Auth
```bash
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"root","password":"root"}' \
  -c cookies.txt
```

### 2. Providers y Keys en Bifrost (proxy directo)
```bash
# Listar providers
curl http://localhost:8080/v1/providers -b cookies.txt

# Crear provider custom (ej. openrouter)
curl -X POST http://localhost:8080/v1/providers \
  -b cookies.txt -H "Content-Type: application/json" \
  -d '{"provider":"openrouter"}'

# Crear key para el provider
curl -X POST http://localhost:8080/v1/providers/openrouter/keys \
  -b cookies.txt -H "Content-Type: application/json" \
  -d '{
    "id":"d4cc19b3-514c-4bc2-a33c-4f99931fe11d",
    "name":"key",
    "value":{"value":"sk-or-...","env_var":"","from_env":false},
    "models":["*"], "enabled":true
  }'

# Listar modelos disponibles
curl http://localhost:8080/v1/models -b cookies.txt
```

### 3. Chat completions (raw proxy a Bifrost)
```bash
# Non-streaming
curl -X POST http://localhost:8080/raw/v1/chat/completions \
  -b cookies.txt -H "Content-Type: application/json" \
  -d '{
    "model": "openrouter/google/gemini-3.1-flash-lite",
    "stream": false,
    "messages": [{"role": "user", "content": "dime un chiste"}]
  }'

# Streaming SSE
curl -X POST http://localhost:8080/raw/v1/chat/completions \
  -b cookies.txt -H "Content-Type: application/json" \
  -d '{
    "model": "openrouter/google/gemini-3.1-flash-lite",
    "stream": true,
    "messages": [{"role": "user", "content": "cuenta hasta 5"}]
  }'
```

### 4. Agents CRUD
```bash
# Crear agente
curl -X POST http://localhost:8080/api/v1/agents \
  -b cookies.txt -H "Content-Type: application/json" \
  -d '{
    "indicator": "assistant-1",
    "name": "Asistente",
    "agent_type": "simple_chat",
    "system_prompt": "Eres un asistente útil.",
    "enabled": true,
    "chat_memory_limit": 20
  }'

# Listar
curl http://localhost:8080/api/v1/agents -b cookies.txt

# Ejecutar (nota: necesita llm_id configurado para responder con LLM real)
curl -X POST http://localhost:8080/api/v1/agents/<id>/run \
  -b cookies.txt -H "Content-Type: application/json" \
  -d '{"message": "hola"}'
```

### 5. Chat sessions
```bash
# Crear sesión (necesitas agent_id válido)
curl -X POST http://localhost:8080/api/v1/chat/sessions \
  -b cookies.txt -H "Content-Type: application/json" \
  -d '{"agent_id": "<agent-uuid>"}'

# Listar mensajes
curl http://localhost:8080/api/v1/chat/sessions/<session-id>/messages -b cookies.txt
```

### 6. Knowledge upload
```bash
curl -X POST http://localhost:8080/api/v1/knowledge/upload \
  -b cookies.txt -F "file=@documento.pdf"
```

---

## Qué NO puedes probar todavía

| Feature | Razón | Workaround |
|---------|-------|------------|
| **CRUD LLMs en GratiaMesh** | No existen handlers HTTP para `/api/v1/llm/*` | Gestionar providers/keys directamente en Bifrost vía `/v1/providers/*` |
| **Agent run con LLM real** | El handler de agents usa `llm_provider_id` (deprecado) en lugar de `llm_id` | Configurar provider en Bifrost y usar `/raw/v1/chat/completions` directo |
| **RAG / búsqueda en knowledge** | No hay embedder conectado a Bifrost para generar embeddings | N/A |
| **Reconciliación automática** | Falta River client real | N/A |
| **Streaming en agent run** | El handler `RunAgent` tiene soporte básico pero no está integrado con eino Stream | Usar `/raw/v1/chat/completions` con `stream: true` |

---

## Endpoints Registrados (OpenAPI en `/openapi.json`)

### Sin auth
- `GET /health`, `/api/v1/version`, `/api/v1/ready`
- `GET /openapi.json`, `/docs`

### Auth
- `POST /api/v1/auth/register`, `/api/v1/auth/login`, `/api/v1/auth/logout`
- `GET /api/v1/auth/me`

### Users
- `GET /api/v1/users`, `/api/v1/users/{id}`
- `PUT /api/v1/users/{id}`, `DELETE /api/v1/users/{id}`

### Agents
- `GET /api/v1/agents`, `POST /api/v1/agents`
- `GET /api/v1/agents/{id}`, `PUT /api/v1/agents/{id}`, `DELETE /api/v1/agents/{id}`
- `POST /api/v1/agents/{id}/run`

### Chat
- `GET /api/v1/chat/sessions`, `POST /api/v1/chat/sessions`
- `GET /api/v1/chat/sessions/{id}`, `PATCH /api/v1/chat/sessions/{id}`, `DELETE /api/v1/chat/sessions/{id}`
- `GET /api/v1/chat/sessions/{id}/messages`, `POST /api/v1/chat/sessions/{id}/messages`

### Knowledge
- `GET /api/v1/knowledge`, `POST /api/v1/knowledge`
- `GET /api/v1/knowledge/{id}`, `PUT /api/v1/knowledge/{id}`, `DELETE /api/v1/knowledge/{id}`
- `POST /api/v1/knowledge/upload`, `POST /api/v1/knowledge/{id}/reindex`

### Datasources
- `GET /api/v1/datasources`, `POST /api/v1/datasources`
- `GET /api/v1/datasources/{id}`, `PUT /api/v1/datasources/{id}`, `DELETE /api/v1/datasources/{id}`

### Admin / DLQ
- `GET /api/v1/admin/dlq`, `GET /api/v1/admin/dlq/{id}`
- `POST /api/v1/admin/dlq/{id}/retry`, `DELETE /api/v1/admin/dlq/{id}`

### Bifrost Proxy
- `GET /v1/models`, `/v1/models/base`
- `GET /v1/providers`, `POST /v1/providers`, `GET /v1/providers/{name}`, `PUT /v1/providers/{name}`, `DELETE /v1/providers/{name}`
- `GET /v1/providers/keys`, `GET/POST/PUT/DELETE /v1/providers/{provider}/keys/{key_id}`
- `POST /raw/v1/chat/completions`, `POST /v1/chat/completions`

### System
- `GET /metrics`

---

## Tests

```bash
cd v2 && make test          # 32 tests, 7 paquetes, todo PASS
cd v2 && make test-db       # 4 tests de DB
cd v2 && make test-llmgateway  # 18 tests (9 gateway + 9 chatmodel)
```

## Próximas tareas críticas

1. **T6-completo**: Implementar handlers `/api/v1/llm/*` (CRUD LLMs en gratia)
2. **Conectar agent run**: Que `POST /api/v1/agents/{id}/run` use `llm_id` → `BifrostChatModel` real
3. **T15**: River client real + workers operativos
4. **T10+T11**: Embeddings end-to-end (embedder → Bifrost → pgvector → RRF retriever)

---

## Notas técnicas

- `agents.llm_provider_id` está deprecado en favor de `agents.llm_id` (referencia a `gratia.llms`). Los handlers de agents aún usan `llm_provider_id` en request/response.
- Para chat completions funcional, configura un provider + key en Bifrost vía `/v1/providers/*` y usa `/raw/v1/chat/completions`.
- El admin por defecto es `root` / `root`.
- El boundary `internal/agents/` no importa persistencia (verificado por test).
