# Guion de prueba manual — Reasoning effort (LLM + Agent)

> **Cuándo usar:** tras desplegar k3s-dev con migración `00053` aplicada y frontend embebido.  
> **Plan:** [`PLAN_REASONING_EFFORT.md`](PLAN_REASONING_EFFORT.md)  
> **Precedencia:** **agente > LLM > omit** · `NULL ≠ none` · body con `reasoning` gana

---

## 0. Preparación

```bash
cd deploy/k3s-dev
make dev
# Si el seed aún no tiene reasoning_effort en filas viejas, re-seed o editar en UI.
make seed   # opcional; requiere OPENROUTER_API_KEY

curl -fsSk https://gratiamesh.local/health
# Tras cambios UI: PATH="$HOME/.nvm/versions/node/v22.12.0/bin:$PATH" make -C ../.. frontend-embed
```

Login: https://gratiamesh.local/login · `root` / `root`

API key (`sl_...`): Users → root → regenerar/copiar.

```bash
export GM=https://gratiamesh.local
export GM_KEY='sl_...'   # pegar API key
```

Modelos útiles del seed (OpenRouter, con `reasoning`): `gemini-2.5-flash-lite`, `deepseek-v4-flash`, `kimi-k2.6`.

Prompt fijo para comparar effort (copiar tal cual):

```
Resuelve paso a paso: un tren va a 60 mph durante 2.5 horas. ¿Qué distancia recorre? Explica el razonamiento.
```

---

## 1. UI — ficha modelo

| # | Paso | Esperado | ☐ |
|---|------|----------|---|
| 1.1 | Abrir `/admin/build/models` → New / Edit un LLM (type=llm) | Select **Reasoning effort** visible (junto a Temperature) | |
| 1.2 | Type = embeddings | Select reasoning **oculto** | |
| 1.3 | LLM chat: effort = `medium` → Save | Guarda sin error; al reabrir el edit, valor = `medium` | |
| 1.4 | Effort vacío (Default provider) → Save → reabrir | Campo vacío (NULL en DB) | |

API check opcional:

```bash
curl -fsSk -H "Authorization: Bearer $GM_KEY" "$GM/api/v1/llm" \
  | jq '.[] | select(.name=="gemini-2.5-flash-lite") | {name, reasoningEffort}'
```

---

## 2. UI — ficha agente

| # | Paso | Esperado | ☐ |
|---|------|----------|---|
| 2.1 | `/admin/build/agents` → New / Edit | Select **Reasoning effort** con opción “Use LLM default” | |
| 2.2 | Agente sin effort (vacío) + LLM del §1 con `medium` | Al guardar y reabrir: select vacío (hereda) | |
| 2.3 | Mismo agente → effort = `none` → Save → reabrir | Valor = `none` (override explícito) | |
| 2.4 | Cambiar a `high` → Save → reabrir | Valor = `high` | |

---

## 3. Precedencia agent > LLM (API agente)

Usar un agente leaf con LLM que soporte reasoning. Anotar `indicator` (ej. `code-assistant`) y nombre del LLM.

### 3.1 Herencia (agente NULL, LLM `medium`)

1. LLM: `reasoning_effort=medium`  
2. Agente: effort vacío  
3. Llamar:

```bash
curl -fsSk -X POST "$GM/v1/chat/completions" \
  -H "Authorization: Bearer $GM_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "agent:INDICATOR",
    "messages": [{"role":"user","content":"Di solo: ok"}],
    "stream": false
  }'
```

| Esperado | ☐ |
|----------|---|
| Respuesta 200 | |
| (Opcional logs Bifrost/upstream) request lleva `reasoning.effort=medium` | |

### 3.2 Override agente (`none` sobre LLM `high`)

1. LLM: `high`  
2. Agente: `none`  
3. Misma llamada

| Esperado | ☐ |
|----------|---|
| Upstream recibe `reasoning.effort=none` (no `high`) | |

### 3.3 Body gana

```bash
curl -fsSk -X POST "$GM/v1/chat/completions" \
  -H "Authorization: Bearer $GM_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "agent:INDICATOR",
    "messages": [{"role":"user","content":"Di solo: ok"}],
    "reasoning": {"effort": "low"},
    "stream": false
  }'
```

| Esperado | ☐ |
|----------|---|
| Se respeta `low` del body (no se pisa con ficha) | |

> En path **agentrun** (Eino) no hay body `reasoning` de cliente: siempre usa Effective. El override de body aplica sobre todo a **passthrough tools** y a **LLM directo**.

---

## 4. LLM directo — inject desde ficha

```bash
# Sustituir MODEL_NAME por el name de gratia.llms (ej. gemini-2.5-flash-lite)
curl -fsSk -X POST "$GM/v1/chat/completions" \
  -H "Authorization: Bearer $GM_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "MODEL_NAME",
    "messages": [{"role":"user","content":"Di solo: ok"}],
    "stream": false
  }'
```

| # | Setup | Esperado | ☐ |
|---|-------|----------|---|
| 4.1 | LLM `medium`, body sin `reasoning` | Inject `medium` | |
| 4.2 | LLM `medium`, body `reasoning.effort=minimal` | Queda `minimal` | |
| 4.3 | LLM effort vacío | No se envía bloque `reasoning` | |

Equiv. Responses:

```bash
curl -fsSk -X POST "$GM/v1/responses" \
  -H "Authorization: Bearer $GM_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "MODEL_NAME",
    "input": "Di solo: ok",
    "stream": false
  }'
```

---

## 5. Smoke calidad / coste — `low` vs `high`

Mismo agente, mismo LLM, mismo prompt (§0). Medir en playground o curl (anotar latencia y tokens si la UI/logs los muestran).

| # | Effort agente | Observación | ☐ |
|---|----------------|-------------|---|
| 5.1 | `low` | Respuesta más corta/rápida; menos tokens de thinking si el provider los reporta | |
| 5.2 | `high` | Más elaboration / latencia / tokens (depende del modelo) | |
| 5.3 | `none` | Sin (o mínimo) reasoning; no debe comportarse igual que omitir el campo si el modelo piensa por defecto | |

> Diferencias dependen del provider. Si `low`≈`high`, probar con `deepseek-v4-flash` o `gpt-oss-120b`.

---

## 6. Regresión rápida

| # | Caso | Esperado | ☐ |
|---|------|----------|---|
| 6.1 | Crear embedding LLM | Sin select reasoning; CRUD OK | |
| 6.2 | Agente sin LLM | No crash al abrir ficha / guardar | |
| 6.3 | API `reasoning_effort: "turbo"` | 400 invalid | |
| 6.4 | Playground chat con agente seed | Sigue respondiendo | |

```bash
# 6.3
curl -sk -X POST "$GM/api/v1/agents" \
  -H "Authorization: Bearer $GM_KEY" \
  -H "Content-Type: application/json" \
  -d '{"name":"bad-effort","agent_type":"leaf","enabled":true,"reasoning_effort":"turbo"}' \
  | jq .
# expect 400
```

---

## 7. Checklist de cierre

- [ ] §1 UI modelo OK  
- [ ] §2 UI agente OK  
- [ ] §3.1 herencia LLM  
- [ ] §3.2 override agente (`none` / `high`)  
- [ ] §3.3 o §4.2 body gana (LLM o passthrough)  
- [ ] §5 smoke low vs high anotado  
- [ ] §6 regresión OK  

**Resultado:** ☐ PASS · ☐ FAIL (notas: _______________)  
**Fecha / entorno:** _______________  
**Modelos usados:** _______________

---

## Notas

- Ver upstream: `kubectl logs -n gratiamesh -l app.kubernetes.io/component=bifrost --tail=100` (si el log muestra el body) o proxy/debug Bifrost.  
- Columna DB: `SELECT name, reasoning_effort FROM gratia.llms;` / `gratia.agents`.  
- Fuera de este guion: captura de `reasoning_content` en UI, budget `max_tokens`, catálogo dinámico de efforts por modelo.
