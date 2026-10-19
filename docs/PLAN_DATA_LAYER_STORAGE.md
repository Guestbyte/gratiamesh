# Plan: capa de datos, cifrado y volumen (PostgreSQL + S3)

> Inventario de lo que GratiaMesh persiste, qué conviene cifrar u ofuscar, qué exige el cumplimiento, qué debe verse en la UI, y cómo aguantar volumen en PostgreSQL 18 + SeaweedFS/S3.
>
> Complementa [`PLAN_ENCRYPTION_AT_REST.md`](PLAN_ENCRYPTION_AT_REST.md) (diseño AES-GCM de columnas). Este documento es la decisión de producto y de operación. No estima calendario.
>
> **Estado (oct 2026):** ítems 1–9 implementados. `GRATIA_DATA_KEY` escribe `WSE2`; las filas legacy `WSE1` siguen abriéndose. Secretos de proveedores, datasources y conectores van a BYTEA. El job de HNSW crea índices parciales y la búsqueda fija `hnsw.ef_search`. `S3_SSE=aes256` pide SSE-S3. Retención de chat, usage, auditoría y exports vive en `gratia.data_retention` (0 = conservar) y Settings. Políticas: [`CRYPTO_POLICY.md`](CRYPTO_POLICY.md), [`BACKUP_POLICY.md`](BACKUP_POLICY.md), [`DATA_PROCESSING.md`](DATA_PROCESSING.md).
>
> **Fuera de esta entrega:** ítem 10 (particionado mensual de `usage_log`) e ítem 11 (cifrado de columnas de documentos).

---

## 1. Decisión

Tres capas, con un orden fijo:

1. **Volumen y red (operación).** Disco cifrado del PVC de Postgres y del volumen de SeaweedFS, TLS hacia Postgres (`sslmode=require` fuera de dev) y hacia el endpoint S3. Protege un disco robado y el cable. No protege un `pg_dump` ni a quien tiene la clave de la app.
2. **Aplicación, solo secretos (código).** AES-256-GCM en la app, clave fuera de la base, para todo secreto que haya que recuperar en claro (SMTP, webhooks, memoria de agente, client secret OIDC, API keys de proveedores LLM, credenciales de datasources y de conectores de knowledge). Las contraseñas de usuario y las API keys `sl_*` / `tk_*` se quedan en hash: no se cifran.
3. **Contenido (no se cifra en la app).** Chunks, embeddings, chats, documentos originales y texto extraído siguen en claro dentro del volumen cifrado. Cifrarlos en columna rompe `pg_trgm`, FTS, `pgvector` y el reindex. La ofuscación de PII es una política de lectura (`pii_registry.handling`), no un cifrado.

PostgreSQL 18 no trae TDE. `pgcrypto` descifra dentro del servidor y no ofrece AES-GCM. No es el mecanismo principal. Fuentes: [PostgreSQL 18 — Encryption Options](https://www.postgresql.org/docs/18/encryption-options.html), [pgcrypto](https://www.postgresql.org/docs/current/pgcrypto.html), [por qué Postgres no tiene TDE transparente](https://www.pgedge.com/blog/why-postgres-lacks-transparent-data-encryption).

---

## 2. Hallazgos funcionales

Así se comporta la plataforma hoy, visto desde quien opera o desde quien hace un dump.

**La base es el sistema de registro.** Un solo PostgreSQL guarda usuarios, RBAC, agentes, chats, knowledge, jobs, evals, auditoría y la config de Bifrost (esquema del gateway, mismo clúster). SeaweedFS guarda los binarios. Tika no persiste: extrae y se olvida.

**Hay dos tratamientos de secreto, y no están unificados.**

| Tratamiento | Qué cubre | Qué ve un `SELECT` |
|-------------|-----------|--------------------|
| Hash irreversible | `users.password_hash` (Argon2id PHC), `api_keys.key_hash`, `tool_http_keys.key_hash` | No se puede recuperar la clave |
| Sello AES-256-GCM (`WSE1` + nonce + tag) | `webhook_triggers.secret_enc`, `webhook_subscriptions.secret_enc`, `app_settings.smtp_password_enc`, `agent_memory_credentials.api_key_enc`. El SSO reutiliza el mismo helper para `oidc_providers.client_secret_enc` | Ciphertext. La clave sale de `WEBHOOK_SECRET_KEY` o, si falta, de `JWT_SECRET` |
| Texto o JSON en claro | `llm_providers.api_key`, `datasources.config` (el comentario SQL dice “encrypted”; el JSON guarda `password` en claro y la API solo lo redacta al responder), `knowledge.*_inline_config` (S3, Drive, Git, web, Microsoft 365) | Secreto legible |
| Contenido de negocio en claro | chats, runs, chunks, `extracted_text`, adjuntos, exports, eval results, `audit_events`, `usage_log` | Texto y binarios legibles |

La clave de sello no tiene `key_id` ni clave previa. Rotar `JWT_SECRET` deja de abrir los secretos sellados si no había `WEBHOOK_SECRET_KEY` propio.

**El objeto no viaja cifrado.** `storage.Put` hace `PutObject` sin `ServerSideEncryption` ni SSE-C. El bucket de plataforma se crea si no existe y no fija cifrado por defecto, versionado ni lifecycle. `Get` carga el objeto entero en memoria, con tope de 100 MiB.

**La búsqueda densa no tiene índice.** `app_settings` guarda `hnsw_m=16`, `hnsw_ef_construction=64`, `hnsw_ef_search=40` (los defaults que recomienda pgvector). Ninguna migración crea `USING hnsw`, y la UI de Settings no muestra esos campos. `SearchHybridChunks` ordena con `embedding <=>` sobre `chunk_embeddings.embedding vector` (dimensión libre). Con pocos miles de chunks el secuencial es aceptable. Con cientos de miles, cada pregunta RAG lee la tabla. Los embeddings de grafo están en `DOUBLE PRECISION[]` y tampoco tienen HNSW.

**El texto sí tiene índices, y pesan.** `knowledge_chunks.content` tiene GIN `pg_trgm`. `search_vector` (FTS `simple`) tiene otro GIN. Cada reindex reescribe ambos. El trigram del cuerpo completo es el índice más caro de mantener cuando el corpus crece.

**La retención es parcial.** `job_retention_days` (default 60, UI en Settings) cubre jobs. Chats, `usage_log`, `audit_events`, resultados de eval y objetos de `exports/` no tienen plazo de borrado en producto. Borrar un usuario en cascada no garantiza borrar el objeto S3 si el `storage_key` quedó huérfano.

**La ofuscación ya existe, y no es cifrado.**

- API keys y webhook secrets se muestran una vez; después solo hay hash, prefijo o `has_*`.
- Datasources redactan claves del JSON en las respuestas (`config_secrets.go`).
- `pii_registry.handling` es `allow | mask | redact | block` sobre columnas de catálogo. No enmascara el chunk guardado.

**Cumplimiento documental.** `docs/COMPLIANCE_DOCUMENTATION.md` marca ausentes `DATA_PROCESSING.md`, `CRYPTO_POLICY.md`, `BACKUP_POLICY.md` y `LOGGING_POLICY.md`. El producto OSS no se certifica; el integrador certifica el despliegue.

---

## 3. Dónde vive cada dato

### 3.1 PostgreSQL (`schema gratia` + esquema Bifrost)

| Grupo | Tablas | Volumen que crece | Sensibilidad |
|-------|--------|-------------------|--------------|
| Identidad | `users`, `api_keys`, `oidc_user_links`, roles y grupos | Bajo | Email y nombre son datos personales. Password y API key van hasheados |
| Secretos de integración | webhooks, SMTP, memoria de agente, `llm_providers`, `datasources`, `*_inline_config` | Bajo | Alto. Mezcla de sello y claro |
| Conversación | `chat_sessions`, `chat_messages`, `conversation_items`, `response_records`, `agent_runs`, `agent_run_chunks`, `agent_run_traces` | Alto | Contenido que el usuario escribió y la respuesta del modelo |
| Knowledge | `knowledge`, `knowledge_documents`, `knowledge_chunks`, `chunk_embeddings`, grafo | El que más pesa | Documento de cliente, a menudo confidencial. Texto duplicado: objeto + `extracted_text` + chunks |
| Operación | `background_jobs`, `usage_log`, `audit_events`, `tool_invocations`, evals | Alto y append-only | Metadatos, a veces prompts dentro del payload |
| Catálogo | `data_products`, `glossary`, `pii_registry` | Bajo | La política de PII, no el dato enmascarado |
| Plataforma | `app_settings` (incluye avatar en `BYTEA` legado) | Bajo | SMTP sellado; el resto es config |

Bifrost guarda en el mismo Postgres las claves de proveedor que él mismo administra. Un dump del clúster se lleva las dos.

### 3.2 Objetos (un bucket, prefijos)

`storage.Key` arma `prefijo/id/fichero` sanitizado.

| Prefijo | Contenido | Réplica en PG |
|---------|-----------|----------------|
| `knowledge/` | Originales de colecciones y crawls | `storage_key`, `extracted_text`, chunks |
| `userdocs/` | Documentos del usuario final | metadatos de knowledge con `owner_user_id` |
| `chat/` | Adjuntos de chat | `chat_attachments` |
| `agents/`, `llms/` | Avatares | `avatar_storage_key` |
| `branding/` | Logo de instancia | `branding_avatar_storage_key` (queda también `branding_avatar_data BYTEA`) |
| `exports/` | Bundles de config (`omit` o `encrypted_payload`) | `config_exports.s3_key` |

Colecciones `source_type=s3` pueden apuntar a **otro** bucket (inline o datasource). Ese bucket no lo cifra GratiaMesh: es del cliente.

### 3.3 Lo que no es almacén

Tika, el proceso api/worker y los logs de stdout. Si el log imprime un error de exchange o un tool arg con `api_key`, el secreto sale del disco de la base y entra en el agregador de logs. Eso se trata en la política de logging, no cifrando la tabla.

---

## 4. Qué cifrar, qué hashear, qué ofuscar

| Dato | Decisión | Motivo |
|------|----------|--------|
| Password de usuario | Hash Argon2id. Ya está | No hace falta el claro |
| `sl_*`, `tk_*` | Hash SHA-256 + prefijo visible. Ya está | Igual |
| Webhook, SMTP, memoria, client secret OIDC | Sello AES-GCM. Ya está, con la salvedad de la clave | Hay que recuperar el claro para firmar o llamar |
| `llm_providers.api_key` | Pasar a `api_key_enc BYTEA` con el mismo sello | Hoy viaja en dumps |
| `datasources.config` y `*_inline_config` | Partir: JSON público (host, bucket, tenant) + `BYTEA` solo con password/token/PAT | Cifrar el JSON entero impide listar hosts sin descifrar |
| Email y nombre | En claro dentro del volumen | Hace falta buscar por email en login. Cifrarlo obliga a un índice ciego o a descifrar en cada login. No es el primer paso |
| Chats, chunks, documentos, embeddings | Volumen cifrado. Columna en claro | Si un contrato pide cifrado de campo del documento, es un modo aparte y se acepta perder búsqueda SQL sobre ese campo |
| PII dentro de un chunk | `mask` / `redact` / `block` en el camino de retrieval y de respuesta | Ofusca lo que sale, no reescribe el archivo original salvo un job explícito de redacción |
| Exports | Default `omit`. `encrypted_payload` solo con passphrase que no se guarda | Ya modelado en `secrets_mode` |
| Backups `pg_dump` y volúmenes Seaweed | Cifrar el artefacto (age, KMS o disco del destino) | El sello de columnas no cubre el contenido |

**Ofuscación que sí se configura, y ofuscación que no se ofrece.**

Sí: prefijos (`whsec_…`, `has_client_secret`), redacción en JSON de API, política por tipo de PII.

No: Base64, XOR ni “campos ofuscados” reversibles con una clave en la misma fila. Eso parece secreto y no lo es.

**Clave.** Separar `GRATIA_DATA_KEY` (32 bytes, o el material que ya deriva SHA-256) de `JWT_SECRET`. Guardar `key_id` en el blob. Durante la rotación, descifrar con la clave previa y reescribir. `make secrets-init` genera el fichero; Helm lo monta como Secret, no como ConfigMap. El detalle de formato sigue en `PLAN_ENCRYPTION_AT_REST.md` §6.

---

## 5. Cumplimiento (qué cubre cada capa)

GratiaMesh no emite un certificado. Deja los controles que el integrador enseña.

| Norma | Qué pide en la práctica | Qué hace este plan |
|-------|-------------------------|--------------------|
| GDPR art. 32 | Medidas acordes al riesgo, incluido cifrado cuando procede | Volumen + TLS + sello de secretos. El contenido de chat queda protegido por acceso (RBAC) y por disco, y se documenta así |
| GDPR art. 5.1.e | Limitación del plazo | Retención configurable de chat, usage, auditoría, eval y exports. Hoy solo jobs |
| GDPR art. 17 | Supresión | Borrado de usuario debe encolar el borrado de `storage_key` y de prefijos `userdocs/` y `chat/` |
| GDPR art. 30 / 28 | Registro de actividades y encargados | `DATA_PROCESSING.md` y `SUBPROCESSORS.md` (Postgres, SeaweedFS, Tika, Bifrost, el LLM externo). Siguen faltando |
| LOPDGDD / LSSI | Mismas bases + información en el chat white-label | Política de privacidad la pone el integrador; la UI puede enlazar una URL en Settings |
| ENS (sector público ES) | Cifrado de soportes y de comunicaciones según categoría | TLS y disco son el control de soporte. La categoría la declara el organismo, no el binario |
| ISO 27001 A.8.24 | Política de criptografía | `CRYPTO_POLICY.md`: algoritmo, dónde vive la clave, rotación, qué no se cifra |
| ISO 27001 A.8.13 / A.5.30 | Backup | `BACKUP_POLICY.md`: `pg_dump` cifrado, snapshot de volumen Seaweed, prueba de restore |
| PCI DSS 4.0 | Cifrado de PAN más allá del disco | No aplica salvo que un cliente meta PAN en documentos. El registro `pii_registry` con `block` es el control de producto; no se promete PCI por cifrar el PVC |

Referencias de cifrado en objeto: [AWS SSE-KMS](https://docs.aws.amazon.com/AmazonS3/latest/userguide/UsingKMSEncryption.html), [Bucket Keys](https://docs.aws.amazon.com/AmazonS3/latest/userguide/bucket-key.html), [Object Lock](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html), [guía prescriptiva](https://docs.aws.amazon.com/prescriptive-guidance/latest/encryption-best-practices/s3.html). En SeaweedFS 2026 el equivalente es SSE-S3 con `WEED_S3_SSE_KEK` o SSE-KMS (OpenBao/Vault, AWS, GCP). [Wiki SSE](https://github.com/seaweedfs/seaweedfs/wiki/Server-Side-Encryption).

---

## 6. Qué debe poder configurar la UI

La UI no elige el algoritmo ni pega la clave maestra. Eso es entorno. La UI enseña el estado y los plazos.

| Pantalla | Control | Permiso | Comportamiento |
|----------|---------|---------|----------------|
| Settings → Seguridad de datos | Lectura: “sello de secretos: activo / falta clave”, “disco y SSE: responsabilidad del operador” | `settings.read` | No hay interruptor para apagar el sello. Si falta clave, el alta de webhook ya falla; el panel lo dice antes |
| Settings → SMTP | Password write-only. Ya existe | `settings.manage` | Se mantiene |
| Settings → Retención | Días de jobs (ya), más chat, usage, auditoría, exports | `settings.manage` | Un job borra filas y, en exports, el objeto. Mínimo 1 día, máximo acotado. Confirmación `gmConfirm` |
| Settings → Retrieval | `hnsw_m`, `ef_construction`, `ef_search` y botón “reconstruir índice” | `settings.manage` | Hoy los tres enteros están en `app_settings` y no se aplican. El botón encola un job que hace `CREATE INDEX CONCURRENTLY` con `maintenance_work_mem` de sesión |
| Knowledge / Datasource | Campos secretos write-only, badge “guardado cifrado” cuando el BYTEA existe | el permiso actual de la pantalla | El host y el bucket siguen editables en claro |
| Identity (SSO) | Client secret write-only. Ya en el diseño SSO | `settings.manage` | Sin cambio de UX |
| Catálogo PII | `handling` por tipo. Ya existe el registro | quien edita el catálogo | Documentar que `mask` no reescribe el objeto |
| Chat / privacidad | URL de política (texto en `app_settings`) | `settings.manage` | El integrador pega el enlace LSSI/GDPR. La app no redacta la política |

No se añade un toggle “cifrar documentos” en la primera entrega. Si más adelante un contrato lo exige, es un modo de colección, con aviso de que esa colección no entra en trigram/FTS.

---

## 7. PostgreSQL: volumen y seguridad

### 7.1 Índice que falta

`chunk_embeddings.embedding` es `vector` sin dimensión fija (el modelo puede cambiar: 1536, 3072, …). pgvector exige una dimensión para HNSW. El patrón que encaja con el esquema actual:

- Un índice parcial por `embedding_model` y dimensión real, creado al terminar el primer backfill de ese modelo: `CREATE INDEX CONCURRENTLY ... ON gratia.chunk_embeddings USING hnsw ((embedding::vector(1536)) vector_cosine_ops) WHERE embedding_model = '...' AND embedding_dim = 1536`.
- Parámetros iniciales: `m=16`, `ef_construction=64`. Subirlos solo si un golden set muestra recall bajo. [pgvector](https://github.com/pgvector/pgvector) recomienda los defaults.
- `hnsw.ef_search` con `SET LOCAL` en la transacción de búsqueda, leído de `app_settings` (default 40, y nunca por debajo del `LIMIT`).
- `maintenance_work_mem` alto **solo en la sesión del build**. El autovacuum hereda el valor global (`autovacuum_work_mem = -1`) y puede multiplicarlo por `autovacuum_max_workers`. [Notas de build HNSW](https://www.dbgorilla.com/learn/postgres/why-is-my-pgvector-hnsw-index-taking-forever-to-build/).
- Por encima de varios millones de vectores, valorar `halfvec` o cuantización binaria con rerank. No es el primer índice.

Los embeddings de grafo (`DOUBLE PRECISION[]`) se migran a `vector(N)` cuando se indexen. Hasta entonces el recorrido del grafo no debe usarse como búsqueda semántica de corpus.

### 7.2 Índices que ya están y cómo no ahogarse

- GIN trigram sobre `knowledge_chunks.content` y GIN sobre `search_vector`: correctos para el híbrido RRF. En corpus grandes, el trigram domina el tamaño. Medir `pg_relation_size` antes de añadir otro GIN.
- `usage_log (user_id, created_at DESC)` y el equivalente por provider: sirven al dashboard. Cuando la tabla pase de decenas de millones, particionar por mes y dejar caer la partición vieja en lugar de `DELETE` masivo.
- `background_jobs`: el índice de la cola (`SKIP LOCKED`) se mantiene. El retenedor de 60 días evita que el índice de pendientes crezca con historia.
- `oidc_auth_states` (en SSO): índice por `created_at` y el reaper de 10 minutos. Sin reaper, la tabla es basura de login.

### 7.3 Parámetros de instancia

Punto de partida, luego medir:

- `shared_buffers` alrededor del 25 % de RAM del pod de Postgres, no del nodo entero si convive con Seaweed.
- `effective_cache_size` holgado para que el planificador prefiera el HNSW cuando exista.
- `work_mem` moderado: el híbrido hace tres ordenaciones por consulta.
- `autovacuum_vacuum_scale_factor` más bajo en `chat_messages`, `usage_log`, `background_jobs` y `chunk_embeddings` (mucho update/delete en reindex).
- Tras un reindex grande de HNSW, `VACUUM` es lento (un worker por índice). No lanzar dos rebuilds a la vez.
- App con rol sin `SUPERUSER`. Migraciones con otro rol. `statement_timeout` en el rol de la API. `search_path=gratia,public` como ya fija `DATABASE_URL`.
- `pg_stat_statements` ya se crea en `00001`. Sirve para ver el secuencial de `<=>` antes y después del índice.

### 7.4 Seguridad del motor

- `hostssl` y certificados en cualquier entorno que salga de la máquina de dev. El `sslmode=disable` de k3s-dev se queda en dev.
- Password `scram-sha-256`. MD5 está deprecado en PostgreSQL 18.
- El rol de la app no lee `pg_read_file` ni el esquema de backups.
- Logs de Postgres con `log_statement` distinto de `all` en prod: un `INSERT` de datasource metería el password en el log del motor.
- Backups lógicos cifrados y probados. El volumen LUKS/EBS/disco de cloud no sustituye esa prueba.

---

## 8. S3 / SeaweedFS: volumen y seguridad

### 8.1 Cifrado del objeto

| Despliegue | Control |
|------------|---------|
| SeaweedFS (el de k3s-dev y el self-hosted de referencia) | `WEED_S3_SSE_KEK` (32 bytes hex) igual en todos los gateways S3. Cifrado por defecto del bucket. Política que deniega `PutObject` sin `s3:x-amz-server-side-encryption`. La app envía `AES256` en `Put` |
| Amazon S3 | SSE-KMS con clave gestionada por el cliente y S3 Bucket Keys (baja el coste de KMS en millones de objetos). TLS obligatorio (`aws:SecureTransport`) |
| Bucket externo de una colección | Responsabilidad del cliente. La ficha de knowledge lo dice. GratiaMesh no re-cifra ese objeto al leerlo |

SSE-C (la app manda la clave en cada GET) solo si un contrato prohíbe que el almacenamiento tenga la clave. Complica range reads y backups. No es el default.

Object Lock (Compliance) solo para el prefijo `audit/` o exports legales si un cliente lo pide. Exige versionado y una retención que ni el root puede acortar. No se activa en el bucket de knowledge: el usuario debe poder borrar un documento.

### 8.2 Volumen

- Un bucket, prefijos por función. Separar buckets solo cuando el cifrado o la retención cambian (por ejemplo exports frente a knowledge).
- Lifecycle: `exports/` a los N días alineados con la retención de UI; abortar multipart uploads a los 7 días.
- Versionado apagado en `knowledge/` y `chat/` salvo requisito. Encendido, un reindex duplica el coste y el borrado GDPR deja versiones.
- `Put` de ficheros grandes debería pasar a multipart en streaming. Hoy el body es `[]byte`. El tope de 100 MiB en `Get` es un fusible; los originales por encima se rechazan o se streamean, no se leen enteros en el worker.
- El texto extraído en PG es deliberado (reindex sin volver a Tika). El coste es disco doble. No se elimina en este plan.
- Job de reconciliación: `storage_key` sin objeto, y objeto sin fila. Hoy un fallo a medias deja huérfanos.
- SeaweedFS escala en volumen servers; el cuello de la app es el listado de prefijos (`knowledge_s3_max_objects` / `max_enqueue` ya están en Settings). Esos topes se quedan.

### 8.3 Acceso

- Credencial de la app distinta de la del operador. En AWS, policy por prefijo. En Seaweed, identidad S3 dedicada y el filer no publicado fuera del clúster.
- Endpoint interno en HTTP solo dentro de la red del clúster. Cualquier exposición exterior, TLS.
- Los logs del SDK no imprimen el body ni la signing key.

---

## 9. Plan de implementación

Orden por dependencia. Complejidad según `AGENTS.md` §14.

| Ítem | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|------|-------------|------|--------|------------|--------------|
| 1. HNSW parcial por modelo + `SET LOCAL hnsw.ef_search` en `vectorrepo` | `L` | ~400 Go + SQL | medio (recall y locks) | `vectorrepo/`, migración, job de rebuild | `make test` con fixture de vectores; `EXPLAIN` muestra Index Scan |
| 2. UI Retrieval: los tres parámetros ya guardados y botón de rebuild | `M` | ~200 frontend | bajo | `settings.astro`, handler settings | E2E settings; `make frontend-embed` |
| 3. `llm_providers.api_key` → `api_key_enc`, lectura dual | `M` | ~250 | medio (corta el upstream si el descifrado falla) | migración, `llmgateway` | `make test`; fila legacy sigue llamando al proveedor |
| 4. Extraer secretos de `datasources.config` y `*_inline_config` a BYTEA | `L` | ~700 | alto (conectores S3/Drive/Git/M365) | `datasources/`, `knowledgesvc/`, handlers, export | `make test`; probe con password sellado; export `omit` no incluye el BYTEA |
| 5. `GRATIA_DATA_KEY` + `key_id` + rewrap, dejar de derivar solo de `JWT_SECRET` | `M` | ~300 | medio | `webhooks` crypto, Helm, `secrets-init` | roundtrip con dos claves; rotar JWT no invalida secretos |
| 6. `Put` con SSE AES256 + KEK documentada en deploy | `S` | ~80 Go + chart | bajo | `storage/s3.go`, `deploy/` | integration Seaweed con KEK; Put sin header falla si la policy lo exige |
| 7. Retención de chat, usage, audit, exports + borrado de objetos al borrar usuario | `L` | ~500 | medio (borrado de más) | jobs, handlers users, UI settings | test del job con reloj fijo; objeto de export desaparece |
| 8. Reconciliación de huérfanos S3 | `M` | ~250 | bajo | `jobs/`, `storage/` | fixture de key sin fila |
| 9. `CRYPTO_POLICY.md`, `BACKUP_POLICY.md`, `DATA_PROCESSING.md` | `S` | ~200 docs | bajo | `docs/` | revisión contra este plan |
| 10. Particionado mensual de `usage_log` (cuando el volumen lo pida) | `L` | ~400 SQL | medio | migración, queries de dashboard | `EXPLAIN` en el rango de 24 h no toca particiones viejas |
| 11. Cifrado de columna de documentos | fuera | — | alto | — | Solo con contrato. No entra en esta cola |

El ítem 1 es el que cambia el funcionamiento con volumen. Los ítems 3 y 4 cierran el agujero de los dumps. El 6 cierra el disco de objetos. El 2 y el 7 son lo que el operador ve.

---

## 10. Qué no entra

- TDE de terceros (`pg_tde`) como sustituto del sello de secretos.
- Cifrar embeddings o el texto indexado.
- KMS obligatorio en el binario OSS. El KMS aparece cuando el despliegue es AWS o Vault.
- Garantía frente a quien controla a la vez el proceso api y la clave. Esa persona descifra. El control es separar el Secret de Kubernetes del acceso SQL.
- Certificar SOC 2 / ENS desde el repositorio.

---

## 11. Fuentes

- PostgreSQL 18, [18.8 Encryption Options](https://www.postgresql.org/docs/18/encryption-options.html) y [pgcrypto](https://www.postgresql.org/docs/current/pgcrypto.html).
- pgvector, parámetros HNSW y `maintenance_work_mem`: [documentación](https://github.com/pgvector/pgvector) y notas de build (2026) sobre el aviso “graph no longer fits”.
- S3: SSE-KMS, Bucket Keys, Object Lock, cifrado por defecto SSE-S3 desde 2023.
- SeaweedFS wiki Server-Side Encryption (KEK `WEED_S3_SSE_KEK`, SSE-KMS, política `s3:x-amz-server-side-encryption`), revisión 2026.
- Inventario de código: `migrations/00001`, `00008`, `00064`, `00066`, `00067`, `00081`, `00089`, `00094`, `00097`, `00101`; `internal/storage/s3.go`; `internal/repository/vectorrepo/repo.go`; `internal/webhooks` (sello); `internal/datasources/config_secrets.go`; `pii_registry` en `00047`.
