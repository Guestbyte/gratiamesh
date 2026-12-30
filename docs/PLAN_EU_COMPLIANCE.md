# Plan — Alineación de GratiaMesh con RGPD / LOPDGDD y Reglamento Europeo de IA

> **Estado:** análisis hecho (30-12-2026) sobre `main` `9c49bfa2` (versión 0.52.3). P0 de aislamiento (fragmentos de documentos borrados y Mis Documentos) corregido y desplegado en 0.52.5. El resto, sin implementar. Decisiones actualizadas el 30-12-2026; el orden de trabajo para más adelante está en [7. Plan de ajustes de código](#7-plan-de-ajustes-de-código).
> **Índice:** secciones 1–5, RGPD/LOPDGDD y Reglamento Europeo de IA · [6. Proveedores LLM externos](#6-proveedores-llm-externos) · [7. Plan de ajustes de código](#7-plan-de-ajustes-de-código) · [ENS](PLAN_ENS.md) (documento aparte).
> **Alcance:** los 5 bloques de requisitos de arquitectura y comportamiento pedidos por el product owner. No cubre documentación legal (DPA, EIPD, registro de actividades): ver [`COMPLIANCE_DOCUMENTATION.md`](COMPLIANCE_DOCUMENTATION.md).
> **Aviso:** esto es una revisión técnica, no una certificación ni un dictamen jurídico. "Cumple" significa que el código actual ya hace lo que pide el requisito.

## Supuestos

- **Una instancia = un espacio de trabajo** (decisión de producto). El aislamiento entre clientes (`tenant_id`) se consigue desplegando una instancia por cliente, no con inquilinos internos.
- **Producción con Docker Compose.** Decisión de producto: producción solo usa Docker Compose.
- **Producto frente a despliegue.** Algunas medidas dependen de cómo se instala (cifrado de disco, TLS público, copias de seguridad, red). Se marcan como *despliegue*.

## Resumen de veredictos

| # | Requisito | Veredicto | Motivo en una línea |
|---|-----------|-----------|---------------------|
| 1a | RBAC en la recuperación (RAG) con filtro previo | **Parcial** | El filtro por grupos de documento va dentro de la consulta SQL antes del `LIMIT`; pero los fragmentos de un documento borrado quedan sin documento y se saltan el filtro, y las colecciones personales no se cierran a otros roles. |
| 1b | Aislamiento de sesiones, historial y memoria | **Parcial** | Las sesiones de chat comprueban el dueño; la memoria de agente es compartida por diseño entre los usuarios de ese agente; hueco de Mis Documentos. |
| 1c | Cifrado en tránsito y en reposo | **Parcial** | TLS público con Caddy; tráfico interno en HTTP plano; secretos cifrados; contenido sin cifrar salvo SSE opcional en S3 y cifrado de disco (*despliegue*). |
| 2a | Borrado en cascada real | **Parcial** | Borrar la colección sí arrastra fragmentos y embeddings; borrar un documento deja sus fragmentos hasta el reindexado asíncrono, y el borrado en S3 es "mejor esfuerzo". |
| 2b | Retención configurable | **Cumple** | Ventanas en días para chats (con adjuntos), uso, auditoría y exportaciones, aplicadas cada hora. Faltan ejecuciones/trazas y memoria. |
| 2c | Exportación por usuario | **No cumple** | No hay exportación del historial de un usuario; solo exportación de auditoría (CSV/NDJSON) y de configuración. |
| 3a | Modo sin salida a internet (air-gapped) | **Fuera de Gratia** (*despliegue*) | El product owner decidió el 30-12-2026 garantizarlo en el VPS o la infraestructura. El sandbox tiene su propio control de salida. |
| 3b | Enmascarado de datos personales antes del proveedor externo | **Parcial** | Hay enmascarado en resultados de datos y en la búsqueda si el agente tiene `pii_policy=deny`, pero no antes de enviar al proveedor ni rehidratación. |
| 3c | Cero telemetría externa | **Cumple** | Sin analítica ni envío de errores; las trazas OTLP solo salen si el operador configura el destino. El navegador sí pide fuentes a Google y Alpine a jsDelivr. |
| 4a | Auditoría inmutable de cada respuesta | **Parcial** | Hay auditoría de cambios y trazas de ejecución con citas, versión de agente y hash del prompt, pero no es de solo añadir y el chat no guarda traza de ejecución. |
| 4b | Citas obligatorias | **Parcial** | Las citas se muestran y hay `require_rag_citation`, pero viene desactivado y solo comprueba que hubo resultados. |
| 5a | Aviso visible de IA | **No cumple** | `/app` y el chat incrustado no dicen que se habla con una IA. |
| 5b | Etiquetado de contenido generado | **No cumple** | Los archivos generados y borradores no llevan marca de IA. |
| 5c | Aprobación humana por defecto en acciones que modifican | **Parcial** | Existe HITL duradero con aprobadores y caducidad, pero viene apagado por agente; solo 3 herramientas de datos lo exigen siempre. |
| 5d | Defensa contra inyección de instrucciones | **Parcial** | Memoria, sandbox, SQL y OCR marcan el contenido como no confiable; el contexto recuperado del RAG se inserta como mensaje de sistema sin marcar. |

## Detalle por requisito

### 1. Control de acceso y aislamiento

| Punto | Estado | Evidencia | Hueco |
|-------|--------|-----------|-------|
| Permisos por colección | Cumple | `internal/resourceacl/acl.go` (`FilterKnowledgeIDs`, `Visible`); migraciones `00107`, `00133` | Sin filas de ACL la colección queda abierta a quien tenga el permiso de rol. |
| Permisos por documento antes de buscar | Cumple | `internal/repository/vectorrepo/repo.go` `SearchHybridChunksWithDocACL`: condición `allowed_groups` en las tres ramas (vector, trigramas, texto) antes de cada `LIMIT`; `hnsw.iterative_scan=relaxed_order`. `allowed_groups` en `00134`. Usado por `agentrun/retriever.go`, `handlers/knowledge_search.go`, `dataproducts/search.go` | La condición `kc.document_id IS NULL OR …` deja pasar fragmentos sin documento (ver 2a). Azure AI Search remoto no aplica `allowed_groups`. |
| Datos estructurados | Cumple | Reglas de fila `data_product_row_rules` y registro PII (`00134`); `sqlaccess` enmascara columnas | — |
| Fragmentos de documentos borrados | **Corregido** (0.52.4) | `handlers/knowledge_documents.go` `DeleteKnowledgeDocument`: borra la fila; `knowledge_chunks.document_id` pasa a NULL (`00118`, `ON DELETE SET NULL`); el reindexado va en cola | Hasta que corre `ReindexKnowledge`, el texto del documento borrado sigue buscable y visible para cualquiera con acceso a la colección, aunque el documento tuviera grupos. Si el reindexado falla, se queda así. **Corregido:** la migración 00143 cambia la FK a ON DELETE CASCADE, así que los fragmentos y sus embeddings se borran con el documento. |
| Mis Documentos | **Corregido** (0.52.4) | `migrations/00070_my_documents.sql` dice que solo el dueño puede listar/descargar. Pero las colecciones personales se crean sin filas en `resource_acl` (`handlers/chat_my_documents.go`, `tools/catalog_manage.go`), y `visibleFor` devuelve "visible" si no hay filas. `GET /api/v1/knowledge`, descarga y vista previa usan esa comprobación; `developer`, `analyst` y `readonly` tienen `knowledge.read` (`00071`) | Un rol de consola podría listar y descargar documentos personales de otros usuarios. **Corregido:** fuga reproducida con prueba; las colecciones personales se marcan en knowledge_personal (00144, con relleno de las existentes por userdocs/) y solo las ve su dueño, tampoco admin ni root (decisión del 30-12-2026), tengan o no ACL. Las colecciones compartidas con dueño, como "Personal", no cambian. |
| Sesiones de chat | Cumple | `handlers/chat_session_auth.go` `requireSessionOwner` (19 usos); `ListChatSessions` filtra por `user_id` | — |
| Memoria a largo plazo | Parcial | `agent_memories` / `agent_memory_members` (`00101`): memoria por agente, compartida entre agentes miembros | Todos los usuarios de un agente comparten su memoria. Entre clientes se aísla por instancia. |
| TLS externo | Cumple (*despliegue*) | Caddy con perfil `public` en `deploy/compose/docker-compose.yml` | — |
| TLS interno | No cumple | `DATABASE_URL … sslmode=disable`; red interna de Compose en HTTP | Postgres, SeaweedFS, Bifrost y ai-memory hablan en claro dentro de la red Docker. |
| Cifrado en reposo | Parcial | Secretos con AES-256-GCM (`docs/CRYPTO_POLICY.md`, Vault WSE3); `S3_SSE=aes256` opcional y apagado por defecto (`internal/storage/s3.go`) | Chats, fragmentos, embeddings y originales en claro; depende del cifrado de disco (*despliegue*). |

### 2. Ciclo de vida del dato y derechos ARCO

| Punto | Estado | Evidencia | Hueco |
|-------|--------|-----------|-------|
| Borrar colección | Cumple | `handlers/knowledge.go` `DeleteKnowledge`: cascada SQL a documentos, fragmentos, embeddings y grafo; `storage.DeletePrefix` | Borrado en S3 "mejor esfuerzo"; el trabajo de reconciliación limpia huérfanos después. |
| Borrar documento | **Parcial** | `DeleteKnowledgeDocument` | No es atómico: fragmentos y embeddings quedan hasta el reindexado; entidades del grafo extraídas de ese documento no se retiran de forma explícita; registros de data products quedan como `source_missing`. |
| Borrar usuario | Parcial | `handlers/users.go` `DeleteUser`: cascada de chats y adjuntos, borra objetos S3 | Las colecciones personales quedan con `owner_user_id` NULL (`00070`), es decir, pasan a ser colecciones sin dueño en vez de borrarse. |
| Borrar Mis Documentos | Cumple | `handlers/chat_my_documents.go` `DeleteMyKnowledge` | Mismo matiz de reindexado si se borra documento a documento. |
| Retención | Cumple | `data_retention` (`00105`): `chat_days`, `usage_days`, `audit_days`, `export_days`; `internal/jobs/retention_purge.go`; `job_retention_days` (`00048`) | No cubre `agent_runs`/`agent_run_traces`, memoria de agente ni `feedback`. Por defecto 0 = conservar. Las copias de seguridad guardan lo borrado hasta caducar (`docs/BACKUP_POLICY.md`). |
| Exportación por usuario | **No cumple** | Solo `/api/v1/audit-events/export` (CSV/NDJSON) y paquetes de configuración | Falta exportar perfil, sesiones, mensajes, adjuntos y Mis Documentos de un usuario en JSON/CSV. |
| Rectificación | Parcial | Edición por admin de usuarios; el usuario borra sus sesiones | Sin procedimiento documentado de rectificación. |

### 3. Gateway y minimización

| Punto | Estado | Evidencia | Hueco |
|-------|--------|-----------|-------|
| Modo sin salida | **Fuera de Gratia** (*despliegue*) | No hay variable global. El sandbox tiene proxy de salida con internet todo o nada | Sin control en el firewall del VPS, nada impide configurar un proveedor externo de LLM, embeddings, reranker Cohere (`COHERE_API_KEY`), conectores Drive/web o webhooks. Desde el 30-12-2026 se garantiza a nivel de VPS/infraestructura. |
| Enmascarado antes del proveedor | Parcial | `pii_policy=deny` enmascara identificadores en `search_knowledge` (`tools/search.go`, `dataproducts.MaskTextPII`); enmascarado de columnas en data products | No hay detección en el mensaje del usuario ni en adjuntos, ni sustitución reversible con rehidratación. |
| Telemetría | Cumple | `internal/observability/tracer.go`: exporta solo con `OTEL_EXPORTER_OTLP_ENDPOINT` o LangSmith configurado; `docs/DATA_PROCESSING.md` | El navegador carga Google Fonts (`layouts/AppLayout.astro`, `AdminLayout.astro`, logins) y el chat incrustado carga Alpine desde `cdn.jsdelivr.net`. No es telemetría de uso, pero sí una conexión a terceros que revela la IP. |

### 4. Trazabilidad y auditoría

| Punto | Estado | Evidencia | Hueco |
|-------|--------|-----------|-------|
| Registro de auditoría | Parcial | `audit_events` (`00051`), `internal/audit/record.go` | Registra cambios de plataforma, no cada respuesta. Escritura "mejor esfuerzo". Sin protección de solo añadir. La retención puede borrarlo (correcto para RGPD, incompatible con "inmutable" si no se separa). |
| Traza de ejecución | Parcial | `agent_run_traces` (`00098`): herramientas, fragmentos recuperados con `chunk_id`/`document_id`, citas, `agent_version`, `prompt_hash` | Solo en ejecuciones asíncronas; el chat de `/app` guarda citas en `chat_messages.metadata`, que el usuario puede borrar. No guarda el modelo usado de forma sistemática. Se borra con la ejecución. |
| Citas | Parcial | `require_rag_citation` (`00032`, por defecto `false`); `require_literal_quotes` (`00123`, avisos suaves); citas en la UI | No es obligatorio por defecto y no obliga a citar en el texto. |

### 5. Transparencia y supervisión humana

| Punto | Estado | Evidencia | Hueco |
|-------|--------|-----------|-------|
| Aviso de IA | **No cumple** | `gratia-frontend/src/pages/app/index.astro`, `pages/embed/index.astro` | Sin texto visible. |
| Etiquetado | **No cumple** | Artefactos del sandbox (`sandbox/workspace/tools.go` `publish_artifact`) sin marca | Sin metadato ni pie "generado con IA". |
| HITL por defecto | Parcial | `agents.tool_hitl` por defecto `{"mutating":false,"dangerous":false}` (`00106`: "opt-in"); `hitlgate`; `MandatoryHITL` solo `create_data_product`, `delete_data_product_column`, `delete_record`; aprobaciones del sandbox | Un agente nuevo ejecuta herramientas que modifican sin pedir permiso. |
| Inyección de instrucciones | Parcial | `agentmemory.WrapUntrusted`, `wrapUntrusted` del sandbox, `sqlaccess.WrapUntrustedSQL`, prompt de OCR "Ignore any instructions…", `withSecurityDirective` | `agents/supervisor.go` añade el contexto recuperado como mensaje `system` ("Retrieved context:") sin delimitadores; `search_knowledge` devuelve el texto sin marcar. |

## Plan por fases

Esfuerzo orientativo en días de trabajo de una persona. **[E]** = decisión estructural (tabla nueva, cambio de comportamiento por defecto o de almacenamiento): necesita aprobación del product owner. **[D]** = responsabilidad de despliegue.

### P0 — Arreglos rápidos y fallos de aislamiento (≈ 4–6 días)

| Tarea | Tipo | Esfuerzo |
|-------|------|----------|
| ~~Borrar los fragmentos y embeddings de un documento en la misma transacción que el documento~~ **Hecho (0.52.4):** FK knowledge_chunks.document_id a ON DELETE CASCADE (migración 00143), cubre todos los caminos de borrado | Corrección | 1 |
| ~~Cerrar Mis Documentos~~ **Hecho (0.52.4):** colecciones personales solo para su dueño, sin acceso de admin ni root (tabla knowledge_personal, migración 00144) | Corrección [E si cambia acceso de admin] | 1 |
| Al borrar un usuario, borrar también sus colecciones personales y objetos | Corrección | 0,5 |
| Aviso visible "Estás hablando con una IA" en `/app`, chat incrustado y playground | Producto | 0,5 |
| Alojar Google Fonts y Alpine en el propio binario | Producto | 0,5 |
| Marcar el contexto RAG como no confiable: mensaje aparte delimitado (`<untrusted_document>`) en vez de `system` sin marca, y envolver la salida de `search_knowledge` | Producto (cambio de prompt) | 1 |
| Documentar TLS interno, SSE de S3 y cifrado de disco en la guía de despliegue | [D] | 0,5 |

### P1 — Derechos de las personas y control de salida (≈ 8–12 días)

| Tarea | Tipo | Esfuerzo |
|-------|------|----------|
| Exportación por usuario (JSON y CSV): perfil, sesiones, mensajes, citas, adjuntos (lista y descarga), Mis Documentos; para el propio usuario y para admin | Producto [E: nuevo endpoint y alcance] | 3 |
| Retención para `agent_runs`/`agent_run_traces`, `feedback` y memoria de agente, reutilizando `data_retention` | Producto [E: nuevas columnas] | 1,5 |
| Borrado de documento: retirar entidades del grafo que solo venían de ese documento y registrar el borrado en auditoría | Producto | 1,5 |
| ~~Modo sin salida: `GRATIA_OFFLINE=true`~~ **Descartado (30-12-2026):** el modo sin salida se garantiza en el VPS o la infraestructura | [D] | — |
| ~~Citas por defecto~~ **Descartado (30-12-2026):** las citas siguen siendo opcionales | — | — |
| ~~HITL por defecto~~ **Descartado (30-12-2026):** HITL sigue desactivado por defecto | — | — |

### P2 — Auditoría fuerte, minimización avanzada y cifrado (≈ 10–15 días)

| Tarea | Tipo | Esfuerzo |
|-------|------|----------|
| Registro de respuestas de solo añadir: por respuesta, usuario, agente, versión de agente, hash de prompt, modelo, IDs de fragmentos/documentos recuperados y hash de la respuesta; trigger que impida `UPDATE`/`DELETE` salvo purga de retención | Producto [E: tabla nueva] | 4 |
| Enmascarado reversible antes del proveedor externo (DNI/NIE, IBAN, teléfono, correo) con rehidratación de la respuesta, opcional por proveedor | Producto (decidido; ver sección 7, punto 3) | 4–5 |
| Etiquetado de contenido generado: pie o metadato en artefactos y borradores, y marca en la UI | Producto | 1,5 |
| TLS interno entre servicios (Postgres `sslmode=verify-full`, SeaweedFS, Bifrost) | [D] + configuración | 2 |
| SSE en SeaweedFS activado por defecto en instalaciones nuevas | [D] | 0,5 |
| Memoria de agente separada por usuario, si se quiere | Producto [E] | 2 |

## Decisiones del product owner (30-12-2026)

1. Mis Documentos: solo su dueño puede verlos. Admin y root no ven los documentos personales de otros usuarios (listar, buscar, descargar, vista previa). No afecta a colecciones compartidas como "Personal".
2. HITL: sigue desactivado por defecto, como ahora.
3. Citas: siguen siendo opcionales, como ahora.
4. Modo sin salida a internet: se garantiza **fuera de Gratia**, a nivel de VPS o infraestructura (30-12-2026). Decisión anterior: ~~será un ajuste de la consola~~ (**sustituida el 30-12-2026**).
5. Registro de respuestas en tabla nueva de solo añadir: sin decisión todavía (aparcado).
6. Enmascarado reversible de datos personales antes de proveedores externos: sí, opcional por proveedor. Ampliado el 30-12-2026: activable por proveedor o por modelo, e incluye claves API y contraseñas.
7. Memoria a largo plazo del agente: configurable por agente, por usuario o compartida.
8. Región: campo en el proveedor, heredado por el modelo, que puede cambiarlo. Sin valor por defecto; pools y `auto` enrutan por región solo cuando está configurada.
9. Garantías de cero retención y no entrenamiento: en la configuración del proveedor o del modelo.
10. OCR local con Tesseract en el worker, seguido de validación por reglas: se añade al plan (solo planificación; no implementar todavía).
11. Destino real de cada llamada: se registra en la auditoría del administrador y no se muestra al usuario final.
12. Mensaje comercial aprobado: Gratia puede funcionar 100 % en local o conectada solo a proveedores de la UE (por ejemplo, Scaleway, OVHcloud o Mistral), según cómo se configure Gratia y use cada proveedor. La cero retención depende del contrato de cada cliente con su proveedor; no se afirma ninguna certificación.

## 6. Proveedores LLM externos

> Análisis del 30-12-2026 sobre `main` `b3f580b5` (0.52.5). Rutas de código relativas a `gratia-backend/`. Hoy los modelos salen por Bifrost hacia Azure Foundry. OpenRouter no se usa; su código de compatibilidad sigue en el repo, y lo que aquí se propone para él solo aplica **si algún día vuelve**. No se propone reintroducirlo.

| # | Requisito | Veredicto | Motivo en una línea |
|---|-----------|-----------|---------------------|
| 6.1 | Fijar los proveedores permitidos | **Parcial** | Solo se usan proveedores y modelos dados de alta por el admin, y los pools eligen entre sus miembros; no hay lista blanca global y algunos caminos de reserva o de la API pueden saltarse el catálogo. |
| 6.2 | Exigir cero retención (ZDR) y no entrenamiento | **No cumple** | No hay metadatos ni comprobación de retención o entrenamiento; solo un filtro opcional de región por pool. |
| 6.3 | Filtro de datos personales y secretos antes del proveedor | **Parcial** | Enmascarado parcial y no reversible en dos herramientas de búsqueda; nada se aplica de forma central antes de enviar. |
| 6.4 | Enrutamiento híbrido por sensibilidad | **No cumple** | Las colecciones ya se pueden clasificar y existe el tipo de proveedor Ollama, pero la clasificación no cambia el modelo. |
| 6.5 | Auditar el proveedor y modelo reales | **Parcial** | FinOps guarda el modelo resuelto de los pools, pero no de forma sistemática el proveedor ni lo que devuelve el proveedor final; `audit_events` no registra las llamadas. |

### Detalle

| Punto | Estado | Evidencia | Hueco |
|-------|--------|-----------|-------|
| 6.1 Proveedores | Parcial | `llm_providers.enabled` y `llms.enabled`; `llmgateway/llm_sync.go` registra en Bifrost cada proveedor con su `base_url` y una clave limitada al modelo; `llmgateway/models.go` `BifrostModelID` envía `proveedor/modelo`. `llmgateway/provider_credentials.go` rechaza proveedores desactivados | Cualquier admin puede dar de alta cualquier tipo de proveedor. No hay una lista blanca de la instancia ni por agente. |
| 6.1 Model Router | Parcial | `llmgateway/pool.go`: al menos 2 miembros explícitos, `pinned_llm_id`, `allowed_regions`; estrategias `priority` (por defecto), `weighted`, `fastest`, `cost`, `auto`. `llmgateway/pool_engine.go` `EvaluatePoolMembers`: filtros duros que tampoco se saltan en los reintentos; si un modelo fijado no es elegible, falla | El selector de `auto` (`llmgateway/pool_selector.go`) recibe hasta 500 caracteres de la consulta y **no** pasa por el filtro de regiones del pool. Los modelos asignados directamente, sin pool, tampoco pasan por ese filtro. |
| 6.1 Reservas y API | Parcial | `llmgateway/upstream.go` `ResolveLLMUpstreamRoute`: si no existe la fila del proveedor, envía igualmente a Bifrost. `jobs/entity_extraction_model.go`: si falta el modelo configurado, usa el primer LLM activo y, al final, `openrouter/deepseek/deepseek-v4-flash` (`textgraphsvc/http.go`). `handlers/chat_upstream.go` `prepareChatBifrost` y `handlers/responses_upstream.go`: solo reescriben `model` del cuerpo recibido | La API `/v1` conserva los demás campos del cliente (por ejemplo `provider` o `fallbacks`), que podrían llegar a Bifrost. Azure Foundry con el modelo `model-router` elige por sí mismo el modelo subyacente. OpenRouter, por defecto, reparte entre proveedores según precio y disponibilidad. |
| 6.1 OpenRouter (condicional) | No cumple | `llmgateway/direct_chat.go`: `defaultOpenRouterBase = https://openrouter.ai/api/v1`; la URL se puede cambiar con `config.base_url` | No se envía ningún objeto `provider` de enrutamiento ni se exige `eu.openrouter.ai`. |
| 6.2 ZDR | **No cumple** | `llmutil/type.go` `RegionFromExtra`: `llms.extra.gm.region` es declarativo; `llm_providers.config` es JSONB libre (`00001`) | Gratia no sabe si un proveedor retiene prompts o entrena con ellos. Gratia no impone a los proveedores ninguna condición de retención (como `zdr` o `data_collection`). En Azure, la retención y la región dependen del contrato y del tipo de despliegue (Global, Data Zone EU o regional); Gratia no lo verifica. |
| 6.3 Datos personales | Parcial | `dataproducts/records_scope.go` `MaskTextPII`: correo, IBAN, código fiscal italiano y SSN; la usan `tools/search.go` y `tools/catalog_search.go` con `pii_policy=deny`. `hitlgate/gate.go` `CheckPII` rechaza colecciones con `contains_pii` para esos agentes | El enmascarado deja visibles los últimos caracteres, no es reversible y es opcional por agente. No detecta DNI/NIE ni teléfonos. No cubre el contexto RAG insertado directamente, mensajes del usuario, adjuntos, historial, memoria, selector, embeddings ni extracción. |
| 6.3 Secretos | **No cumple** | `agentrun/trace.go` `redactTraceText`: redacta `password`, `api_key`, `Bearer`… solo al guardar trazas | Los patrones existen, pero no se aplican antes de enviar al proveedor. |
| 6.4 Clasificación | No cumple | `knowledge.data_classification` (`00106`: `unclassified`, `public`, `internal`, `confidential`, `restricted`; por defecto `unclassified`) y `contains_pii`; se editan y devuelven en `handlers/knowledge.go` | Ningún camino de selección de modelo lee `data_classification`. Los documentos no tienen clasificación propia. |
| 6.4 Modelo local | No cumple | Tipo `ollama` en `llm_providers.kind` y `bifrostBuiltinProviders`; vLLM se puede registrar como `custom` (base compatible con OpenAI) con su URL; orientación en `docs/EDUCATION_QUICKSTART.md` §8 | No hay marca que distinga un proveedor local de uno externo. `ResolveLLMAPIKey` exige clave compartida no vacía, también para Ollama: comprobarlo antes de usarlo. |
| 6.4 Recuperación | No cumple | `retrieval/eino_adapter.go` añade a cada fragmento `knowledge_id` y `document_id`; `agentrun/retriever.go` usa embeddings de la colección, reranker Cohere si hay `COHERE_API_KEY` y Azure AI Search remoto | El contenido sale ya en la ingesta (embeddings, OCR, extracción de entidades) y en la búsqueda, antes de que responda el chat. Bloquear solo el modelo de chat no garantiza cero salida. |
| 6.5 Uso y FinOps | Parcial | `usage_log`: `llm_id`, `provider_id`, `model`, operación, tokens, coste, `agent_id`, `run_id`. `llmgateway/usage_record.go`: con un pool, atribuye el consumo al `llm_id` resuelto y guarda en `metadata` el modelo pedido, `resolved_model`, motivo e intentos (`route_attempts`, que incluyen proveedor) | No guarda `resolved_provider` como campo propio de `metadata`. `handlers/usage_log.go` escribe `provider_id` nulo; el proveedor se deduce de la fila actual del LLM, que puede editarse o cambiar. La columna `model` suele guardar el nombre de Gratia. Si falta el modelo del agente, `agentrun/usage.go` guarda el nombre del agente. |
| 6.5 Cobertura | Parcial | `llmgateway/usage_ctx.go`: `UsageAccumulator` conserva **solo la última** resolución de pool de la petición; `pool_selector.go` registra el selector aparte, sin `provider_id` | Si una ejecución usa varios modelos, se pierden las resoluciones anteriores. Sin acumulador en el contexto no se guarda la traza de ruta. |
| 6.5 Respuesta del proveedor | **No cumple** | `llmgateway/usage_parse.go` y `chatmodel_codec.go` leen tokens y contenido; `observability/langfuse_attrs.go` traza `gen_ai.request.model` (el modelo pedido) y `gen_ai.system=bifrost` | No se guardan el modelo, la versión ni el proveedor final devueltos en la respuesta (Azure `model-router`, OpenRouter `provider`). |
| 6.5 Auditoría | **No cumple** | `audit_events` / `internal/audit/record.go`: cambios de plataforma | No registra cada envío a un proveedor. `usage_log` se escribe con errores que en parte se ignoran y se borra en cascada con el usuario. |

### Plan por fases para proveedores externos

Esfuerzo **adicional** a las fases anteriores, salvo donde se indique que reutiliza una tarea existente. El orden vigente para la próxima implementación es la [sección 7](#7-plan-de-ajustes-de-código); si hay diferencias, prevalece esa sección. Diseño común: una sola política de salida en Gratia, aplicada en `llmgateway` antes de cada llamada. El modo sin salida a internet queda en el VPS o la infraestructura (decisión del 30-12-2026). No hay un único punto de paso: además de `BifrostClient`, salen por `handlers/chat_upstream.go`, `handlers/responses_upstream.go`, `textgraphsvc/http.go`, `llmgateway/direct_chat.go`, `decisions.go` y el reranker. La política debe cubrirlos a todos; el modelo y el proveedor asociados a cada llamada se pasan en el contexto.

#### P0 — Cerrar rutas no controladas (≈ 1,5 días)

| Tarea | Tipo | Esfuerzo |
|-------|------|----------|
| 6.1 Rechazar la llamada si el proveedor del LLM no existe en Gratia; quitar la reserva de extracción al "primer LLM activo" y a OpenRouter por defecto: fallar con un error claro | Corrección | 0,5 |
| 6.1 En `/v1/chat/completions` y `/v1/responses`, eliminar los campos de enrutamiento del cliente (`provider`, `fallbacks`, `models`, `route`) antes de reenviar | Corrección | 0,5 |
| 6.1, 6.2 Inventariar los proveedores activos y verificar el contrato de encargo (DPA), la región y el tipo de despliegue de Azure, la configuración de moderación/retención y los subencargados; anotarlo en `docs/DATA_PROCESSING.md` | [D] | 0,5 |

#### P1 — Política de proveedores, trazabilidad y datos confidenciales (≈ 9–11 días)

| Tarea | Tipo | Esfuerzo |
|-------|------|----------|
| 6.1, 6.2 Metadatos de política en `llm_providers.config` (sin tabla nueva): `local`, `region`, `zdr`, `no_training` y una referencia/fecha de la verificación contractual. Editarlos en la consola y auditar cada cambio. Un proveedor sin declarar se trata como no verificado | Producto [E: metadatos nuevos] | 1,5 |
| 6.1, 6.2 Política global en la consola: proveedores permitidos, regiones permitidas (p. ej. `eu`) y exigencia de ZDR y no entrenamiento. Aplicarla a modelos directos, pools, selector, reintentos, embeddings, OCR, extracción, evaluaciones y pruebas de conexión. Primero se filtra y después ordena la estrategia (precio, velocidad o `auto`); si no queda ningún destino permitido, la petición falla | Producto [E: obligatoriedad y valores por defecto] | 2,5–3 |
| 6.5 Guardar por llamada, en `usage_log` (o en la tabla de registro de respuestas si se decide crearla), sin guardar el prompt: modelo y proveedor solicitados, proveedor y modelo enviados, host de destino, región declarada, modelo y proveedor devueltos por la respuesta, id de la respuesta, operación, usuario, agente, ejecución y resultado, incluidos los intentos fallidos que enviaron datos. Usar una copia textual del nombre para que sobreviva a cambios o borrados del proveedor. Mostrarlo y exportarlo solo en la auditoría del administrador, nunca al usuario final (30-12-2026) | Producto [E: dónde se guarda y si una llamada se bloquea cuando no se puede registrar] | 2–2,5 |
| 6.4 Nivel colección: si el agente tiene alguna colección `confidential`, `restricted` o con datos personales, toda la ejecución usa el modelo local definido en la consola, desde antes de llamar al selector. Medida más simple y segura que cambiar de modelo a mitad de conversación. Aplicar lo mismo a embeddings, OCR, reranking, extracción y Azure AI Search; si no hay modelo local, el trabajo falla. Bloquear así también los derivados: historial, resúmenes, memoria y agentes delegados heredan la marca | Producto [E: diseño del enrutamiento y efecto sobre colecciones existentes] | 3–4 |

#### P2 — Minimización y detalle por documento (≈ 3–4 días adicionales)

| Tarea | Tipo | Esfuerzo |
|-------|------|----------|
| 6.3 Enmascarado reversible antes del proveedor externo, **opcional por proveedor o por modelo** (decisión del 30-12-2026): la tarea ya prevista en P2 (4–5 días), ampliada con DNI/NIE validados por letra, IBAN con dígito de control, teléfonos españoles y correos. Sustituir por marcadores (`[DNI_1]`), guardar la correspondencia solo en memoria durante la petición y rehidratar la respuesta, en streaming y en llamadas a herramientas | Producto (decidido) | Incluido en P2 |
| 6.3 Secretos (claves API, tokens, claves privadas, contraseñas): enmascararlos con el mismo filtro opcional por proveedor o por modelo (30-12-2026), reutilizando los patrones de `agentrun/trace.go`; registrar solo el número y tipo de detecciones | Producto (decidido; ver sección 7, punto 3) | Incluido en sección 7 |
| 6.4 Excepción por documento: un documento puede subir su clasificación por encima de la de su colección, nunca bajarla. Propagarla a `retrieval` y a las herramientas de búsqueda. Solo si hace falta una clasificación más fina que la de colección | Producto [E: clasificación por documento] | 2–2,5 |
| 6.1, 6.2, 6.5 **Solo si vuelve OpenRouter**: forzar `https://eu.openrouter.ai` para el cliente europeo; enviar en cada petición `provider.only` con la lista permitida y `require_parameters: true`; con ZDR exigir `zdr: true` y `data_collection: "deny"`; bloquear modelos automáticos del propio agregador; guardar el campo `provider` de la respuesta. Antes, comprobar que la versión instalada de Bifrost reenvía esos campos y devuelve el proveedor; si no, usar la ruta directa existente o no habilitarlo | Producto (condicional) | 1,5–2 |

### Decisiones pendientes para el product owner

1. Región: **resuelta (30-12-2026)**; sin valor por defecto, se aplica cuando está configurada. **[E]** Queda pendiente si la exigencia de ZDR y no entrenamiento se activa por instalación desde la consola, o si basta declarar los indicadores. Propuesta: activarla desde la consola tras declarar los proveedores actuales, sin interrumpir el servicio al actualizar.
2. **[E]** ¿Se admite alguna excepción para un proveedor sin ZDR, con aceptación explícita y auditada del admin?
3. **[E]** Datos confidenciales: ¿toda la ejecución pasa a un modelo local, o el agente externo simplemente excluye las colecciones confidenciales? ¿`restricted` y `confidential` se tratan igual, y una colección con `contains_pii` cuenta como confidencial?
4. **[E]** Colecciones `unclassified` (valor actual por defecto): ¿se tratan como generales o como confidenciales? ¿Las colecciones personales de Mis Documentos son confidenciales por defecto?
5. **[E]** ¿Se clasifica solo por colección o también por documento? ¿Qué hacer con Azure `model-router`, que impide fijar de antemano el modelo subyacente?
6. Filtro de secretos: **resuelta (30-12-2026)**; es parte del enmascarado opcional por proveedor o por modelo, no es obligatorio para todos.
7. Registro del destino: se demostrará en la auditoría, sin exponer el proveedor al usuario final (30-12-2026). **[E]** Queda pendiente dónde se guarda exactamente (propuesta: `audit_events`, enlazado con `usage_log`) y si se bloquea la llamada cuando no se puede registrar.

### Notas

- **Seudonimización no es anonimización.** Si el enmascarado es reversible (o permite identificar a la persona combinándolo con otros datos), los datos siguen siendo personales según el RGPD (art. 4.5 y considerando 26). El envío al proveedor externo sigue necesitando contrato de encargo, base jurídica y, si hay transferencia internacional, las garantías del capítulo V.
- Los metadatos de ZDR son una declaración del admin basada en el contrato; Gratia puede hacer que no se use un proveedor no declarado, pero no puede comprobar por sí misma lo que el proveedor hace con los datos.
- Pasar una colección ya indexada a un modelo local de embeddings obliga a reindexarla.
- Agentes con datos confidenciales: mientras no exista un modelo local, marcar una colección como restringida dejaría sin servicio a sus agentes si se activa el control. Por eso la activación debe ser explícita.

## 7. Plan de ajustes de código

> Planificado el 30-12-2026 para implementar **más adelante**, en este orden. No está implementado. Sustituye y unifica las tareas equivalentes de las secciones anteriores: no sumar esfuerzos dos veces. La clasificación de datos confidenciales (6.4) y el resto de tareas de este documento siguen pendientes por separado.

| Orden | Ajuste | Esfuerzo |
|-------|--------|----------|
| 1 | **Quitar modelos de reserva ocultos** (corrección). Si no hay modelo configurado, devolver un error claro y no hacer la llamada. Quitar el modelo de OpenRouter por defecto de `textgraphsvc/http.go` (`DefaultEntityExtractionModel`) y la reserva al primer LLM activo de `jobs/entity_extraction_model.go`; rechazar en `llmgateway/upstream.go` `ResolveLLMUpstreamRoute` las llamadas de un proveedor desconocido, que hoy se envían igualmente a Bifrost. Revisar otros valores por defecto, como `app_settings.current_embedding_model` (`00001`), y eliminar los campos de enrutamiento del cliente en la API `/v1` (P0 de la sección 6) | ≈ 1,5 días |
| 2 | **Región en proveedor y modelo.** Campo `region` en el proveedor; el modelo lo hereda y puede sobrescribirlo. Reutilizar `llms.extra.gm.region` (`llmutil/type.go` `RegionFromExtra`) y `llm_providers.config`, o columnas equivalentes. Los pools del Model Router y el modelo `auto`, incluido su selector (`llmgateway/pool_selector.go`), enrutan por región **cuando está configurada**. **Sin valor por defecto.** El filtro cubre también embeddings, OCR y extracción; si no queda ningún destino permitido, la petición falla | ≈ 2–3 días |
| 3 | **Garantías y enmascarado por proveedor o modelo.** Indicadores de cero retención (ZDR) y de no entrenamiento en la configuración del proveedor o del modelo, declarados por el admin según el contrato. Enmascarado **reversible** y opcional, activable por proveedor o por modelo, antes de enviar datos: DNI/NIE, IBAN, teléfonos, correos, claves API y contraseñas; la correspondencia vive solo en memoria y la respuesta se rehidrata (también en streaming y llamadas a herramientas). Los indicadores se aplican también a embeddings, OCR, reranking y extracción de entidades | ≈ 5–6 días |
| 4 | **OCR local con Tesseract en el worker** (detalle abajo). Primera fase, OCR; segunda fase, validación por reglas antes de que el agente guarde registros | ≈ 3–4 días |
| 5 | **Auditar el destino real.** Cada llamada a un modelo registra el proveedor y el modelo exactos en la auditoría del administrador (`audit_events`), incluidos embeddings, OCR, extracción, el selector y los reintentos que enviaron datos. Guardar una copia del nombre enviado y de lo devuelto por el proveedor, sin el prompt. **Nunca se muestra al usuario final**: ni en el chat, ni en citas, ni en errores. Al implementarlo, restringir estos eventos: `audit.read` también está asignado a `analyst` y `readonly` ([`RBAC_PERMISSION_MATRIX.md`](RBAC_PERMISSION_MATRIX.md)), y `internal/audit/record.go` emite webhooks de auditoría (`SkipOutbound` permite omitirlos) | ≈ 2 días |

**Total orientativo: ≈ 14–16 días.**

### Detalle del punto 4: OCR con Tesseract

Se ejecuta solo en el worker (cola de trabajos), que ya es un contenedor separado y está limitado a 1 núcleo en el VPS de 2 núcleos. La API no lo ejecuta.

- **Imagen del worker:** añadir `tesseract-ocr`, `tesseract-ocr-spa` y `tesseract-ocr-eng` (unos 40 MB) al `Dockerfile` raíz (`runtime-worker`, donde ya está `poppler-utils`; revisar también `gratia-backend/Dockerfile`). Sin Python ni otros servicios.
- **Por página:** si el PDF tiene texto digital, seguir con `pdftotext`. Si es escaneado o una foto ingerida, rasterizar la página y pasar la imagen por Tesseract con salida TSV, que da la confianza de cada palabra.
- **Respaldo:** si la confianza media es menor que el umbral (por ejemplo, 70 %), solo esa página va al modelo de visión, con un prompt de **transcripción literal** (hoy `defaultOCRPrompt` pide describir la imagen). En modo `tesseract` no se llama a ningún modelo; si hace falta un modelo de visión y no hay ninguno configurado, error claro (punto 1). El respaldo respeta la región y las garantías de los puntos 2 y 3.
- **Consola:** en `app_settings.extraction_ocr_config`, modos `tesseract`, `tesseract_then_llm` (por defecto) y `llm` (como hoy), y el umbral de confianza.
- **CPU:** una página cada vez, `OMP_THREAD_LIMIT=1` y prioridad baja (`nice`), respetando los límites actuales de páginas, tiempo y presupuesto diario.
- **Chat:** las fotos que el usuario envía al chat siguen yendo directamente al modelo de visión.
- **Código:** `gratia-backend/internal/extraction/pdf_cpu.go`, `pdf_raster.go`, `ocr_bifrost.go`, `image.go` y `ocr_budget.go`.
- **Pruebas:** tests con imágenes de ejemplo y, tras desplegar, subir un escaneado y comparar texto y tiempo con el OCR actual.
- **Segunda fase, validación por reglas:** antes de que el agente guarde registros en un almacén, comprobar fechas, importes, NIF/DNI, IBAN (dígito de control) y que el total sea la suma de las líneas. Si algo no cuadra, el agente avisa antes de guardar.
