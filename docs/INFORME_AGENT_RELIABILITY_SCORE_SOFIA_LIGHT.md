# Informe base: Agent Reliability Score para evaluar SofIA Light

**Fuente marco:** [The agent reliability score: What your AI platform must guarantee before agents go live](https://platformengineering.org/blog/the-agent-reliability-score-what-your-ai-platform-must-guarantee-before-agents-go-live)  
**Objetivo:** aplicar el marco de 28 tests a `gratiamesh` (estado actual del repo) y proponer un plan de evolución.  
**Fecha:** abril 2026

## Resumen ejecutivo

`gratiamesh` ya incorpora bases útiles para confiabilidad operativa:

- auth con sesión/cookies y API keys para `/raw`
- rate limiting por actor + límite global
- control de concurrencia upstream
- auditoría y trazas (Logfire/Langfuse/LangSmith)
- alertas internas y métricas básicas

Pero todavía está en etapa de **desarrollo de capacidades de plataforma agentic**: faltan controles fuertes de calidad/frescura de contexto en tiempo real, evaluación continua, drift/outcomes, canary/rollback de configuración de agentes, y guardrails duros de coste.

## Escala de scoring usada

| Score | Significado |
|---|---|
| 0 | No implementado. |
| 0.5 | Parcial: existe, pero manual, incompleto o no monitorizado de forma robusta. |
| 1 | Implementado de forma automatizada y gobernada por plataforma. |

Máximo total: `28`.

## Resultados preliminares SofIA Light

Alcance de esta evaluación:

- Basada en evidencia del repo `gratiamesh` (backend/frontend/docs/features/tests/Makefile).
- No incluye confirmación de operación real en producción (dashboards vivos, on-call formal, SLO auditados externamente).
- Scoring conservador cuando la evidencia no es explícita.

### Score preliminar total

- **Score total estimado:** `11.5 / 28`
- **Nivel:** `Desarrollo (8-14)`
- **Lectura rápida:** buena base de seguridad/observabilidad para una versión light, pero todavía sin varios contratos críticos de fiabilidad agentic a nivel plataforma.

### Score por dimensión

| Dimensión | Tests | Score | Máximo |
|---|---:|---:|---:|
| Contexto y datos | 1-7 | 2.5 | 7 |
| Desarrollo y arquitectura | 8-14 | 3.5 | 7 |
| Infraestructura y orquestación | 15-21 | 2.5 | 7 |
| Monitoreo y gobernanza | 22-28 | 3.0 | 7 |
| **Total** | 1-28 | **11.5** | **28** |

## Matriz de 28 tests para SofIA Light

| ID | Dimensión | Score | Estado en SofIA Light (resumen) |
|---|---|---:|---|
| 1 | Contexto y datos | 0.5 | Hay validaciones de embeddings y estructura en Knowledge, pero no contrato global de validación de contexto ensamblado online. |
| 2 | Contexto y datos | 0.0 | Sin medición continua explícita de retrieval quality con alertas de degradación. |
| 3 | Contexto y datos | 0.5 | Controles parciales (validación/probe), sin política global de frescura TTL por contexto recuperado en inferencia. |
| 4 | Contexto y datos | 0.5 | Buen uso de esquemas (Pydantic/OpenAPI), cobertura parcial de validación integral para todo el pipeline de contexto. |
| 5 | Contexto y datos | 0.5 | Hay auditoría/trazas, no dependency mapping dinámico completo de fuentes por interacción. |
| 6 | Contexto y datos | 0.0 | No se observa capa explícita de detección de context poisoning/prompt injection para RAG. |
| 7 | Contexto y datos | 0.5 | Controles de seguridad y buenas prácticas, pero sin pipeline central explícito de redacción PII pre-inferencia. |
| 8 | Desarrollo y arquitectura | 0.5 | Contratos de entrada razonables, sin versionado formal de schemas de tools con compatibilidad automática. |
| 9 | Desarrollo y arquitectura | 0.5 | Rate limit + concurrencia ayudan, pero faltan límites duros completos por agente (coste/recursión/tool calls). |
| 10 | Desarrollo y arquitectura | 0.0 | Fronteras deterministas agente/plataforma aún no formalizadas como política global. |
| 11 | Desarrollo y arquitectura | 0.5 | Hay manejo de errores y patrones parciales, sin catálogo formal de fallback/degradación por dependencia crítica. |
| 12 | Desarrollo y arquitectura | 0.5 | Estado de sesión existe, pero no contrato integral de lifecycle de memoria conversacional agentic. |
| 13 | Desarrollo y arquitectura | 1.0 | Auth middleware + admin enforcement + API key flow para `/raw` muestran control de autorización sólido para superficie actual. |
| 14 | Desarrollo y arquitectura | 0.5 | Trazabilidad útil, pero reproducibilidad forense completa de interacción agentic (prompt/tools/context snapshot) no está cerrada. |
| 15 | Infraestructura y orquestación | 0.5 | Config en código y docker/compose; parte de config agentic aún runtime/DB sin gobernanza completa as-code. |
| 16 | Infraestructura y orquestación | 0.0 | Sin evidencia de canary de configuraciones agentic con auto-rollback por métricas. |
| 17 | Infraestructura y orquestación | 0.5 | Hay mecanismos operativos básicos, sin rollback declarativo inmediato de config agentic completa. |
| 18 | Infraestructura y orquestación | 0.0 | Sin control explícito continuo de skew eval-producción. |
| 19 | Infraestructura y orquestación | 0.5 | Métricas y visibilidad parcial; faltan budget caps duros por interacción/agente y alertado de gasto específico. |
| 20 | Infraestructura y orquestación | 0.5 | Concurrencia/rate-limit presentes; falta estrategia madura de carga por interacciones agentic largas/prioridades. |
| 21 | Infraestructura y orquestación | 0.5 | Hay controles operativos y tareas en background, sin kill-switch dedicado por agente/flujo crítico. |
| 22 | Monitoreo y gobernanza | 0.5 | Buen tracing técnico (Logfire/Langfuse/LangSmith), pero no trazado pleno de razonamiento+contexto para todas las rutas agentic. |
| 23 | Monitoreo y gobernanza | 0.5 | Hay tests/evaluaciones parciales, no pipeline continuo e2e de evaluación en runtime productivo. |
| 24 | Monitoreo y gobernanza | 0.5 | Observabilidad de llamadas existe, pero faltan SLI/SLO por tool/dependencia con alertado sistemático. |
| 25 | Monitoreo y gobernanza | 0.0 | No se observa loop formal de outcomes de negocio (reapertura/escalado/CSAT). |
| 26 | Monitoreo y gobernanza | 0.0 | No se evidencia drift detection formal para consultas/corpus/APIs/salida de agentes. |
| 27 | Monitoreo y gobernanza | 1.0 | Auditoría, auth y control de acceso bien implantados para el alcance actual. |
| 28 | Monitoreo y gobernanza | 0.5 | Hay base técnica/documental, pero no evidencia cerrada de ownership/on-call por agente en operación real. |

## Plan de evolución propuesto para SofIA Light

Objetivo: pasar de `11.5` a `>=18` en dos ciclos, priorizando riesgo real.

### Fase 1 (0-30 días): blindaje mínimo de plataforma

- **Meta de score:** +2.0 a +3.0
- **Foco:** tests 1, 3, 9, 22

Entregables:

- Context gateway mínimo para validar contexto recuperado (edad, origen, formato).
- Guardrails básicos por request: máximo tool calls/pasos, timeout total y stop explícito.
- Estandarizar trazas de agent flow para incluir contexto usado + decisión final.
- Métrica base por interacción: latencia, tokens, errores, coste estimado.

Validación recomendada:

- `cd gratiamesh && make test-backend`
- `cd gratiamesh && make test-front`
- `cd gratiamesh && make dev-e2e` (stack) + `cd gratiamesh && make test-e2e`

### Fase 2 (30-60 días): calidad de retrieval y control de riesgo operativo

- **Meta de score:** +2.0
- **Foco:** tests 2, 6, 19, 24

Entregables:

- Benchmarks automáticos de retrieval (dataset fijo + alerta por caída de calidad).
- Filtros anti-prompt-injection/context poisoning en contenido recuperado.
- Cost governance: límites por interacción, usuario y agente; alertas por anomalía.
- SLI/SLO por dependencias críticas (LLM provider, vector backend, storage, datasource probe).

Validación recomendada:

- Añadir suite de regression de retrieval y ejecutar con `make test-backend`.
- Escenarios de sobrecarga/errores en e2e con `make dev-e2e` + `make test-e2e`.

### Fase 3 (60-90 días): despliegue seguro y evaluación continua

- **Meta de score:** +2.0 a +3.0
- **Foco:** tests 16, 17, 18, 23

Entregables:

- Canary de configuraciones de agentes/prompts/tools con comparación contra baseline.
- Rollback declarativo rápido de configuración (no solo despliegue de imagen).
- Paridad eval-prod: telemetría de divergencia entre entorno de pruebas y runtime.
- Pipeline continuo de evaluación e2e (offline + smoke online).

Validación recomendada:

- Pipeline CI/CD dedicado para `gratiamesh` con gates de evaluación.
- Smoke de rollback y canary como checklist operativo por release.

### Fase 4 (90-180 días): gobernanza de outcomes y madurez operativa

- **Meta de score:** alcanzar `18-21` (Production foundations)
- **Foco:** tests 25, 26, 28

Entregables:

- Outcome loop: señales de éxito/fracaso real (reapertura, escalado humano, feedback).
- Drift program: detección periódica en queries, corpus, comportamiento y dependencias.
- Modelo organizativo formal: owner por agente, on-call, runbooks, comité de cambios.

Validación recomendada:

- KPI mensual de fiabilidad agentic en dashboard ejecutivo.
- Revisiones trimestrales con re-score completo de los 28 tests.

## Backlog priorizado (top 10 acciones) — detallado

Cada ítem indica **por qué importa**, **qué entregar**, **tests ARS** que suben y **cómo validar**. El orden refleja impacto en riesgo (contexto malo y ejecución descontrolada suelen preceder a optimización de despliegue).

### 1. Context validation layer (knowledge / chat / raw)

- **Por qué:** La mayoría de fallos “de agente” en producción vienen de contexto inválido, incompleto o mal formateado, no del modelo. Hoy el RAG ensambla snippets en un system prompt sin un contrato único de calidad en el borde.
- **Qué entregar:** Un paso de plataforma (antes de llamar al LLM) que valide: tamaño máximo del contexto, presencia mínima de metadatos (origen, `document_id`, timestamp si existe), rechazo de bloques vacíos o truncados sospechosos, y registro de rechazos en auditoría/trazas.
- **Tests ARS:** 1 (validación de fuentes), 4 (esquema de entradas al ensamblado), parcialmente 5 (visibilidad de qué entró al modelo).
- **Validación:** pruebas unitarias en el servicio de `knowledge_chat_completion` / rutas equivalentes; `make test-backend`; revisar en Logfire/Langfuse que los rechazos aparecen como eventos explícitos.

### 2. Execution caps (pasos, tiempo, llamadas, coste)

- **Por qué:** Sin límites duros, un bucle de reintentos, un stream largo o un grafo futuro con herramientas puede consumir tokens y tiempo sin fin; es el “runaway process con tarjeta de crédito” del artículo.
- **Qué entregar:** Límites configurables por request o por agente: tiempo máximo de inferencia, `max_tokens` acotado por defecto, y (cuando existan tools o grafos más complejos) tope de iteraciones o llamadas externas. Respuesta estructurada al cortar (no solo timeout genérico).
- **Tests ARS:** 9 (guardrails de ejecución), 19 (gestión de coste/recursos), 20 (carga) en parte.
- **Validación:** tests que simulen peticiones largas o parámetros extremos; `make test-backend`; métricas que muestren cortes por límite, no solo errores 500.

### 3. Retrieval evaluation job recurrente con umbrales

- **Por qué:** La calidad del retrieval se degrada con el tiempo (corpus, embeddings, consultas); medir solo en desarrollo deja ciego el sistema en producción.
- **Qué entregar:** Job programado (o tarea en el `alerting_engine` / scheduler) que ejecute un conjunto fijo de consultas golden contra cada knowledge crítico, calcule métricas (p. ej. recall@k, score medio, tasa de “sin resultados”) y dispare alerta si cruzan umbral. Persistir histórico mínimo en SQLite o en métricas.
- **Tests ARS:** 2 (medición de calidad de retrieval), 26 (drift como señal de degradación de retrieval).
- **Validación:** dataset de eval en repo; `make test-backend` con tests del job; regla de alerta o log estructurado verificable.

### 4. Detección de contenido malicioso en chunks (context poisoning)

- **Por qué:** Documentos o metadatos en el vector store pueden contener instrucciones que el modelo obedecerá como contexto; es un vector de ataque distinto del prompt del usuario.
- **Qué entregar:** Capa de saneamiento o scoring de riesgo en textos recuperados (listas de patrones, heurísticas, opcionalmente modelo clasificador ligero), con decisión: descartar chunk, marcar en traza o bloquear la respuesta automática.
- **Tests ARS:** 6 (context poisoning).
- **Validación:** tests con fixtures de chunks “maliciosos”; comprobar que no llegan al prompt o quedan auditados; revisión de seguridad breve.

### 5. Coste por interacción y budget caps por actor

- **Por qué:** El coste varía mucho por interacción; sin tracking y topes, un solo usuario o agente puede disparar el presupuesto.
- **Qué entregar:** Estimación de tokens/coste por request (aprovechando respuestas del proveedor o conteo local), agregación por usuario/API key/agente, límites diarios o por interacción y respuesta clara al exceder (429 o mensaje de política).
- **Tests ARS:** 19 (recursos y coste), refuerzo de 9.
- **Validación:** tests con mocks de usage; dashboard o export Prometheus + consulta; política documentada en Settings o en runbook.

### 6. SLI/SLO por herramienta y dependencia (y alertas)

- **Por qué:** Cuando “el agente va mal”, a menudo es una dependencia (LLM, Chroma, pgvector, probe de datasource) la que degradó; hay que verlo en la herramienta, no solo en el chat.
- **Qué entregar:** Definir SLI (latencia p95, tasa de error, disponibilidad de probe) por componente crítico; umbrales y alertas reutilizando el motor de alertas existente o métricas Prometheus; runbook de “qué mirar primero”.
- **Tests ARS:** 24 (monitoreo de ejecución de tools/integraciones), 11 (degradación ante fallos) como consecuencia.
- **Validación:** reglas de alerta en BD o config; `make test-backend` para el motor; simulación de fallo (p. ej. URL inválida) y verificación de firing.

### 7. Canary de configuración para agentes y prompts

- **Por qué:** Cambiar prompt o parámetros de agente sin tráfico gradual provoca regresiones silenciosas de calidad que no siempre se ven en latencia o errores HTTP.
- **Qué entregar:** Mecanismo para dirigir un porcentaje de tráfico (o usuarios de prueba) a una “versión candidata” de configuración (prompt, temperatura, modelo), comparar métricas de calidad/coste con baseline y abortar o promover automáticamente según reglas.
- **Tests ARS:** 16 (canary de configuración).
- **Validación:** entorno de staging con dos revisiones; pruebas de regresión sobre el mismo conjunto de prompts; documentación del criterio de éxito.

### 8. Rollback declarativo de configuración

- **Por qué:** En incidente, “volver atrás” debe ser segundos/minutos, no reconstruir imagen o editar a mano filas sin trazabilidad.
- **Qué entregar:** Versionado de snapshots de configuración (agents, LLMs defaults, reglas) con comando o API “aplicar versión N”; historial auditable; integración con export/import JSON ya existente si encaja.
- **Tests ARS:** 17 (rollback como configuración), complementa 15 (config as code si el historial vive en Git o artefactos versionados).
- **Validación:** drill: cambiar config → detectar fallo → rollback en < X minutos; test automatizado que restaura snapshot.

### 9. Pipeline de evaluación continua E2E (regresión agentic)

- **Por qué:** El comportamiento del agente cambia sin desplegar código (datos, proveedor, modelo remoto); solo CI en merge no basta.
- **Qué entregar:** Suite de escenarios (chat con knowledge, agent con system prompt, streaming) ejecutada nightly o en cada release; umbrales de éxito; integración opcional con CI del repo `gratiamesh`.
- **Tests ARS:** 23 (eval E2E), 18 (paridad eval-prod si se comparan entornos).
- **Validación:** `make test-e2e` ampliado o job dedicado; artefactos de resultados (JUnit/HTML) guardados.

### 10. Outcome tracking y ownership / on-call por agente

- **Por qué:** Sin señal de si la respuesta “sirvió” en el mundo real, solo se mide actividad, no efectividad; sin owner claro, los incidentes se diluyen entre equipos.
- **Qué entregar:** Captura mínima de feedback (thumbs, etiqueta de resolución, o integración con sistema externo); KPIs por agente; asignación explícita de owner y documento de guardia/runbook por agente crítico.
- **Tests ARS:** 25 (outcomes), 28 (preparación organizacional).
- **Validación:** definición de 1-2 KPIs en dashboard; simulacro de incidente con rol asignado; revisión trimestral en el re-score ARS.

### Resumen de priorización

| Prioridad | Ítems | Enfoque |
|-----------|--------|---------|
| P0 (riesgo inmediato) | 1, 2, 4 | Contexto válido, ejecución acotada, anti-abuso en RAG |
| P1 (operación) | 3, 5, 6 | Retrieval estable, coste predecible, dependencias visibles |
| P2 (cambio seguro) | 7, 8, 9 | Despliegue y evaluación sin sorpresas |
| P3 (madurez) | 10 | Producto y organización alineados con la métrica correcta |

## Cierre

`gratiamesh` tiene una base técnica muy buena para una versión compacta (seguridad, auth, observabilidad y operación local).  
El salto a madurez agentic no depende de “más modelo”, sino de cerrar contratos de plataforma: calidad de contexto, guardrails, evaluación continua y gobernanza de outcomes.

