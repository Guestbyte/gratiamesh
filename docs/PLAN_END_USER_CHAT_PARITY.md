# Plan: Paridad chat end-user — de SofIA `frontend-react` a GratiaMesh `/app`

> **Documento vivo.** Investigación de las funcionalidades / UX del chat frontend de **SofIA** (`frontend-react/`, React 19 + Vite + TS) para replicarlas —con paridad de experiencia— en el chat end-user de **GratiaMesh** (`/app`, Astro 5 + Alpine).  
> **Fecha:** 2026-08-27  
> **Fuente investigada:** `frontend-react` (SofIA) — ver inventario en §2.  
> **Estado:** investigación + plan de paridad. **MVP de paridad:** fases Q0–Q2. **Shell de producto** (header, favoritos, branding completo): fase **P2.5** en [`PLAN_END_USER_CHAT.md`](PLAN_END_USER_CHAT.md) (D12–D15).  
> **Complejidad total:** `XL` / ~3–5k LOC (FE dominante + glue BE) / riesgo **medio** / `gratia-frontend` + handlers + (opcional) respuestas RAG/voice.

**Relacionados:** [`PLAN_END_USER_CHAT.md`](PLAN_END_USER_CHAT.md) (MVP P0–P2 de Gratia ya implementado) · [`PLAN_RESPONSES_API.md`](PLAN_RESPONSES_API.md) · [`PLAN_CONTEXT_POLICY.md`](PLAN_CONTEXT_POLICY.md) · [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) (solo referencia tools/MCP).

---

## 1. Contexto

- **SofIA** tiene un cliente de chat web maduro (`frontend-react`, Keycloak OIDC, React Query, SSE con **JSON Patch**). Su UX es el "estándar de mercado" (ChatGPT/Claude-like) que queremos emular.
- **GratiaMesh** ya tiene un chat end-user `/app` funcional (MVP P0–P2: shell, sesiones, streaming SSE, adjuntos imagen, settings, branding, gate por rol) — ver [`PLAN_END_USER_CHAT.md`](PLAN_END_USER_CHAT.md).
- Este plan lista **qué** tiene SofIA, **qué** ya tiene Gratia, y **qué falta** (gap) para paridad, con complejidad y fases.

**Principio:** no replicar tutto 1:1; se prioriza **la experiencia del usuario final** que aporta valor productivo (paridad de día a día), descartando features de infraestructura o de nicho (ver §6 "fuera de alcance").

---

## 2. Inventario de funcionalidades de SofIA (estado actual)

> Fuente: análisis real de `frontend-react/src/features/{chat,threads,main-input,my-documents,settings,auth,theme,layout}`.

### 2.1 Chat / threads (conversaciones)
- Crear hilo con **mensaje optimista** + estado `loading`; título auto por LLM (copilot rename) con fallback.
- Listado **paginado + infinito scroll** (IntersectionObserver, skip/25), agrupado por tiempo (Hoy/Semana/Mes), secciones Destacados ✦ y **Compartidos conmigo**, filtros y orden.
- Reanudar hilo por URL `/chats/{id}`; **singleton** por thread; drafts por hilo en `localStorage`.
- **Streaming SSE (JSON Patch)**: acumula texto chunk a chunk, soporta **varios hilos en paralelo**, cancelación (conserva parcial), errores tipados (offline/timeout/parse/server), botón "scroll to bottom" + espaciado Claude-style.
- **Edición de mensaje usuario**: lápiz → textarea; editar **trunca mensajes posteriores** (rama única) y re-envía; permite gestionar adjuntos.
- **Mensaje assistant**: markdown completo (tablas, listas, blockquote, imágenes, enlaces), **bloques de código editables con Monaco** (Ctrl+S guardar, Ctrl+Z/Y undo/redo, export), **diagramas Mermaid**, **preview Google Drive inline**, video inline.
- **Copiar**: "copiar texto plano" (desmarkdowniza) y "copiar markdown" (text/plain + text/html sanitizado), feedback 2s.
- **Thinking/reasoning**: bloques `*think*` separados, toggle colapsable que se auto-cierra al hacer scroll.
- **Citas / RAG**: tarjetas de fuentes acordeón (3 visibles +N), modal con contenido completo; enlazan "Ver documento".
- **Export**: respuesta individual y **hilo completo** a PDF (ventana print sanitizada) y Markdown.
- **Compartir**: diálogo con búsqueda de usuarios, roles `read`/`write`, miembros con revoke, toggle público; solo el owner muta; `read` = vista read-only.

### 2.2 Composer / main input
- Textarea auto-resize; **Enter envía** (desktop), Shift+Enter nueva línea; Escape cancela.
- **Adjuntos**: botón "＋", drag&drop con resalte, **paste** del clipboard, multi-bloque (`image_url` base64, `document`, `input_audio`), validación de tamaño/tipo, dedupe, diálogo "¿Enviar de todos modos?" si un archivo falla.
- **Voz**: dictado STT (Web Speech) + **voz hands-free** turn-by-turn con TTS (máquina 5 estados, AEC, silencio detecta fin de frase), overlay + animación.
- Botón enviar → flecha; se vuelve **X (cancelar)** mientras responde; cancelación solo en LLM (no en agents/graphs).
- Drafts persistidos (texto + archivos) en `localStorage`, se restauran al volver.

### 2.3 My Documents (espacio personal RAG)
- Tabs Documentos/Subir; toggle RAG (mutuamente excluyente con agentes/modelos).
- Listar docs propios, **checkbox de selección** (scope de RAG persistente), upload con cola + progreso + cancelar, borrado masivo, 200MB límite.

### 2.4 Settings / theme / auth
- **Cuenta**: avatar, nombre, email, roles, **API key**, logout.
- **Voz**: idioma/voz/velocidad/tono/volumen + test + reset.
- **Sonido**: chime al recibir respuesta, sub-toggle "aunque esté viendo el chat", volumen, test.
- **Theme white-label** runtime (`config/theme.json`): título, favicon, `theme-color`, tokens (no dark/light por usuario).
- **Auth Keycloak OIDC**: silent SSO, refresh proactivo, ProtectedRoute, roles, página Unauthorized, login/registro delegados a Keycloak.

### 2.5 UX / layout global
- Sidebar tri-estado (expanded/contracted/mobile drawer), nuevo chat, cuenta con dropdown.
- Header con selector de **modelo/agente/graph** y acciones; drawer móvil.
- Empty states, skeletons, toasts de conectividad con polling + hard reload, responsive 760px, aviso landscape móvil.
- Shortcuts: Enter enviar, Delete en selección, Ctrl+S/Z.

### 2.6 Ausencias relevantes (no replicar)
- Sin `/slash` commands, sin `@mention`, sin toggles temperatura/tools, sin dark/light por usuario (es white-label), sin i18n (texto ES hardcodeado), sin borrado de mensaje individual (solo truncar), "Chats archivados" placeholder.

---

## 3. Matriz de paridad: SofIA ➜ GratiaMesh

### 3.1 Ya cubierto en Gratia `/app` (P0–P2, del [`PLAN_END_USER_CHAT.md`](PLAN_END_USER_CHAT.md))
| Capacidad SofIA | Estado en Gratia `/app` |
|-----------------|--------------------------|
| Login + sesión | ✅ JWT cookie `SameSite=Strict` + `/app/login` |
| Crear/reanudar hilo / listar sesiones | ✅ `chat/sessions` (alias D10) |
| Streaming SSE | ✅ (vía agent/session run; parseo texto simple, no JSON Patch) |
| Composer con adjuntos imagen | ✅ upload multipart + preview + `attachment_ids` |
| Draft simple | ⚠️ parcial (sin persistencia multi-hilo en `localStorage`) |
| Branding white-label (nombre/logo/colores/favicon) | ⏳ `brand_theme` accent/radius; falta primary/secondary/favicon (P2) |
| Preferencias (tema, locale, agente default) | ✅ `users.preferences` + `/app/settings` |
| Empty state / nueva conversación | ✅ chips agente en empty; **sin** header selector (→ P2.5) |
| Header selector modelo/agente | ❌ → **P2.5.1** (paridad SofIA §2.5) |
| Favoritos agente/LLM/hilos | ❌ → **P2.5.3–P2.5.4** |
| Responsive básico / comandos | ⚠️ mobile 480px; sin shortcuts avanzados |

### 3.2 Gap de paridad (construir en Gratia)
| # | Capacidad SofIA | Qué construir | Complejidad | Área |
|---|-----------------|---------------|-------------|------|
| G1 | **Editar mensaje usuario + truncar/regenerar** | UI lápiz + endpoint para actualizar/truncar mensajes | `M` / ~200–300 | FE + BE |
| G2 | **Copiar respuesta (texto plano / markdown)** | Botones copiar con desmarkdown y clipboard API | `S` / ~50–100 | FE |
| G3 | **Markdown enriquecido assistant** (tablas, code, blockquote, listas, imágenes, enlaces) | Renderer markdown en `/app` (Alpine, sanitizado) | `M` / ~200–400 | FE |
| G4 | **Citas / fuentes RAG** (tarjetas + modal) | Consumir `sources` del response y renderizarlas | `M` / ~150–300 | FE + (BE) |
| G5 | **Thinking / reasoning toggle** | Separar bloques think + toggle colapsable | `M` / ~150–250 | FE |
| G6 | **Scroll-to-bottom + espaciado + autoscroll** | Botón flotante + sentinel | `S` / ~50 | FE |
| G7 | **Infinito scroll histórico sesiones** | Paginación skip + IntersectionObserver | `M` / ~150–250 | FE + BE (list) |
| G8 | **Eliminar hilo + menú por hilo (renombrar/destacar)** | Menú contextual + borrado | `S` / ~80–150 | FE |
| G9 | **Export hilo/respuesta (PDF/MD)** | Generación markdown + print | `M` / ~150–250 | FE |
| G10 | **Adjuntos multi-bloque + drag&drop + paste + dedupe/tamaño** | Ampliar composer | `M` / ~200–300 | FE |
| G11 | **Cancelar generación (X) conservando parcial** | AbortController + estado | `S` / ~80 | FE |
| G12 | **Drafts multi-hilo persistidos** | Store `localStorage` por sesión | `S` / ~80 | FE |
| G13 | **Mis Documentos / RAG personal (widget)** | Upload/list/select docs + `docs_ids` + fuentes | `L` / ~500–800 | FE + **BE** |
| G14 | **Voz: dictado STT (opcional)** | Web Speech API | `M` / ~150 | FE |
| G15 | **Voz hands-free TTS (opcional)** | turn-by-turn | `L` / ~300–400 | FE |
| G16 | **Sonido al recibir respuesta** | chime + settings | `S` / ~80–120 | FE |
| G17 | **Compartir hilo (roles read/write + público)** | endpoint + UI | `XL` / ~800–1200 | **FE + BE** |
| G18 | **Título auto por LLM** | llamada rename tras crear hilo | `S`–`M` | FE + BE |
| G19 | **Shortcuts (Enter/Delete/…)** | keydown handling | `S` | FE |
| G20 | **Header persistente agente + modelo** | Topbar P2.5.1; alineado SofIA layout | `M` / ~200–350 | FE |
| G21 | **Favoritos agentes/LLM** | `preferences.favorite_*` + estrella en UI | `M` / ~150–250 | FE + BE whitelist |
| G22 | **Hilos pinned / destacados** | Campo sesión + sección sidebar | `S`–`M` / ~100–200 | FE + BE |
| G23 | **Brand tokens primary/secondary** | Cerrar P2 + `gmApplyBranding` | `M` / ~150–250 | FE + BE |
| G24 | **Deep-link `/app/c/{id}`** | Ruta Astro + hydrate | `S` / ~80–120 | FE |

---

## 4. Fases de implementación (paridad)

Estimaciones según convención del repo: **complejidad / ~LOC / riesgo / superficie / verificación**. Sin plazos temporales.

### Fase Q0 — Rally de UX núcleo (mayor valor / menor riesgo)
Cierra la experiencia "día a día" del chat: leer, editar, copiar, cancelar, navegar.
| Ítem | Desc |
|------|------|
| Q0.1 | G2 copiar texto/markdown |
| Q0.2 | G11 cancelar generación (X) conservando parcial |
| Q0.3 | G1 editar mensaje usuario + truncar/regenerar (rama única) |
| Q0.4 | G6 scroll-to-bottom + autoscroll + espaciado |
| Q0.5 | G3 markdown enriquecido assistant (sanitizado) |
| Q0.6 | G12 drafts multi-hilo |
| Q0.7 | G7 infinito scroll histórico + menú por hilo G8 |

- **Complejidad:** `L` / ~1–1.5k LOC FE + poco BE / **medio** / `gratia-frontend/src/pages/app/*` + handlers mensajes  
- **Verificación:** `make frontend-embed` + E2E `e2e/end-user-chat.spec.ts` ampliado (editar, copiar, cancelar)

### Fase Q1 — Respuestas ricas y RAG
| Ítem | Desc |
|------|------|
| Q1.1 | G5 thinking/reasoning toggle |
| Q1.2 | G4 citas/fuentes RAG (consumir `sources`) |
| Q1.3 | G9 export hilo/respuesta (MD/PDF) |
| Q1.4 | G13 Mis Documentos / RAG personal (BE: scope docs + fuentes) — **UI upload/list en sidebar `/app` parcial**; retrieval scope usuario aún pendiente |
| Q1.5 | G10 adjuntos multi-bloque + drag&drop + paste + dedupe |

- **Complejidad:** `L` / ~1–1.5k LOC (FE + BE) / **medio-alto** (RAG personal toca retrieval) / `retrieval/` + `handlers/` + `/app`  
- **Verificación:** E2E RAG con fuentes · tests handlers documentos/fuentes

**Estado:** ✅ **Q1.1, Q1.2, Q1.3, Q1.5 implementados** (solo FE, en `gratia-frontend/src/pages/app/index.astro`; `EnhancedMessage` ya expone `reasoningContent` y `knowledges`). ⏳ **Q1.4 (G13 Mis Documentos) aplazado**: requiere modelo de "documentos por usuario" + retrieval con scope (cruce `retrieval/` + migración + handlers).

### Fase Q2 — Voz, sonido, compartir (opcional por valor)
| Ítem | Desc |
|------|------|
| Q2.1 | G14 dictado STT |
| Q2.2 | G15 voz hands-free TTS |
| Q2.3 | G16 sonido al recibir respuesta |
| Q2.4 | G17 compartir hilo (roles read/write + público) — **mayor coste BE** |
| Q2.5 | G18 título auto por LLM |

- **Complejidad:** `L`–`XL` según ítems / **alto** en G17 (permisos + enforce)  
- **Verificación:** E2E voice (mock TTS) · tests granos/permisos

---

## 5. Cruzamiento con lo ya existente en Gratia

- **Streaming JSON Patch (SofIA) vs parseo simple (Gratia):** Gratia usa un `consumeSSE` que acumula `data:` crudo. Para paridad con edición/truncado conviene estructurar el stream (delimitar mensaje/fuentes/thinking), pero **no** hace falta adoptar el contrato JSON Patch de SofIA; basta con un append estable. → parte de Q0.3/Q1.2.
- **Conversaciones:** Gratia ya tiene `/v1/conversations` + `/v1/responses`; el road de integración opcional (P5 del plan end-user) apunta a migrar el composer ahí. La paridad XML de citas/fuentes (Q1.2) es más fácil si se consume el response con `sources`/`structured_data`.
- **Mis Documentos (Q1.4):** requiere un modelo de "documentos del usuario" + retrieval con scope — hoy Gratia ata conocimiento a agentes, no a usuarios. Es la brecha **más costosa** de paridad (G13).

---

## 6. Fuera de alcance / no replicar
- Multi-branch visual de hilos (SofIA tampoco lo tiene; editar=rama única).
- Borrado de mensaje individual (SofIA no lo tiene).
- Keycloak completo / helping SSO (Gratia usa JWT cookie propia; si se unifica, ver [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md)).
- i18n dinámico de SofIA (no existe allí; Gratia sí puede usar su i18n EN/ES).
- Widget de "Patio de juegos"/sokai, admin panels.

---

## 7. Resumen ejecutivo (para priorización)

| Fase | Nombre | Valor | Coste | Riesgo | Salida |
|------|--------|-------|-------|--------|--------|
| **P2.5** | Shell `/app` + branding | **Alto** (percepción producto) | `L` | medio | Header, favoritos, tokens, deep-link — [`PLAN_END_USER_CHAT.md`](PLAN_END_USER_CHAT.md) |
| **Q0** | Rally UX núcleo | **Alto** (día a día) | `L` | medio | Editar/truncar, copiar, cancelar, markdown; pend. drafts/infinito scroll |
| **Q1** | Respuestas ricas + RAG | Alto | `L` | medio-alto | Thinking, fuentes, export; G13 retrieval personal pendiente |
| **Q2** | Voz/sonido/compartir | Medio (voice) / Alto (sharing) | `L`–`XL` | alto (G17) | STT/TTS, chime, compartir hilo |

**Orden recomendado:** **P2.5** (G20–G24 + cerrar P2) si la prioridad es “se ve y se configura como producto” → **Q0** restante (infinito scroll sesiones G7, drafts G12, scroll-to-bottom G6 si falta pulir) → **Q1** → **Q2** opcional. **G17 compartir** y **G13 retrieval personal** al final (mayor coste BE).

### Fase P2.5 — Shell (plan maestro)

Detalle ítems y API en [`PLAN_END_USER_CHAT.md`](PLAN_END_USER_CHAT.md) §5 fase P2.5 y §6.4–6.5. Cubre G20–G24 sin duplicar especificación.

---

## 8. Checklist Q0 (paridad UX núcleo)

- [x] Editar mensaje usuario + truncar/regenerar (G1)
- [x] Copiar texto / markdown (G2)
- [x] Cancelar generación con AbortController (G11)
- [x] Markdown assistant sanitizado + code copy (G3)
- [ ] Scroll-to-bottom flotante + espaciado Claude-style (G6) — revisar si autoscroll actual basta
- [ ] Drafts multi-hilo en `localStorage` (G12)
- [ ] Infinito scroll histórico sesiones (G7) — listado hoy carga todo en una petición
- [x] Menú por hilo rename/delete (G8 parcial)
- [x] E2E base `e2e/end-user-chat.spec.ts`

## 9. Checklist P2.5 (shell + branding — ver plan maestro)

- [ ] G20 header agente/modelo
- [ ] G21 favoritos agente/LLM
- [ ] G22 hilos pinned
- [ ] G23 primary/secondary/favicon
- [ ] G24 deep-link `/app/c/{id}`
