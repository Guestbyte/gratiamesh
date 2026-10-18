# Evaluación: NASA/JPL Power of Ten aplicado a GratiaMesh

> Investigación: 2026-10-11. Estado: propuesta técnica; no autoriza por sí sola cambios de código ni re-priorización de producto.

## Resumen ejecutivo

La referencia solicitada `LordMoMa/Ai_skills` aparece en GitHub como `LordMoMA/AI_skills`; publica `/nasa-code` (Claude Code) y `$nasa-code` (Codex), una auditoría de 12 reglas que adapta el *Power of Ten* de Gerard J. Holzmann para revisar código asistido por IA.[1][2][3]

No son “12 reglas oficiales de NASA”: las diez originales de JPL fueron diseñadas principalmente para hacer C de software crítico más acotado y analizables; la skill cambia o elimina reglas específicas de C y añade controles de revisión de código generado por IA.[2][4]

GratiaMesh puede aprovechar el enfoque, pero no debe copiarlo literalmente ni presentarse como certificado o conforme a NASA. GratiaMesh es una plataforma Go/API/worker de uso general; las reglas C sobre preprocesador y punteros no aplican, la prohibición de asignación dinámica no es realista para Go, y “dos assertions por función” o un tope rígido de 60 líneas producirían falsos positivos. Recomiendo adoptar un subconjunto basado en riesgo: límites verificables, validación en fronteras de confianza, tratamiento explícito de errores, ciclo de vida de recursos, pruebas de fallos y análisis estático verificable.

La normativa NASA vigente sirve como referencia de proceso, no como obligación automática para GratiaMesh.

- **Aplicabilidad:** NPR 7150.2D aplica a NASA y a contratistas/acuerdos en la medida en que sus requisitos se incorporen; gradúa rigor por clasificación de software y tailoring aprobado.[5][6]
- **Requisitos de ingeniería:** en el contexto NASA, SWE-061 exige seleccionar/definir/seguir un estándar de codificación y SWE-135 exige análisis estático durante desarrollo y pruebas; no prescribe Power of Ten para toda aplicación.[7]
- **Assurance:** NASA-STD-8739.8B aparece activa y define un proceso sistemático de Software Assurance, Software Safety e IV&V para software creado, adquirido o mantenido por/para NASA.[8]
- **Guía de codificación:** el SWEHB vigente presenta controles como flujo simple, límites, ámbito mínimo, validación de parámetros y comprobación de retornos, y promueve estándares verificables con herramientas.[9]

## Qué reglas son

### Las diez reglas originales de Holzmann

El listado resume el artículo original de Holzmann, que presenta diez reglas para software crítico y orienta varias de ellas a verificabilidad estática en C.[4]

| # | Regla original, resumida | Aplicación literal a GratiaMesh |
|---|---|---|
| 1 | Simplificar el flujo de control; en el original se excluyen `goto`, `setjmp`/`longjmp` y recursión directa o indirecta. | Parcial. Evitar recursión no acotada y controlar la delegación de agentes; no prohibir patrones Go idiomáticos sin riesgo demostrado. |
| 2 | Cada bucle debe tener un límite superior fijo demostrable; el trabajo deliberadamente infinito debe demostrarse no terminante de forma controlada. | Alta. Limitar rondas de tools/agentes, reintentos, paginación, lectura/extracción, fan-out y duración. |
| 3 | No asignar memoria dinámica después de inicialización. | No literal en Go. Traducir a límites de bytes, concurrencia, colas, contexto/timeout y backpressure. |
| 4 | Mantener funciones suficientemente cortas para entenderlas; el artículo usa ~60 líneas como referencia. | Media. Usar 60 líneas como señal de revisión, no como error automático ni criterio único. |
| 5 | Promediar al menos dos assertions por función, con tests puros y recuperación explícita si fallan. | No literal. Preferir validación de entradas/invariantes y errores explícitos; no insertar `panic` ni assertions artificiales en producción Go. |
| 6 | Declarar datos en el ámbito más pequeño posible. | Alta. Limitar estado mutable compartido y preferir dependencias/parámetros explícitos. |
| 7 | Comprobar retornos no-void y validar parámetros dentro de cada función. | Muy alta en Go. No ignorar `err` de DB, red, almacenamiento o seguridad; excepciones best-effort deben justificarse y observarse. |
| 8 | Restringir el preprocesador de C a includes y macros simples. | No aplicable al lenguaje Go; evitar que build tags y feature flags creen combinaciones difíciles de probar. |
| 9 | Restringir dereferencias de punteros y prohibir function pointers. | No literal en Go. Revisar nil, ownership/aliasing, goroutines y carreras; los punteros y funciones de primera clase son idiomáticos. |
| 10 | Compilar sin warnings con opciones estrictas y usar analizadores estáticos regularmente. | Muy alta. Aplicar `go vet`, `staticcheck`, pruebas y escáneres de seguridad con gates que fallen de forma accionable. |

El propio artículo explica que las reglas son deliberadamente estrictas para código crítico y que el conjunto no pretende ser exhaustivo; también explica que varias reglas aumentan verificabilidad estática y reducen clases de errores.[4]

### La adaptación de `LordMoMA/AI_skills`

La skill conserva la intención de simplicidad y límites, pero convierte el checklist en 12 controles de auditoría: (1) flujo lineal, (2) bucles acotados, (3) liberar recursos, (4) una tarea por función/~60 líneas, (5) validar supuestos, (6) no tragar errores, (7) limitar estado mutable, (8) visibilizar efectos laterales, (9) evitar capas de magia, (10) warnings/análisis que bloqueen, (11) revisar artefactos de IA línea a línea y (12) acompañar producción con pruebas de fallos.[2][3]

Los controles 11–12 y varias reglas de legibilidad/error handling son la extensión del autor para código generado por IA; no son reglas literales del documento original de JPL.[2][4] La severidad (Critical/High/Medium) de la skill es una heurística de revisión, no una clasificación de riesgos certificada por NASA.

## Relevancia para GratiaMesh

La plataforma procesa requests no confiables, datos/contenidos de usuarios, llamadas a LLMs y herramientas externas, ingestión de archivos, colas asíncronas y configuración de despliegue. Por eso las reglas de recursos, límites, errores y validación sí ayudan, especialmente en `internal/handlers`, `internal/agentrun`, `internal/agents`, `internal/jobs`, `internal/tools`, `internal/datasources`, `internal/ssrf` y `internal/extraction`.

Ya hay controles compatibles que conviene reutilizar, no duplicar: límites y guardrails de ejecución, kill-switch/circuit breaker, SSRF y autorizaciones reforzadas, límites de ingestión, fuzzing/property tests, tests Go, `make lint` (`go vet` + `staticcheck`) y objetivos Trivy. El Makefile contiene `make fuzz`, `make test`, `make lint` y `make trivy-security`; la exploración del repo encontró un workflow GitHub de landing pages, no un gate general de Go/seguridad. La incorporación de cualquier gate nuevo debe partir de una línea base y del triage de findings, no de hacer fallar CI por todo el backlog preexistente.

### Reglas con mayor valor

1. **Loops y recursos acotados (Power of Ten 2–3; adaptación 2–3).** Aplicar en ejecución de agente/tool, retries de proveedor, jobs, uploads/extraction, paginación y fan-out. Cada operación necesita límites adecuados de iteraciones, bytes, tiempo, concurrencia o memoria; no basta un límite abstracto de “un loop”.
2. **Validación + errores explícitos (5–7).** Validar parámetros y ownership al entrar; verificar schemas antes de ejecutar tools con efectos; propagar o registrar errores. En operaciones best-effort, documentar por qué se ignora el error y qué métrica/log comprueba el resultado.
3. **Pruebas off-nominal y TDD (11–12).** Cubrir entradas inválidas, dueño equivocado, DB/LLM/HTTP caído, timeout/cancelación, 429/5xx, límites exactos y excedidos, migraciones y rollback. El NASA handbook trata pruebas off-nominal como respuesta ante entradas fuera de rango, fallos externos y condiciones inesperadas.[11]
4. **Recursos y estados observables.** Medir recursos que importan (CPU, memoria, colas, workers, reintentos, timeouts) y establecer márgenes; NASA-HDBK/SWEHB recomienda elegir recursos según el sistema, no medir indiscriminadamente todo.[10]
5. **Análisis estático y revisión de cambios IA (10–12).** Mantener gates con exit code no-cero; revisar el diff completo, sus líneas cambiadas y sus pruebas, con auditoría humana independiente para cambios de seguridad/ejecución.

### Reglas que no conviene imponer mecánicamente

- No convertir “60 líneas” en bloqueo general. Úselo para localizar funciones difíciles en paths de authz, tool dispatch, datasources y persistencia.
- No exigir dos `assert` por función ni reemplazar manejo de errores Go con panics; exigir invariantes explícitas y comportamiento definido.
- No trasladar las prohibiciones C de preprocesador/punteros a Go; revisar en cambio nil, estado compartido, race conditions y complejidad de configuración.
- No prohibir toda asignación dinámica o toda concurrencia en un backend web. Definir límites y comportamiento bajo presión, preservar cancelación y backpressure.
- No etiquetar una violación estilística como Critical sin escenario de fallo, exposición, frecuencia y mitigación concreta.

## Plan de ajustes posibles

Este plan propone un perfil GratiaMesh inspirado en NASA/JPL; **no declara conformidad NASA** y no autoriza por sí mismo cambios de código. NASA clasifica software considerando uso, criticidad, dependencia humana, complejidad e inversión; GratiaMesh solo debe usar esa clasificación formal si un contrato, cliente o despliegue lo requiere.[5][6]

| Prioridad | Ajuste propuesto | Alcance inicial | Criterio de aceptación |
|---|---|---|---|
| P1, proceso | Añadir a la skill local una matriz Go/GratiaMesh derivada, que prohíba equivalencias literales incorrectas y use revisión diff-scoped. | Skill `gratiamesh-local-dev`; se realiza con este encargo. | El revisor distingue reglas NASA originales, extensiones `nasa-code` y traducciones Go; findings llevan escenario, archivo/línea y prueba/mitigación. |
| P1, seguridad | Pilotar una auditoría corta de paths de alto impacto: authz/owner, ejecución de tools, datasource/SSRF, upload/extraction, colas/retries. | `internal/handlers`, `agentrun`, `tools`, `datasources`, `ssrf`, `extraction`, `jobs`. | Matriz de trust boundary y caso de fallo por flujo; priorización por riesgo real; no se abren refactors masivos por estilo. |
| P2, CI | Consolidar `go vet`/`staticcheck`; evaluar `govulncheck` y Trivy en CI después de triage y aceptación de baseline. | Workflows + Makefile; scanners y findings existentes. | CI bloquea regresiones nuevas verificadas; findings existentes tienen dueño/excepción/plan explícito; tarea del scanner no deja la rama principal permanentemente roja. NPR 7150.2D incluye selección de estándar, análisis estático y pruebas unitarias dentro de su ámbito NASA.[7] |
| P2, robustez | Establecer límites de trabajo por operación y probar límites/degradación. | Tools/agents, provider retries, jobs, file ingestion, datasource probes y búsqueda. | Tests exact-limit/over-limit, timeout/cancelación, DB/upstream down y no-owner; límites configurables con defaults seguros. |
| P3, recursos | Revisar la exposición operativa de métricas y límites para CPU/memoria/concurrencia/colas; elegir un conjunto corto medible. | Prometheus/Operate, workers/autoscaler, runbook bare metal. | Un test de carga acotado valida margen y comportamiento de backpressure en VM pequeña; sin convertir límites de la VM de desarrollo en requisitos del producto. |
| P3, mantenibilidad | Usar complejidad/función larga/estado global como señales para revisión selectiva. | Paquetes críticos tocados por cambios, no todo el monorepo. | No hay hard gate genérico de líneas; excepción o refactor solo cuando reduce riesgo o costo real de revisión. |

### Secuencia recomendada

1. Registrar en backlog la propuesta como investigación/plan, no como wave ejecutable automática.
2. Aprobar con PO el perfil mínimo y los paquetes críticos antes de cambiar gates o roadmap.
3. Pilotar la matriz sobre un diff pequeño de `agentrun` o `tools`; medir falsos positivos y tiempo de revisión.
4. Triage de los hallazgos de dependencias/Trivy existentes; solo después decidir si el gate es bloqueante o inicialmente informativo.
5. Ejecutar ajustes de código en serie y con el flujo existente de TDD, QA, docs, commit y push.

### Hallazgo del piloto local — autenticación (2026-10-12)

| Área | Hallazgo y riesgo | Acción | Verificación | Estado |
|---|---|---|---|---|
| Login Argon2id | Los hashes válidos de Argon2id con `t=1` seguían usándose indefinidamente tras autenticar; si se filtraba la base, conservaban una política más débil. Prioridad P1; impacto medio-alto en la resistencia ante robo de hashes. | Rehash solo después de verificar correctamente, con política actual `t=2`; escritura compare-and-swap para no pisar un cambio/reset concurrente. | Test de hash actual, login válido, contraseña inválida y carrera de actualización; `go test` focalizado en `internal/auth` y `internal/handlers`. | Corregido en el piloto; no implica conformidad NASA. |
| Tool/LLM boundary | El despacho aceptaba argumentos sin validación JSON Schema confiable; conversión a `float64` podía redondear enteros, round-trip de Eino perdía keywords y un exponente JSON extremo podía panic en la dependencia. Stream acumulaba respuestas y argumentos sin límites agregados y silenciaba errores del Scanner. | Validar el schema original con `UseNumber`; rechazar `|exponente| > 10.000` en args/schema; límite 1 MiB por argumentos/schema y 16 MiB por respuesta; acotar hash y doom-loop; propagar errores SSE. El hash de auditoría de args >1 MiB cubre solo el prefijo de 1 MiB (no sirve como identificador único); el tool se rechaza antes del despacho. | Tests de esquema/precisión, exponente, despacho sin efectos, límite de args/body/SSE, CRLF y líneas grandes; `go test` serial en `internal/agents` y `internal/llmgateway`; revisión independiente. | Corregido y revisado en el piloto; no implica conformidad NASA ni despliegue. |

El piloto revisó login/auth y dispatch/stream de tools; los tests focalizados pasan. La revisión adicional abajo cubre parcialmente SSRF, extracción y jobs, pero no constituye auditoría completa ni declaración de conformidad.

### Revisión adicional de código — alcance parcial (2026-10-12)

Revisión manual de los paths indicados; sin explotación activa, cambios de código ni despliegue. Verificación ejecutada: `GOMAXPROCS=1 go test -p 1 ./internal/ssrf ./internal/extraction -count=1` (ambos paquetes pasan).

| ID | Prioridad | Evidencia y escenario | Recomendación / verificación |
|---|---|---|---|
| REL-EXTRACT-01 | P2 · impacto medio, condicionado a configuración administrativa | `internal/extraction/ocr_bifrost.go:39-66` asigna defaults y limita `Concurrency` a 8, pero no limita el valor positivo de `MaxImages`; `extractPDFImages` acumula imágenes de hasta 8 MiB (`:236-268`) y el mismo límite alimenta OCR de PDF escaneado (`internal/extraction/pdf_cpu.go:145-150`). `PatchAppSettings` exige admin pero persiste `extraction_ocr_config` sin normalizar esos límites (`internal/handlers/app_settings.go:227-295`). Un `max_images` muy alto, accidental o deliberado por un administrador, combinado con un PDF no confiable con muchas imágenes, puede elevar mucho memoria y llamadas/coste LLM por documento. El upload tiene límite de bytes (50 MiB default, máximo 500 MiB), que reduce pero no elimina el riesgo. | Definir y aplicar un techo duro de imágenes por documento/página al normalizar config; garantizar límite antes de materializar/llamar al LLM. Añadir tests de configuración al máximo/exceso y un PDF sintético que pruebe que el exceso se rechaza sin OCR adicional. El valor del techo requiere medir memoria/coste; no fijarlo por intuición. |
| REL-JOBS-01 | P2 · impacto medio, escenario de worker pausado/reiniciado | `internal/jobs/runner.go:292-303` ignora errores al renovar heartbeat; `queries/background_jobs.sql:59-62` renueva por `id` y `status`, sin fencing por intento/lease. Las consultas de reclaim limpian `worker_id` y reencolan al superar 120 s sin primer heartbeat o 900 s sin heartbeat (`:121-139`, `:270-307`); `runJob` no cancela el contexto si otra instancia reclama el job. Si el proceso queda suspendido durante ese intervalo y luego se reanuda, el intento antiguo puede seguir produciendo efectos externos mientras corre el reintento. `worker_id` por host+PID no distingue intentos sucesivos del mismo proceso. | Adoptar lease/generation token por claim; renovar y completar/fallar solo con fencing del intento actual; cancelar trabajo cuando pierda el lease; mantener idempotencia para entregas externas. Test DB controlado: tras reclaim, el intento antiguo no puede renovar, completar ni generar un segundo efecto. At-least-once seguirá requiriendo idempotencia. |
| POSITIVE-SSRF-01 | Control observado | `internal/ssrf/ssrf.go` resuelve y pinnea IP al marcar el socket, bloquea rangos privados/link-local/loopback/CGNAT, desactiva proxy ambiental y revalida redirects; el probe PostgreSQL (`internal/datasources/probe.go`) usa dial seguro, read-only, `statement_timeout=5s` y deadline de 10s. Tests focalizados pasan. | No se encontró un bypass en estos archivos durante esta revisión acotada. No implica revisión de todos los clientes egress (MCP, S3, Git, RSS, HTTP tools, proveedores o SMTP). |
| LIMIT-OCR-01 | Límite conocido, no finding nuevo | `max_images_per_day` se guarda en memoria por proceso y reinicia con el proceso; el plan de extracción ya lo documenta como `per-process UTC` (`docs/PLAN_EXTRACTION_INTERNAL.md:550`). | No presentarlo como límite global de gasto entre réplicas/reinicios. Si se requiere ese contrato, trasladar el contador a almacenamiento compartido con operación atómica y test multi-worker. |

**Estado / límites:** no se ejecutaron pruebas de PostgreSQL para jobs, escáneres de dependencias ni CI; tampoco se inspeccionaron exhaustivamente todos los clientes egress. La matriz y recomendaciones son parciales. El único cambio exclusivo de la rama `ci/security-scanners` no llegó a `main`: GitHub rechazó el push porque el PAT configurado no tiene scope `workflow`. No se habilitó ningún scanner ni gate en CI; queda pendiente integrar el workflow cuando el usuario habilite esa autorización. Mantener estas acciones en investigación/seguimiento; no cambiar el orden del roadmap ni declarar GratiaMesh conforme a NASA.

## Límites y advertencias

- Los Power of Ten originales se diseñaron principalmente para C safety-critical; las restricciones de preprocesador, pointers y dynamic allocation no se copian a Go.[4]
- El NPR 7150.2D consultado indica vigencia del 2022-03-08 al 2027-03-08; volver a verificar la versión NODIS antes de cualquier auditoría formal.[5]
- NASA-STD-8739.8 Rev B aparece activa en el catálogo NASA (document date 2022-09-08); eso no convierte este plan de producto en una certificación ni reemplaza un contrato/assurance plan aprobado.[8]
- El enfoque útil para GratiaMesh es priorizar capacidades que reducen riesgo verificable —límites, análisis, pruebas, visibilidad, trazabilidad—, no simular flight software.

## Sources

[1] https://github.com/LordMoMA/AI_skills
[2] https://raw.githubusercontent.com/LordMoMA/AI_skills/main/nasa-code.md
[3] https://raw.githubusercontent.com/LordMoMA/AI_skills/main/codex/nasa-code/SKILL.md
[4] https://spinroot.com/gerard/pdf/P10.pdf
[5] https://nodis3.gsfc.nasa.gov/displayDir.cfm?Internal_ID=N_PR_7150_002D_&page_name=Preface
[6] https://nodis3.gsfc.nasa.gov/displayDir.cfm?Internal_ID=N_PR_7150_002D_&page_name=AppendixD
[7] https://nodis3.gsfc.nasa.gov/displayDir.cfm?Internal_ID=N_PR_7150_002D_&page_name=Chapter4
[8] https://standards.nasa.gov/standard/NASA/NASA-STD-87398
[9] https://swehb.nasa.gov/spaces/SWEHBVD/pages/102695794/9.03+Coding+Standards
[10] https://swehb.nasa.gov/spaces/SWEHBVD/pages/102695805/9.14+Resource+Usage+Measurement
[11] https://swehb.nasa.gov/spaces/SWEHBVD/pages/102695701/8.01+-+Off+Nominal+Testing
