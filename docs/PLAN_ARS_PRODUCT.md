# Plan de productización — Agent Reliability Score (ARS)

> **Metodología:** [`AGENT_RELIABILITY_SCORE_METODOLOGIA_GRATIAMESH.md`](AGENT_RELIABILITY_SCORE_METODOLOGIA_GRATIAMESH.md)  
> **Informe baseline:** [`INFORME_AGENT_RELIABILITY_SCORE_GRATIAMESH.md`](INFORME_AGENT_RELIABILITY_SCORE_GRATIAMESH.md) (16/28 última reeval)  
> **Estrategia:** [`PRODUCT_STRATEGY.md`](PRODUCT_STRATEGY.md) — pilar P1 Madurez operativa

---

## 1. Problema

El artículo (*precisión dinámica*): una IA correcta hoy puede degradarse al 65% en un mes sin mantenimiento. Menos del 40% de empresas monitoriza IA en producción.

Hoy ARS es **documentación y evaluación manual**. Debe ser **feature de plataforma** que bloquee o advierta antes de go-live y alerte en operación.

---

## 2. Objetivo producto

| Momento | Comportamiento |
|---------|----------------|
| **Pre-go-live** | Checklist 28 tests → score por dimensión → umbral configurable |
| **Post-go-live** | Re-eval programada + alerta si knowledge `degraded` o score cae |
| **GTM** | "No despliegues agentes sin ARS ≥ X" — credibilidad anti-FOMO |

---

## 3. Fases

### Fase ARS-1 — Readiness API (P1)

| Ítem | Descripción |
|------|-------------|
| A1.1 | `GET /api/v1/admin/ars` — score actual + desglose 4 dimensiones |
| A1.2 | Implementar probes automáticas donde ya exista código (usage, kill-switch, RAG metrics) |
| A1.3 | Probes manuales con override admin (tests que requieren proceso) |
| A1.4 | Persistir última evaluación + timestamp |

### Fase ARS-2 — UI admin (P1)

| Ítem | Descripción |
|------|-------------|
| A2.1 | Página `/admin/ars` — radar o tabla 28 tests |
| A2.2 | CTA "Re-run evaluation" |
| A2.3 | Badge en agent detail si agente vinculado no cumple umbral |

### Fase ARS-3 — Gates (P1–P2)

| Ítem | Descripción |
|------|-------------|
| A3.1 | `app_settings.ars_min_score_for_agent_publish` (opcional block) |
| A3.2 | Warning en UI al crear agent sin knowledge indexado |
| A3.3 | Integración alertas: knowledge `degraded` → baja score dimensión 1 |

### Fase ARS-4 — Drift y eval continua (P2)

| Ítem | Descripción |
|------|-------------|
| A4.1 | Job periódico: golden set `precision@k` por knowledge |
| A4.2 | CI gate en repo (dataset curated UC-01) |
| A4.3 | Prometheus gauge `gratiamesh_ars_score_total` |

---

## 4. Prioridad de tests a automatizar (subir score 16 → 20+)

| Test | Tema | Esfuerzo | Depende de |
|------|------|----------|------------|
| 1–3 | Contexto RAG | M | retrieval testing, chunking |
| 5–6 | Guardrails | M | PLAN_GUARDRAILS Fase 1–2 |
| 19–21 | Coste / kill-switch | S | parcial ✅ |
| 25–28 | Gobernanza / drift | M | degraded alerts, ARS-4 |

---

## 5. Mensaje comercial

- **Platform IA:** ARS como "ML Test Score para agentes".
- **CISO:** evidencia antes de producción.
- **Integrador:** entregable de assessment facturable (workshop + ARS report).

---

## 6. Verificación

- UC-01 piloto no arranca sin ARS ≥ 18 y golden set documentado.
- Re-eval trimestral genera diff de score en informe exportable JSON.
