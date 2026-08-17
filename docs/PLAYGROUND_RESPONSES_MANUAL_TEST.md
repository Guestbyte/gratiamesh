# Plan de prueba manual — Responses API + Playground

> **Cuándo usar:** tras desplegar en k3s-dev (`make dev`) con migraciones `00038`/`00039` aplicadas.  
> **Referencia:** [`PLAN_RESPONSES_API.md`](PLAN_RESPONSES_API.md) · OpenAPI: https://gratiamesh.local/docs

El **Playground UI** sigue usando `POST /api/v1/playground/sessions/{id}/run` (chat interno). Este plan valida **`/v1/responses`** (API externa) y la **regresión del Playground** en paralelo.

---

## 0. Preparación (5 min)

```bash
cd deploy/k3s-dev
make dev                    # cluster + air
make seed                   # opcional: agente demo + LLM (requiere OPENROUTER_API_KEY en .env)
curl -fsSk https://gratiamesh.local/health   # status ok, bifrost ok, db ok
```

Credenciales seed: `root` / `root` (rotar en prod).

Obtener API key programática (recomendado para `/v1/*`):

1. Login UI → https://gratiamesh.local/login  
2. **Users** → usuario `root` → copiar/regenerar API key (`sl_...`).

Exportar:

```bash
export GM=https://gratiamesh.local
export KEY='sl_...'   # o usar cookie JWT vía navegador
```

---

## 1. Auth y rutas básicas

| # | Acción | Esperado |
|---|--------|----------|
| 1.1 | `POST /v1/responses` sin `Authorization` | **401** |
| 1.2 | `GET /openapi.json` → buscar `createResponse` | Rutas `/v1/responses`, `/v1/conversations` |
| 1.3 | Swagger https://gratiamesh.local/docs | Sección **Responses** visible |

```bash
curl -sk -o /dev/null -w '%{http_code}\n' -X POST "$GM/v1/responses" \
  -H 'Content-Type: application/json' -d '{"model":"x","input":"hi"}'
# → 401
```

---

## 2. LLM passthrough (W1)

Requisito: al menos un LLM en **LLMs** con API key y `enabled=true` (o `make seed`).

| # | Acción | Esperado |
|---|--------|----------|
| 2.1 | Non-stream LLM | **200**, `object: response`, `usage.input_tokens` ≥ 0 |
| 2.2 | Stream LLM | SSE `response.completed` con usage |
| 2.3 | GET respuesta Bifrost (id no `resp_`) | Passthrough 200 o 404 coherente |
| 2.4 | Cuota user baja (Settings) | **403** `token_quota_exceeded` tras varios POST |

```bash
curl -sk "$GM/v1/responses" \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"model":"NOMBRE_LLM","input":"Di hola en una palabra","max_output_tokens":32}'
```

Verificar en **Metrics** / **Dashboard activity**: fila `source=responses`, `operation=chat`.

---

## 3. Agente nativo (W2)

Requisito: agente habilitado; modelo `agent:INDICADOR` o `INDICADOR` (legacy sin prefijo también resuelve).

| # | Acción | Esperado |
|---|--------|----------|
| 3.1 | `POST` agent non-stream | **200**, `id` prefix `resp_`, `output[]` con `message` |
| 3.2 | `GET /v1/responses/{resp_...}` | JSON desde PG (mismo output) |
| 3.3 | `DELETE /v1/responses/{resp_...}` | `deleted: true`; GET posterior 404 |
| 3.4 | Body con `tools: [...]` | **400** (tools vienen del agente, no del body) |
| 3.5 | Agente con `require_rag_citation` sin hits | **422** (paridad chat) |
| 3.6 | Agente con `spend_cap` bajo en run largo | Abort por supervisor (no confundir con 403 cuota) |

```bash
curl -sk "$GM/v1/responses" \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"model":"agent:INDICADOR","input":"ping","max_output_tokens":256}'
```

Activity: `source=responses_agent`, `agent_id` poblado.

---

## 4. Multi-turn (W3)

| # | Acción | Esperado |
|---|--------|----------|
| 4.1 | Turn 1 agent → guardar `id` (`resp_...`) | 200 |
| 4.2 | Turn 2 mismo agent + `previous_response_id` | Respuesta usa contexto (menciona dato del turn 1) |
| 4.3 | Turn 2 otro agent | **400** model mismatch |
| 4.4 | `POST /v1/conversations` → `conv_...` | 200 |
| 4.5 | `POST /v1/responses` + `"conversation":"conv_..."` | Items append; multi-turn coherente |

```bash
R1=$(curl -sk "$GM/v1/responses" -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"model":"agent:INDICADOR","input":"Mi color favorito es azul."}' | jq -r .id)

curl -sk "$GM/v1/responses" -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d "{\"model\":\"agent:INDICADOR\",\"input\":\"¿Cuál es mi color favorito?\",\"previous_response_id\":\"$R1\"}"
```

---

## 5. Regresión Playground (UI)

El Playground **no llama** `/v1/responses` todavía; validar que no regresó chat interno.

| # | Acción | Esperado |
|---|--------|----------|
| 5.1 | Login → **Playground** → nueva sesión LLM | Mensaje assistant OK |
| 5.2 | Nueva sesión **agente** | Run OK, tokens en dashboard |
| 5.3 | Adjunto imagen (si agente vision) | Sin error 502 |
| 5.4 | Borrar sesión | Modal `sofiaConfirm`, sesión eliminada |
| 5.5 | **Chat** legacy `/v1/chat/completions` con mismo agent | Sigue **200** (compat) |

---

## 6. FinOps cruzado

| # | Acción | Esperado |
|---|--------|----------|
| 6.1 | Cuota user 500/día → mezclar Playground + `/v1/responses` | Mismo pool; 403 cuando `used+estimated ≥ limit` |
| 6.2 | Cuota solo LLM | `subject=llm` en 403 Responses |
| 6.3 | Cuota agent | `subject=agent` en Responses agent path |
| 6.4 | Tras 403 | No nueva fila usage para el request bloqueado |

Settings → Default user token quota → Save. Repetir POST hasta 403.

---

## 7. Checklist de cierre

- [ ] 1.x Auth/OpenAPI OK  
- [ ] 2.x LLM Responses OK (+ cuota)  
- [ ] 3.x Agente nativo OK (+ GET/DELETE PG)  
- [ ] 4.x Multi-turn `previous_response_id` OK  
- [ ] 5.x Playground regresión OK  
- [ ] 6.x FinOps mismo pool OK  

Anotar en issue/PR: modelo LLM, indicador agente, capturas Dashboard activity (`responses` / `responses_agent`).

---

## 8. Troubleshooting

| Síntoma | Causa probable |
|---------|----------------|
| `model not found` | Sin seed; crear LLM/agent en UI |
| `401 missing token` | Usar `Bearer sl_*` o cookie tras login |
| Bifrost 502 en LLM | LLM sin API key / provider caído |
| Agente 502 | LLM del agente mal configurado |
| `response not found` en GET `resp_*` | TTL 30d o borrado; user distinto |
| Health `storage unavailable` | SeaweedFS arrancando; reintentar en 1 min |
