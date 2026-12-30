# Plan — Alineación de GratiaMesh con RGPD / LOPDGDD y Reglamento Europeo de IA

> **Estado:** análisis hecho (30-12-2026) sobre `main` `9c49bfa2` (versión 0.52.3). P0 de aislamiento (fragmentos de documentos borrados y Mis Documentos) corregido en 0.52.4, sin desplegar. El resto, sin implementar.
> **Alcance:** los 5 bloques de requisitos de arquitectura y comportamiento pedidos por el product owner. No cubre documentación legal (DPA, EIPD, registro de actividades): ver [`COMPLIANCE_DOCUMENTATION.md`](COMPLIANCE_DOCUMENTATION.md).
> **Aviso:** esto es una revisión técnica, no una certificación ni un dictamen jurídico. "Cumple" significa que el código actual ya hace lo que pide el requisito.

## Supuestos

- **Una instancia = un espacio de trabajo** (decisión de producto). El aislamiento entre clientes (`tenant_id`) se consigue desplegando una instancia por cliente, no con inquilinos internos.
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
| 3a | Modo sin salida a internet (air-gapped) | **No cumple** | No existe un interruptor global; solo el sandbox tiene control de salida. |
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
| Modo sin salida | **No cumple** | No hay variable global. El sandbox tiene proxy de salida con internet todo o nada | Nada impide configurar un proveedor externo de LLM, embeddings, reranker Cohere (`COHERE_API_KEY`), conectores Drive/web o webhooks. |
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
| Modo sin salida: `GRATIA_OFFLINE=true` que rechaza al arrancar y al guardar proveedores, conectores, webhooks y exportadores OTLP cuyo destino no sea interno/permitido | Producto [E: nueva variable y comportamiento] | 2–3 |
| Citas por defecto: activar `require_rag_citation` en agentes nuevos y mostrar fuentes siempre | Producto [E: cambio de comportamiento] | 1 |
| HITL por defecto: `mutating`/`dangerous` activos en agentes nuevos | Producto [E: cambio de comportamiento] | 0,5 |

### P2 — Auditoría fuerte, minimización avanzada y cifrado (≈ 10–15 días)

| Tarea | Tipo | Esfuerzo |
|-------|------|----------|
| Registro de respuestas de solo añadir: por respuesta, usuario, agente, versión de agente, hash de prompt, modelo, IDs de fragmentos/documentos recuperados y hash de la respuesta; trigger que impida `UPDATE`/`DELETE` salvo purga de retención | Producto [E: tabla nueva] | 4 |
| Enmascarado reversible antes del proveedor externo (DNI/NIE, IBAN, teléfono, correo) con rehidratación de la respuesta, opcional por proveedor | Producto [E: comportamiento nuevo en el gateway] | 4–5 |
| Etiquetado de contenido generado: pie o metadato en artefactos y borradores, y marca en la UI | Producto | 1,5 |
| TLS interno entre servicios (Postgres `sslmode=verify-full`, SeaweedFS, Bifrost) | [D] + configuración | 2 |
| SSE en SeaweedFS activado por defecto en instalaciones nuevas | [D] | 0,5 |
| Memoria de agente separada por usuario, si se quiere | Producto [E] | 2 |

## Decisiones del product owner (30-12-2026)

1. Mis Documentos: solo su dueño puede verlos. Admin y root no ven los documentos personales de otros usuarios (listar, buscar, descargar, vista previa). No afecta a colecciones compartidas como "Personal".
2. HITL: sigue desactivado por defecto, como ahora.
3. Citas: siguen siendo opcionales, como ahora.
4. Modo sin salida a internet: será un ajuste de la consola.
5. Registro de respuestas en tabla nueva de solo añadir: sin decisión todavía (aparcado).
6. Enmascarado reversible de datos personales antes de proveedores externos: sí, opcional por proveedor.
7. Memoria a largo plazo del agente: configurable por agente, por usuario o compartida.
