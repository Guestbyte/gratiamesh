# Plan de prueba manual — Responses API + Playground

> **Cuándo usar:** tras desplegar en k3s-dev (`make dev`) con migraciones `00038`/`00039` aplicadas.  
> **Referencia:** [`PLAN_RESPONSES_API.md`](PLAN_RESPONSES_API.md) · OpenAPI: https://gratiamesh.local/docs

Hay **dos UIs de chat** distintas:

| UI | Ruta | API |
|----|------|-----|
| **LLM Playground** (tab en LLMs) | `/llms` → pestaña **Playground** | `POST /v1/responses` ✅ |
| **PlayGround sesiones** | `/playground` | `POST /api/v1/playground/sessions/{id}/run` (interno) |

Este plan valida **`/v1/responses`** (curl + tab Playground en LLMs) y la **regresión** de `/playground` (sesiones).

> **Importante:** la UI se sirve desde `go:embed` (`internal/static/web/dist/`). Tras cambiar `gratia-frontend/src/` o `public/lib/`, ejecutar `make frontend-embed` (requiere **Node ≥ 22.12**). Sin embed, el navegador puede seguir cargando JS antiguo con `/v1/chat/completions`.

---

## 0. Preparación (5 min)

```bash
cd deploy/k3s-dev
make dev                    # cluster + air
make seed                   # opcional: agente demo + LLM (requiere OPENROUTER_API_KEY en .env)
curl -fsSk https://gratiamesh.local/health   # status ok, bifrost ok, db ok
# Tras cambios en frontend (solo si tocaste src/):
# PATH="$HOME/.nvm/versions/node/v22.12.0/bin:$PATH" make frontend-embed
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

Requisito: agente habilitado (p. ej. `gratia-assistant`; legacy seed `chat-assistant`); modelo `agent:INDICATOR` o `INDICATOR` (legacy sin prefijo también resuelve).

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

## 5. LLM Playground UI (`/llms` → tab Playground)

| # | Acción | Esperado |
|---|--------|----------|
| 5.1 | Login → **LLMs** → pestaña **Playground** | Subtítulo `via POST /v1/responses` |
| 5.2 | DevTools → Network → enviar mensaje | `POST /v1/responses` **200** (no `/v1/chat/completions`) |
| 5.3 | Modelo seed `lfm-2.5-1.2b-instruct-free`, non-stream | Respuesta assistant en chat |
| 5.4 | Marcar **Streaming** → enviar mensaje | SSE `response.*`; texto en chat |
| 5.5 | Hard refresh (Ctrl+Shift+R) si no ves `/v1/responses` | JS embebido desactualizado → `make frontend-embed` |

Verificar request body: `{"model":"<llm.name>","input":"...","stream":false}` (+ `instructions` si hay system prompt).

---

## 6. Regresión PlayGround sesiones (`/playground`)

La UI de sesiones **sigue** en API interna; validar que no regresó.

| # | Acción | Esperado |
|---|--------|----------|
| 6.1 | Login → **Playground** → nueva sesión LLM | Mensaje assistant OK |
| 6.2 | Nueva sesión **agente** | Run OK, tokens en dashboard |
| 6.3 | Adjunto imagen (si agente vision) | Sin error 502 |
| 6.4 | Borrar sesión | Modal `gmConfirm`, sesión eliminada |
| 6.5 | **Chat** legacy `/v1/chat/completions` con mismo agent | Sigue **200** (compat) |

---

## 7. FinOps cruzado

| # | Acción | Esperado |
|---|--------|----------|
| 7.1 | Cuota user 500/día → mezclar tab LLM Playground + curl `/v1/responses` | Mismo pool; 403 cuando `used+estimated ≥ limit` |
| 7.2 | Cuota solo LLM | `subject=llm` en 403 Responses |
| 7.3 | Cuota agent | `subject=agent` en Responses agent path |
| 7.4 | Tras 403 | No nueva fila usage para el request bloqueado |

Settings → Default user token quota → Save. Repetir POST hasta 403.

---

## 8. Checklist de cierre

- [ ] 1.x Auth/OpenAPI OK  
- [ ] 2.x LLM Responses OK (+ cuota)  
- [ ] 3.x Agente nativo OK (+ GET/DELETE PG)  
- [ ] 4.x Multi-turn `previous_response_id` OK  
- [ ] 5.x LLM Playground `/llms` → `POST /v1/responses` en Network  
- [ ] 6.x PlayGround sesiones `/playground` regresión OK  
- [ ] 7.x FinOps mismo pool OK  

Anotar en issue/PR: modelo LLM, indicador agente, capturas Dashboard activity (`responses` / `responses_agent`).

---

## 9. Troubleshooting

| Síntoma | Causa probable |
|---------|----------------|
| Network muestra `/v1/chat/completions` en tab LLM Playground | `dist/` embebido viejo → `make frontend-embed` (Node ≥ 22.12) + hard refresh |
| `model not found` | Sin seed; crear LLM/agent en UI |
| `401 missing token` | Usar `Bearer sl_*` o cookie tras login |
| Bifrost 502 en LLM | LLM sin API key / provider caído |
| Agente 502 | LLM del agente mal configurado |
| `response not found` en GET `resp_*` | TTL 30d o borrado; user distinto |
| Health `storage unavailable` | SeaweedFS arrancando; reintentar en 1 min |
| `make seed` falla SSL | Instalar CA mkcert (`make mkcert-install`) o seed vía `http://localhost:8080` con port-forward |
