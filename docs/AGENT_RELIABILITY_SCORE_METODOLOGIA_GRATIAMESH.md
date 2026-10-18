# Metodología Agent Reliability Score (ARS) para GratiaMesh

Este documento explica **qué es el score**, cómo **puntuamos** cada elemento y **cómo repetir una re-análisis** en el futuro para **comparar evoluciones** del producto (o del código en `gratiamesh/`).

**Referencia oficial del marco:**  
[The agent reliability score: What your AI platform must guarantee before agents go live](https://platformengineering.org/blog/the-agent-reliability-score-what-your-ai-platform-must-guarantee-before-agents-go-live)

**Informe de resultado para GratiaMesh:**  
[`INFORME_AGENT_RELIABILITY_SCORE_GRATIAMESH.md`](./INFORME_AGENT_RELIABILITY_SCORE_GRATIAMESH.md)

**Productización (roadmap):** [`PLAN_ARS_PRODUCT.md`](./PLAN_ARS_PRODUCT.md)

**Historial de totals publicados en el informe (referencia para comparación):**

| Fecha / revisión | Total / 28 | Cambio destacado |
|------------------|------------|------------------|
| 29 abr 2026 (inicial) | 11.5 | Evaluación baseline del repo. |
| 29 abr 2026 (reeval. A) | **12.0** | Test **1** → **1.0** (contexto RAG). |
| 29 abr 2026 (reeval. B) | **14.5** | Tests **5–6**, **9**, **25**, **28** mejoran (**guardrails**, **poisoning** heurístico, **`rag_context_dependency_map`**, **`/knowledge/feedback`**, **`OWNER_AGENTS`**). |
| 29 abr 2026 (reeval. C) | **15.0** | Test **21** → **1.0**: kill-switch **`agents.enabled`** + **403** en inferencia + métrica **`gratiamesh_agent_kill_switch_blocks_total`**. |
| 29 abr 2026 (reeval. D) | **16.0** | Tests **19–20** → **1.0**: **`DailyTokenTotals` + límites en `app_settings`**, **`token_budget`** + métricas; **`SOFIA_APP_CHAT_SURFACE_RATE_LIMIT`** en completions; **dos pools upstream** (chat vs embed/sync). |

---

## 1. Qué problema resuelve el ARS

El artículo sostiene que muchos incidentes “de agentes” (**respuestas alucinadas respecto a política**, contexto caducado, acciones peligrosas) no son fallos primarios del modelo, sino de la **plataforma que no garantiza**:

- Integridad y frescura del **contexto ensamblado** (RAG, APIs, historial).
- **Límites y políticas de ejecución** (coste, tiempo, herramientas).
- **Configuración versionada y reversible** ante incidentes.
- **Observabilidad** que distingue fallo de contexto vs fallo de razonamiento.
- **Gobernanza** (auditoría, permisos, ownership).

Por eso el ARS está inspirado en el **ML Test Score** (Breck et al., Google): no “¿el modelo está bien?” sino **“¿el sistema alrededor mantiene el comportamiento aceptable?”**.

---

## 2. Estructura: 28 tests en 4 dimensiones

| Dimensión | Tests | Temática |
|-----------|-------|-----------|
| **1** | 1–7 | Contexto e integridad de datos (entrada al modelo, retrieval, poisoning, PII…) |
| **2** | 8–14 | Desarrollo y arquitectura del agente (tools, límites, estado, autorización, reproducibilidad) |
| **3** | 15–21 | Infra y orquestación (config as code, canary/rollback, coste/carga, respuesta a incidentes) |
| **4** | 22–28 | Monitoreo y gobernanza (trazas, evals, herramientas, outcomes, drift, auditoría organizativa) |

Cada **test** debe recibir una puntuación **individual** antes de sumar.

---

## 3. Escala de puntuación por test

| Score | Significado (según artículo) |
|------|------------------------------|
| **0** | No implementado — la capacidad no existe como propiedad **de plataforma**. |
| **0.5** | Parcial — existe pero es **manual, inconsistente**, o **sin monitorización**/refuerzo operativo suficiente. |
| **1** | Completo para el criterio — **automatizado**, **monitorizado** y **reforzado** a nivel **plataforma** (no solo en un equipo o script ocasional). |

**Score total máximo:** 28 puntos (**suma** de los 28 tests).

> El artículo insiste en que lo importante no es tanto el número global como **el mapa**: una puntuación intermedia puede ocultar un **agujero grande** en contexto u orquestación.

---

## 4. Cómo interpretar el score total

Rangos sugeridos en el texto (traducción al uso interno):

| Total | Interpretación típica |
|-------|-------------------------|
| **0–7** | **Experimentación** — sin infraestructura de producción adecuada para agentes; no usar con usuarios reales ni efectos graves. |
| **8–14** | **Desarrollo** — piezas sí, aplicación irregular; debe guiar **inversión por dimensión**. |
| **15–21** | **Fundamentos de producción** — la plataforma ofrece **garantías significativas**; posible aumento gradual de autonomía bajo supervisión. |
| **22–28** | **Madurez operativa** — agentes como **primera clase**: ciclo de vida, métricas, reversión y gobierno alineados. |

---

## 5. Lista de chequeo estable — reproducir una re-análisis

Para poder **comparar** una ejecución con otra (trimestral, ante release mayor, después de proyecto de seguridad):

### 5.1 Concretar alcance del snapshot

1. **`git`** — anotar `commit SHA` **y** fecha, y si el resultado aplica solo a código o también a cómo está desplegado (p. ej. “Langfuse ON en staging”).
2. **Versión producto** — leer el fichero [`VERSION`](../VERSION) en la raíz del paquete `gratiamesh/`, si existe en la revisión evaluada.

### 5.2 Rellenar la matriz 28×1

- Usar la tabla del informe como plantilla (`INFORME_AGENT_RELIABILITY_SCORE_GRATIAMESH.md`) o una hoja de cálculo con columnas: `test_id`, `score`, `notas`, `evidence_path` (ficheros o rutas REST).
- **Regla de consistencia:** si dos revisores discrepán, usar **conservadores** (= más bajo) salvo evidencia inequívoca documentada.

### 5.3 Evidencias mínimas por tipo

| Tipo de evidencia | Ejemplos en GratiaMesh |
|-------------------|-------------------------|
| Código | Rutas bajo `gratiamesh/backend/`, tests en `gratiamesh/backend/tests/` |
| Configuración | `app_settings`, variables de entorno documentadas en `.env.example` |
| Operación | Runbooks, capturas de dashboards (externas al repo, enlazar en ticket o anexo privado)
| Org | Owner del agente, on-call — documento vivo (Confluence/notion/email de acuerdo) |

### 5.4 Comandos típicos de verificación automatizada

Desde la raíz del paquete; **ajustar** según Makefile vigente:

```bash
cd gratiamesh && make test-backend
```

Tests frontend/E2E según lo definido en el propio Makefile y README cuando se valide el stack completo.

### 5.5 Documentar diff entre dos corridas

- Tabla corta **antes / después**: total, score por dimensión, lista de tests **que subieron o bajaron** y causa (commit, feature, proceso).
- Si el total **cae**, explicar **regresión** (pérdida real de seguridad/contexto/eval vs criterios más **estrictos** en nueva revisión).

---

## 6. Lista compacta — los 28 tests por nombre corto

Uso rápido al rellenar la matriz (detalle conceptual en artículo y en informe GratiaMesh):

| ID | Idea |
|----|------|
| 1 | Validación de fuentes de contexto |
| 2 | Medición de calidad de retrieval |
| 3 | Cumplimiento de frescura de contexto |
| 4 | Validación de esquema de entrada (pipeline de contexto) |
| 5 | Mapeo de dependencias de datos |
| 6 | Detección de envenenamiento / poisoning de contexto |
| 7 | Privacidad y PII en el ensamblado |
| 8 | Versionado de schemas de herramientas |
| 9 | Guardrails de ejecución |
| 10 | Límites deterministas orquestador vs agente |
| 11 | Estrategias de fallback y degradación |
| 12 | Contratos de gestión de estado |
| 13 | Autorización de acciones |
| 14 | Garantías de reproducibilidad |
| 15 | Configuración como código |
| 16 | Canary de configuración de agente |
| 17 | Rollback como configuración |
| 18 | Paridad eval / producción |
| 19 | Gestión de recursos y coste |
| 20 | Escalabilidad y gestión de carga |
| 21 | Infraestructura de respuesta a incidentes |
| 22 | Observabilidad del razonamiento (trazas) |
| 23 | Pipelines de evaluación extremo a extremo |
| 24 | Monitoreo de ejecución de herramientas |
| 25 | Seguimiento de outcomes y feedback |
| 26 | Detección de deriva |
| 27 | Control de acceso y auditoría |
| 28 | Preparación organizacional (ownership / on-call) |

---

## 7. Comparación estable con otros artefactos

- Si existe contenido paralelo sobre el mismo codebase bajo otro nombre de producto (“SofIA Light”), tratarlos como **misma línea base de código**: el ARS debe ser **consistente** salvo cambios objetivos documentados.

---

## Referencias citadas por el artículo

1. Breck et al. — *The ML Test Score* (Google, 2017)  
2. Sculley et al. — *Hidden Technical Debt in Machine Learning Systems* (2015)  
3. Zinkevich — *Rules of Machine Learning* (Google, 2017)  
4. Anthropic — *Building Effective Agents* (2024)  
