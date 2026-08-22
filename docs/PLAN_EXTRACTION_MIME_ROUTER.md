# PLAN_EXTRACTION_MIME_ROUTER.md — Router por MIME (`extraction_mode=auto`)

> **Estado:** plan listo · **Implementación:** ⬜ encolada **después** de roadmap **#4 MCP + #5 Sandbox** (bloqueo: trabajo Murcia/sandbox en curso).  
> **Fecha:** 2026-08-21  
> **No es:** PaddleOCR pod · fallback silencioso `internal`→Tika cuando el knowledge fuerza `internal` · override por documento en DB.

**Refs:** [`PLAN_EXTRACTION_INTERNAL.md`](PLAN_EXTRACTION_INTERNAL.md) · `knowledgesvc/extract.go` · `knowledgesvc/extraction_mode.go` · `extraction/registry.go` · `formats.go`

---

## 1. Objetivo

Hoy cada knowledge elige **un** modo (`tika` | `internal` | `inherit`) y **todos** sus documentos usan ese backend. Si el knowledge está en `internal` y llega un `.doc` / `.eml`, el ingest **falla**.

**Meta:** modo nuevo **`auto`** que, **por documento**, elige:

| Decisión | Backend |
|---------|---------|
| MIME / extensión en allowlist “internal-capable” | `internal` (Go + OCR Bifrost si aplica) |
| Cualquier otro formato aceptado por upload/sync | `tika` |
| Knowledge / settings fuerza `tika` o `internal` | Sin router: comportamiento actual |

Beneficio: una sola colección mixta (PDF digital + DOCX + algún `.doc` raro) sin partir knowledges ni pagar Tika para todo.

| | |
|---|---|
| Complejidad | `M`–`L` (grill amplió: skipped, pausa, cascada PDF, defaults) |
| ~LOC | ~400–700 (Go + SQL + FE + tests) |
| Riesgo | medio (regresión ingest; Tika down; heurística PDF) |
| Superficie | `extraction/`, `knowledgesvc/`, migraciones CHECK, `appsettings`, Settings/Knowledge UI, capabilities, métricas |
| Verificación | unit router + integration extract + E2E knowledge `auto` |
| Prerrequisito backlog | Cerrar **#4 / #5** (MCP gate + Sandbox V1 / Murcia Phase 0+) antes de abrir PR de implementación |

---

## 2. Estado actual (baseline)

```text
ResolveMode(knowledge) → tika | internal   (nunca inherit)
extractText:
  registry.ForContentType(ct, mode)
  · tika: catch-all TikaExtractor
  · internal: parsers registrados; si no → error "unsupported … for mode internal"
```

| Pieza | Hoy |
|-------|-----|
| `app_settings.extraction_mode` | CHECK `('tika','internal')` default `tika` ([`00033`](../gratia-backend/migrations/00033_extraction_app_settings.sql)) |
| `knowledge.extraction_mode` | CHECK `('inherit','tika','internal')` default `inherit` ([`00034`](../gratia-backend/migrations/00034_extraction_knowledge.sql)) |
| Allowlist upload/sync | `knowledgesvc/formats.go` (pdf, office, text, images…) |
| Registry internal | text, DOCX, PPTX, XLSX, PDF, images ([`registry.go`](../gratia-backend/internal/extraction/registry.go)) |
| OCR LLM | Solo si modo efectivo = `internal` |

**Anti-patrón vigente (mantener):** knowledge forzado a `internal` **no** cae a Tika en silencio.

---

## 3. Decisiones de diseño (cerradas)

| # | Tema | Decisión |
|---|------|----------|
| D1 | Nombre del modo | `auto` (string estable en DB/API/UI) |
| D2 | Dónde aplica | `app_settings` y `knowledge` (vía `inherit`) |
| D3 | Default global Settings | Sigue **`tika`**. `auto` no sustituye el default de `app_settings` en V1 (soak) |
| D26 | Default al **crear** knowledge | Nuevo knowledge → `extraction_mode=auto` **explícito** (no `inherit`). Global Settings permanece `tika`. API CreateKnowledge: si omite el campo → persistir `auto` |
| D27 | DEFAULT SQL columna | Migración: `ALTER … ALTER COLUMN extraction_mode SET DEFAULT 'auto'`. **Sin backfill** de filas existentes. CreateKnowledge escribe `auto` en file-like |
| D28 | Graph / no-file | CreateKnowledge: `auto` solo en source types **file-like**. `graph` → `inherit` + **ocultar** UI extracción |
| D29 | Motivo de `skipped` | **Code estable** (`skip_reason` en metadata JSON) + **mensaje** en `last_error`. Codes V1: `tika_disabled_unsupported_mime`, `ocr_required_but_disabled`, `ocr_required_scanned_pdf`. Métricas por code |
| D4 | Criterio de ruta | Allowlist de content-types (+ fallback por extensión) = “puede internal”; resto → tika |
| D5 | Fuente de verdad allowlist | Función única `extraction.InternalCapable(ct, fileName) bool` alineada con el **registry** (no duplicar listas mágicas en UI) |
| D6 | `.doc` (Word legacy) | Preferir **Tika** cuando Tika OK; si Tika off intencional → **skip** (ver D14) |
| D7 | Imágenes / PDF escaneado | **Internal** (OCR Bifrost / pdftoppm path existente) |
| D8 | Triage estado Tika (grill 2026-08-21) | Ver §3.1 — **no** es “fallar un doc” único ni “Tika siempre obligatorio” |
| D9 | Knowledge `internal` + MIME raro | Sigue error explícito (sin auto-fallback a Tika) |
| D10 | Persistencia de la decisión | Metadata / log + métrica `gratia_extraction_total{mode="auto",extractor=…,routed_backend=internal\|tika\|skipped}` |
| D11 | Override por documento en UI/DB | **Fuera de V1** |
| D12 | Paddle / OCR dedicado | **Fuera de alcance** (descartado) |
| D13 | Status documento omitido | Nuevo status **`skipped`** (+ motivo en `last_error` / metadata). Badge en listado. No cuenta como `error` de pipeline |
| D14 | Tika off + MIME no-internal | **Skip** el fichero (no indexar); aviso en listado + banner capabilities si aplica |
| D15 | Recuperación de `skipped` | **Solo manual** (retry por doc / re-extract). Sin auto-reencolar al volver Tika. Sin diálogo obligatorio al reactivar Tika |
| D16 | Cola Tika dedicada | **No en V1.** Hoy: `IngestKnowledgeDocumentJob` + HTTP directo a Tika. Semáforo Tika = ola ops aparte |
| D17 | Pausa ingest si Tika caído | Flag por knowledge (p.ej. `ingest_paused_reason=tika_down` o equivalente). Worker **no procesa** jobs de ese knowledge (pending / requeue delayed). Al recovery health: limpiar flag y drenar cola. No cancelar en masa ni pausa global del worker |
| D18 | Upload/sync durante pausa | **Aceptar** fichero + fila `pending` + encolar job. Worker no procesa hasta recovery. UI: banner “ingest pausado”. Respeta `knowledge_ingest_max_pending`. No 503 ni skip-por-pausa |
| D19 | Alcance de la pausa Tika-down | Pausar todo knowledge cuyo modo efectivo **pueda llamar a Tika**: `auto` o `tika` (incl. `inherit`→esos). **`internal` puro no se pausa** por Tika down. Off intencional no usa esta pausa (usa D14 skip / ruta internal) |
| D20 | Imagen + OCR off | Solo bajo modo efectivo **`auto`** (routed→internal): documento **`skipped`** (`ocr_required_but_disabled`). Modo forzado **`internal`**: sin cambio (soft-fail/warning actual). No re-route a Tika. Retry manual cuando OCR on (D15) |
| D21 | PDF escaneado / texto pobre bajo `auto` | Tras internal: si texto útil bajo umbral → aplicar cascada D22. No dejar `ready` con chunks pobres en silencio |
| D22 | Cascada PDF bajo `auto` | 1) Extract internal (pdfcpu). 2) Si texto pobre **y** OCR Bifrost on → raster+vision (path actual). 3) Si aún pobre **o** OCR off → Tika si OK; si Tika off → `skipped` (`ocr_required_scanned_pdf`). Bifrost antes que Tika cuando OCR está on |
| D23 | Umbral “texto pobre” (PDF) | Preferir **chars/página** si pdfcpu expone page count de forma barata; si no, **mínimo absoluto ~150 chars** tras `CleanText`. Constantes nombradas en código (p.ej. `minPDFUsefulChars`, `minPDFCharsPerPage`). **Sin** knob UI/JSON en V1 |
| D24 | Persistencia pausa ingest | Columnas en `knowledge`: p.ej. `ingest_paused_at`, `ingest_paused_reason` (`tika_down`, …). Status agregado puede seguir `degraded`. **No** solo `last_error` ni cache in-memory del worker |
| D25 | Clear de pausa (Tika recovery) | **Probe periódico** (ticker worker / job ligero) + **lazy clear** al claim/intentar job si health OK. Botón admin “Reanudar” = nice-to-have, no obligatorio V1 |

### 3.1 Triage Tika bajo `mode=auto` (cerrado en grill)

Distinguir **off intencional** vs **incidente** (sidecar debería existir y no responde).

| Estado Tika | Detección (orientativa) | Comportamiento |
|-------------|-------------------------|----------------|
| **OK** | `TIKA_BASE_URL` set + health OK | Router MIME: capable → internal; resto → Tika |
| **Off intencional** | Helm/`tika.enabled=false`, o `TIKA_BASE_URL` vacío / flag admin disabled | **No es incidente.** Ruta solo-internal para MIME capable. MIME solo-Tika → documento **`skipped`** (formato no soportado sin Tika). Knowledge **no** pasa a `degraded` por eso; la cola sigue para el resto |
| **Activo pero caído** | URL configurada + probe/timeouts fallan | **Incidente.** Todo knowledge con modo efectivo `auto` **o** `tika` → `degraded` + pausa ingest (D17+D19). `internal` puro no se pausa. Al recovery: limpiar flags y drenar. **No** auto-retry de `skipped` (D15) |

Cola actual (baseline, no cambiar arquitectura en V1):

```text
upload/sync → IngestKnowledgeDocumentJob (background_jobs / SKIP LOCKED)
           → worker → extractText → HTTP Tika (sin cola/semáforo dedicado a Tika)
```

**UI:** banner en Settings/Knowledge cuando `auto` y Tika off intencional: formatos legacy se omitirán (`skipped`). Listado de documentos: badge “Omitido” + motivo.

---

## 4. Tabla de routing V1 (recomendación operativa)

| Formato | Ext / MIME típico | Ruta `auto` | Notas |
|---------|-------------------|-------------|--------|
| Markdown / plain | `.md` `.txt` · `text/plain` `text/markdown` | **internal** | Short-circuit |
| HTML | `.html` · `text/html` | **internal** | Short-circuit registry |
| CSV / JSON / YAML / XML / NDJSON | … | **internal** | Short-circuit |
| PDF | `.pdf` · `application/pdf` | **cascada D22** | internal → (OCR Bifrost si pobre) → Tika → else skipped |
| DOCX / PPTX / XLSX | Office Open XML | **internal** | |
| PNG / JPEG / WEBP / GIF | `image/*` | **internal** | Si OCR off → **`skipped`** (`ocr_required_but_disabled`, D20) |
| DOC legacy | `.doc` | **tika** | Upload lo acepta hoy |
| RTF, ODT, EPUB, EML, MSG, XLS legacy, etc. | — | **tika** | Si algún día se amplía `formats.go` |
| Desconocido pero permitido sync | — | **tika** | Catch-all seguro |

Implementación: no hardcodear la tabla en tres sitios. La tabla de este doc es la **especificación**; el código deriva de `registry.SupportedContentTypes(ModeInternal)` + reglas de extensión (p.ej. `.doc` → never internal).

---

## 5. API / modelo de datos

### 5.1 Constante Go

```go
// extraction/extractor.go
const ModeAuto Mode = "auto"
```

`ResolveMode` puede devolver `tika | internal | auto` (sigue sin devolver `inherit`).

### 5.2 Migración Goose

**Fichero:** `gratia-backend/migrations/00041_extraction_mode_auto.sql` (ajustar número si al implementar ya hay >00040).

```sql
-- +goose Up
ALTER TABLE gratia.app_settings DROP CONSTRAINT IF EXISTS app_settings_extraction_mode_check;
ALTER TABLE gratia.app_settings
  ADD CONSTRAINT app_settings_extraction_mode_check
  CHECK (extraction_mode IN ('tika', 'internal', 'auto'));

ALTER TABLE gratia.knowledge DROP CONSTRAINT IF EXISTS knowledge_extraction_mode_check;
ALTER TABLE gratia.knowledge
  ADD CONSTRAINT knowledge_extraction_mode_check
  CHECK (extraction_mode IN ('inherit', 'tika', 'internal', 'auto'));

COMMENT ON COLUMN gratia.app_settings.extraction_mode IS
  'tika | internal | auto (per-document MIME router: internal-capable → Go stack, else Tika)';
ALTER TABLE gratia.knowledge
  ALTER COLUMN extraction_mode SET DEFAULT 'auto';
-- No backfill: existing inherit|tika|internal rows unchanged (D27).

-- Document status: skipped (omitido; no indexado; no es error de pipeline)
ALTER TABLE gratia.knowledge_documents DROP CONSTRAINT IF EXISTS knowledge_documents_status_check;
ALTER TABLE gratia.knowledge_documents
  ADD CONSTRAINT knowledge_documents_status_check
  CHECK (status IN ('pending', 'extracting', 'embedding', 'ready', 'error', 'skipped'));

COMMENT ON COLUMN gratia.knowledge_documents.status IS
  'pending|extracting|embedding|ready|error|skipped. skipped = omitido (p.ej. auto + Tika off + MIME no-internal).';

-- +goose Down
-- UPDATE skipped → error (or pending) before tightening CHECK; restore mode CHECKs without auto
```

**sqlc / appsettings:** ampliar validación `Patch` (`extraction_mode` ∈ {tika,internal,auto}); knowledge PATCH igual.  
**status.go / UI:** `skipped` no bloquea knowledge `ready` si hay otros `ready`; contador “N omitidos”. Retry manual: `skipped` → `pending` + enqueue (D15).

### 5.3 Capabilities JSON

Ampliar `GET …/extraction-capabilities`:

```json
{
  "global_mode": "tika",
  "modes": ["tika", "internal", "auto"],
  "auto_internal_content_types": ["application/pdf", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "..."],
  "auto_note": "Documents whose MIME is not in auto_internal_content_types use Tika when mode=auto"
}
```

---

## 6. Diseño de código

### 6.1 Nuevo helper (puro, testeable)

```go
// extraction/route.go
package extraction

// RouteAuto returns ModeInternal or ModeTika for one document under mode=auto.
func RouteAuto(contentType, fileName string, reg Registry) Mode {
    if !InternalCapable(contentType, fileName, reg) {
        return ModeTika
    }
    return ModeInternal
}

func InternalCapable(contentType, fileName string, reg Registry) bool {
    // 1) extension denylist (e.g. .doc → false)
    // 2) normalize MIME; if reg.ForContentType(ct, ModeInternal) && not only via catch-all
    //    (internal has no catch-all today → presence in byMode is enough)
}
```

### 6.2 Cambio en `extractText` / ingest

```text
mode := ResolveMode(...)           // may be auto
tikaState := ProbeTika()           // ok | disabled | down  (§3.1)

if mode == ModeAuto {
  switch tikaState {
  case down:
    MarkKnowledgeDegraded(...); PauseIngest(knowledgeID); return err/incident
  case disabled:
    if !InternalCapable(ct, fileName, registry):
      SetDocumentStatus(skipped, reason=unsupported_format_tika_disabled); return nil // no DLQ
    routed = ModeInternal
  case ok:
    routed = RouteAuto(ct, fileName, registry)  // internal | tika
  }
} else {
  routed = mode  // forced tika|internal (comportamiento actual)
}
// OCR wiring: only if routed == ModeInternal
```

Logs:

```text
[extraction] knowledge=… file=… mode=auto routed=internal extractor=pdfcpu
[extraction] knowledge=… file=… mode=auto routed=tika extractor=tika
[extraction] knowledge=… file=… mode=auto routed=skipped reason=unsupported_format_tika_disabled
```

### 6.3 Métricas

Reutilizar / extender `gratia_extraction_total`:

- labels: `mode` = configured (`auto`|`tika`|`internal`), `routed` = `internal`|`tika`|`skipped`, `extractor`, `status`

### 6.4 UI

| Pantalla | Cambio |
|----------|--------|
| Settings → Extracción | Radio: Tika \| Internal \| **Auto (por formato)** + texto de ayuda + link a lista capabilities |
| Knowledge override | Mismos 4 valores: Heredar \| Tika \| Internal \| Auto |
| Listado documentos | Badge **Omitido** si `status=skipped` + tooltip con `last_error` |
| Banner | Si `auto` y Tika off intencional: “formatos legacy se omitirán” |
| Retry | Acción “Reintentar” en docs `skipped` (manual only, D15) |

Copy sugerido:

> **Auto:** PDF, Office moderno, texto e imágenes → stack interna; el resto → Tika. Sin Tika, esos formatos quedan omitidos (no error).

### 6.5 OpenAPI / docs

- Actualizar descripción de PATCH app-settings / knowledge.
- Nota corta en [`OPERATIONS.md`](OPERATIONS.md) § extracción: cuándo usar `auto`.

---

## 7. Casos borde

| Caso | Comportamiento V1 |
|------|-------------------|
| `auto` + Tika OK + PDF/DOCX | internal |
| `auto` + Tika OK + `.doc` | Tika |
| `auto` + Tika **off intencional** + PDF | internal |
| `auto` + Tika **off intencional** + `.doc` | documento **`skipped`**; badge; knowledge no degraded |
| `auto` + Tika **activo pero caído** | knowledge `degraded` + pausar ingest de esa colección |
| Knowledge `internal` + `.doc` | Error unsupported (sin auto / sin skip-por-tika-off) |
| Tika vuelve tras off / incidente | Reanudar cola si pausada; **`skipped` solo retry/re-extract manual** (D15) |
| MIME mentiroso | Sniff `resolveContentType`; router usa CT resuelto |
| Sync S3 mixto | Cada key se enruta / skip aparte |

---

## 8. Tests

| Tipo | Caso |
|------|------|
| Unit `RouteAuto` | pdf/docx/md → internal; `.doc` → tika; image → internal; unknown → tika |
| Unit `ResolveMode` | inherit+settings auto → auto; knowledge auto → auto |
| Unit / integration TikaState | disabled+`.doc` → skipped; down → degraded+pause; ok+`.doc` → tika |
| Integration `extractText` | knowledge auto + PDF → pdfcpu; `.doc` + Tika mock OK → tika |
| Integration | knowledge internal + `.doc` → error (regresión anti-fallback) |
| Unit status aggregate | skipped no impide knowledge ready si hay ready |
| E2E | radio Auto; badge Omitido; retry manual skipped |

Comandos:

```bash
cd gratia-backend && go test ./internal/extraction/ ./internal/knowledgesvc/ -count=1
# E2E (tras frontend-embed): make test-e2e-targeted E2E_ARGS='e2e/knowledge*.spec.ts'
```

---

## 9. Fuera de alcance (explícito)

- [ ] Pod PaddleOCR / GLM-OCR
- [ ] Override `extraction_backend` por `knowledge_documents` row
- [ ] Cambiar default global a `auto` (solo tras soak + métricas)
- [ ] Ampliar parsers internal (`.doc`, RTF) — si se hace, actualizar allowlist automáticamente vía registry
- [ ] Fallback “Tika down → intentar internal” (peligroso / confuso) — el incidente pausa; el off intencional no usa Tika
- [ ] Auto-reencolar `skipped` al recuperar Tika (D15 = solo manual)
- [ ] Cola/semáforo dedicado Tika (ola ops; D16)
- [ ] Routing por tamaño de fichero o por “PDF escaneado detectado” (heurística aparte; OCR ya está dentro de internal)

---

## 10. Checklist de implementación

```text
[ ] 0. Confirmar #4/#5 (MCP+Sandbox) cerrados o Murcia Phase 0+ estable — no intercalar antes
[ ] 1. Migración: CHECK mode `auto` + status documento `skipped`; make sqlc-generate
[ ] 2. ModeAuto + RouteAuto + InternalCapable + TikaState (ok|disabled|down) + tests unit
[ ] 3. extractText/ingest: route; off+non-capable → skipped; down → degrade+pause; OCR si routed=internal
[ ] 4. RefreshKnowledgeStatus: skipped no tumba ready; contador omitidos
[ ] 5. appsettings / knowledge validate + handlers PATCH
[ ] 6. capabilities + UI (radios Auto, banner Tika off, badge Omitido, retry manual)
[ ] 7. Métricas labels routed= + skipped
[ ] 8. OPERATIONS.md + comentario PLAN_EXTRACTION_INTERNAL § router
[ ] 9. E2E / smoke mixto
[ ] 10. TODO_DONE + quitar de cola post-#5
```

---

## 11. Criterios de aceptación

1. Knowledge `auto` + Tika OK: PDF vía internal y formato solo-Tika vía Tika en la misma colección.
2. Tika **off intencional** + `.doc` → **`skipped`** visible; PDF sigue `ready`; knowledge no `degraded` solo por eso.
3. Tika **activo pero caído** → knowledge(s) `auto` en `degraded` + ingest pausado.
4. `skipped` solo se reprocesa con **retry/re-extract manual** (no auto al recuperar Tika).
5. Knowledge `internal` sigue rechazando MIME no soportado (regresión).
6. Capabilities + banner si Tika off; `make test` + smoke UI verdes.

---

## 12. Orden relativo en el backlog

```text
… → #4 Dynamic MCP + admin gate
  → #5 Sandbox V1 (+ Murcia / PLAN_MURCIA_AGENT_TOOLS en curso)
  → ESTE PLAN (extraction_mode=auto)     ← no abrir antes
  → (opcional) default global auto tras soak
  → (opcional) semáforo/cola dedicada Tika — ola ops, no V1 router
```

No abre roadmap **#15**. Vive como **cola post-#5** en [`docs/private/TODO.md`](private/TODO.md).

---

## 13. Estimación (AGENTS.md §14)

`MIME router auto` — `M` / ~300–550 LOC (Go+SQL+FE; +skipped + pause-on-down) / riesgo medio / `extraction`+`knowledgesvc`+UI+migración / unit+integration+E2E

---

## 14. Historial

| Fecha | Cambio |
|-------|--------|
| 2026-08-21 | Plan creado; Paddle descartado; cola post MCP/Sandbox |
| 2026-08-21 | **Grill-me:** triage Tika ok/off/down (§3.1); status `skipped`+UI; recovery solo manual (D13–D16). Plan actualizado en vivo |
| 2026-08-21 | **Grill-me:** D17 pausa por-knowledge (`ingest_paused_reason=tika_down`); no fail masivo ni pausa global worker |
| 2026-08-21 | **Grill-me:** D18 upload/sync durante pausa = accept + pending + enqueue; banner UI |
| 2026-08-21 | **Grill-me:** D19 pausa Tika-down aplica a modo efectivo `auto` **y** `tika`; no a `internal` |
| 2026-08-21 | **Grill-me:** D20 imagen + OCR off → `skipped` (`ocr_required_but_disabled`); no Tika fallback |
| 2026-08-21 | **Grill-me:** D20 alcance = solo `auto`; `internal` forzado conserva soft-fail |
| 2026-08-21 | **Grill-me:** D21 PDF texto-pobre bajo auto: Tika OK → re-route Tika; Tika off → skipped |
| 2026-08-21 | **Grill-me:** D22 cascada PDF auto: internal → Bifrost OCR → Tika → skipped |
| 2026-08-21 | **Grill-me:** D23 umbral texto pobre: chars/página si barato, else ~150 chars; constantes en código; sin UI V1 |
| 2026-08-21 | **Grill-me:** D24 pausa = columnas `ingest_paused_at` + `ingest_paused_reason` en knowledge |
| 2026-08-21 | **Grill-me:** D25 clear pausa = probe periódico + lazy al claim; botón manual opcional |
| 2026-08-21 | **Grill-me:** D26 create knowledge default = `auto` explícito; Settings global sigue `tika` |
| 2026-08-21 | **Grill-me:** D27 SQL DEFAULT `extraction_mode=auto`; sin backfill de filas existentes |
| 2026-08-21 | **Grill-me:** D28 file-like → create `auto`; graph → inherit + ocultar UI extracción |
| 2026-08-21 | **Grill-me:** D29 skip = `skip_reason` code + `last_error` mensaje; métricas por code |
| 2026-08-21 | **Grill-me:** tronco de diseño cerrado (D8–D29); micro-decisiones opcionales aplazables a implementación |
