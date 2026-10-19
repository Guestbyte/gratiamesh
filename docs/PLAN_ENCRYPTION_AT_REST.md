# Plan: Encryption at Rest (DB-first, opcional) para GratiaMesh

> Plan específico para cubrir cifrado en reposo de datos y secretos en GratiaMesh, alineado con TODO_DEFERRED.md (privado), [`COMPLIANCE_DOCUMENTATION.md`](COMPLIANCE_DOCUMENTATION.md), [`SECURITY.md`](../SECURITY.md) y los planes de credenciales ya esbozados en [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) y [`PLAN_VECTOR_STORE_PROVIDERS.md`](PLAN_VECTOR_STORE_PROVIDERS.md).
>
> **Estado actual:** diseño de cifrado de columnas (ago 2026). El inventario de datos, el hueco de índices y el plan de volumen/S3 están en [`PLAN_DATA_LAYER_STORAGE.md`](PLAN_DATA_LAYER_STORAGE.md) (oct 2026). · **Prioridad:** P2 seguridad/compliance · **Riesgo del gap actual:** medio-alto si se usa en entornos multiusuario o regulados.

---

## 1. Resumen ejecutivo

**Respuesta corta:** sí conviene implementar `encryption at rest`, pero en este plan lo tratamos como **opcional en instalación** y con un **DB-first PMV**: primero ciframos en la DB lo sensible (PII + secretos + keys), y dejamos el cifrado de volumen/infra y KMS para fases posteriores.

En GratiaMesh hay dos problemas distintos:

1. **Datos generales en PostgreSQL / SeaweedFS**: la medida primaria suele ser **cifrado de volumen / disco / storage gestionado** (recomendado, pero no es el PMV).
2. **Secretos y configuraciones sensibles dentro de filas PostgreSQL**: hace falta **cifrado a nivel aplicación (columna/campo)** para que no queden en plaintext en backups lógicos, dumps SQL o lecturas directas de tablas.

La decisión recomendada es un modelo **por capas** (pero con un PMV DB-first):

- **Capa 1. Infra (opcional en instalación):** disco/volumen cifrado para PostgreSQL, SeaweedFS y nodos k8s.
- **Capa 2. App (PMV opcional, DB-first):** AES-256-GCM para secretos persistidos (y PII/keys si aplica).
- **Capa 3. App opcional para datos de alto impacto:** solo si un caso regulado lo exige; evitar cifrar chunks/vector store indiscriminadamente porque rompe búsqueda, operativa y debugging.

---

## 2. Problema actual

Hoy el repositorio ya reconoce el gap:

- `TODO_DEFERRED.md` incluye `Encryption System (AES, RSA)` y `Encryption at rest`.
- `COMPLIANCE_DOCUMENTATION.md` marca pendiente un `CRYPTO_POLICY.md`.
- `MICROSOFT365_KNOWLEDGE_IMPLEMENTATION.md` documenta que los `*_inline_config` se almacenan en texto plano en PostgreSQL y dependen del cifrado de volumen en producción.
- `PLAN_RBAC_AND_KEYCLOAK.md` y `PLAN_VECTOR_STORE_PROVIDERS.md` ya apuntan al patrón correcto para secretos concretos: columnas `BYTEA` cifradas con clave de app.

### 2.1 Riesgos del estado actual

- Un `pg_dump` expone secretos inline si el dump sale del perímetro.
- Un operador con acceso SQL puede leer credenciales persistidas en claro.
- Un backup lógico o snapshot restaurado en otro entorno sigue siendo legible.
- La estrategia actual depende demasiado de “storage encryption” del proveedor, que protege discos robados pero **no** reduce exposición interna ni de dumps.

---

## 3. Objetivos y no objetivos

### 3.1 Objetivos

- Proteger **secretos persistidos** contra lectura directa en DB y backups lógicos.
- Establecer un baseline de **cifrado en reposo** (DB-first) para despliegues self-hosted y gestionados cuando la instalación lo active.
- Definir un patrón único reutilizable para OIDC, datasources, vector stores externos, API keys y futuros conectores.
- Permitir **rotación de claves** sin reescribir media arquitectura.
- Mantener el principio del repo: **PG único datastore** y cambios quirúrgicos.

### 3.2 No objetivos

- No cifrar indiscriminadamente todas las columnas textuales “por si acaso”.
- No introducir KMS/HSM obligatorios en la primera iteración.
- No cifrar embeddings ni texto indexado de forma que inutilice `pgvector`, `pg_trgm` o RRF.
- No prometer “zero trust against DB admins”; la app debe poder descifrar durante operación normal.

---

## 4. Decisión propuesta

### 4.1 Modelo híbrido (PMV opcional)

| Capa | Qué protege | Decisión |
|------|-------------|----------|
| **Infra / storage** | discos, PVCs, snapshots físicos, volumen robado | **Recomendada** (opcional en instalación; fases posteriores) |
| **App / columna** | dumps SQL, lecturas directas de tablas, backups lógicos | **PMV opcional** para secretos (y PII/keys si aplica) |
| **KMS/HSM** | custodia/rotación externa de claves | **Opcional** V2 |

### 4.2 Regla de diseño

**Regla simple:** todo valor que hoy se considera “secret” en responses, formularios o handlers debe almacenarse **cifrado por aplicación** si persiste en DB.

Eso incluye, como mínimo:

- `client_secret`
- `api_key`
- `token`
- `password`
- `secret`
- `aws_secret_access_key`
- credenciales OAuth/M365/Git/S3/datasources inline
- futuras credenciales de MCP, tools externas o vector stores remotos

En cambio, estos datos **no** se cifran en V1:

- chunks de knowledge
- embeddings
- metadatos de documentos no secretos
- prompts, mensajes y trazas normales

Si un cliente exige cifrar también conversaciones o documentos completos, tratarlo como extensión P3 con impacto funcional explícito.

---

## 5. Inventario de datos y tratamiento recomendado

| Dominio | Ejemplos | Estado objetivo |
|--------|----------|-----------------|
| **Secrets de app** | JWT-related keys fuera de DB, datasource secrets, OIDC client secret, external API keys | Secret de entorno + cifrado app si persiste |
| **Configs mixtas** | `config JSONB` con campos secretos y no secretos | Separar o cifrar solo subcampos secretos |
| **Datos operativos** | users, agents, runs, jobs, métricas | cifrado de volumen (fase posterior) |
| **Knowledge raw / docs** | blobs, adjuntos, objetos S3 | cifrado de volumen / bucket (fase posterior) |
| **Embeddings e índices** | pgvector / índices trigram | cifrado de volumen (fase posterior) |
| **Backups** | dumps SQL, snapshots, export bundles | cifrado/retención fuera de la app (fase posterior) |

### 5.1 Donde hay más deuda hoy

1. `datasources.config`
2. `knowledge` / `datasource` inline configs con secretos
3. futuros `oidc_providers.client_secret_encrypted`
4. futuros `vector_store_configs.api_key_encrypted`

---

## 6. Arquitectura recomendada

### 6.1 Patrón de cifrado de aplicación

- Algoritmo: **AES-256-GCM**
- Formato almacenado: `version || key_id || nonce || ciphertext`
- Columnas: `BYTEA`
- Encoding para JSON/API: nunca exponer ciphertext salvo export administrativo explícito

Motivos:

- AES-GCM ya cubre confidencialidad + integridad.
- Evita meter RSA donde no hace falta; RSA no es el primitive correcto para cifrado masivo de columnas.
- Permite versionar formato y soportar rotación.

### 6.2 Gestión de claves

Variables/secretos nuevos recomendados:

- `GRATIA_APP_ENCRYPTION_KEY_CURRENT`
- `GRATIA_APP_ENCRYPTION_KEY_PREVIOUS` (opcional durante rotación)
- `GRATIA_APP_ENCRYPTION_KEY_ID`

Reglas:

- 32 bytes aleatorios mínimo.
- Nunca commitear defaults funcionales.
- `make secrets-init` debe generar la clave en `.secrets/` para dev/self-hosted.
- En Helm, la clave vive solo en `Secret`, no en `ConfigMap`.

### 6.3 API interna propuesta

```go
// internal/cryptoenvelope/service.go
type Service interface {
    EncryptString(plaintext string) ([]byte, error)
    DecryptString(ciphertext []byte) (string, error)
    IsEncrypted(raw []byte) bool
    Rewrap(ciphertext []byte) ([]byte, error)
}
```

Notas:

- Servicio pequeño y centralizado; no repartir AES/GCM por handlers.
- Interfaces donde se consumen; implementación concreta en `internal/cryptoenvelope`.
- `IsEncrypted` permite migraciones graduales sobre filas legacy en plaintext.

---

## 7. Modelo de datos recomendado

### 7.1 Principio

Evitar meter secretos dentro de `JSONB` compartido si se puede extraer a columnas dedicadas.

Orden de preferencia:

1. **Mejor:** mover secretos a columnas `BYTEA` separadas.
2. **Aceptable:** mantener `JSONB` no secreto + columna `secret_config_encrypted BYTEA`.
3. **Evitar:** cifrar el `JSONB` entero si contiene campos no secretos que luego la app necesita filtrar/mergear.

### 7.2 Patrón recomendado para configs mixtas

```sql
ALTER TABLE gratia.datasources
    ADD COLUMN config_public JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN config_secret_encrypted BYTEA NULL;
```

Ejemplo conceptual:

- `config_public`:
  - host
  - bucket
  - tenant_id
  - site_url
- `config_secret_encrypted`:
  - password
  - api_key
  - client_secret
  - PAT

Ventajas:

- `GET`/`PUT` pueden seguir redactando como hoy.
- `MergeSecrets` puede evolucionar a `MergeSecretPayload`.
- Se evita serializar secretos en estructuras públicas o logs.

### 7.3 Compatibilidad con legacy

Migración en dos pasos:

1. Añadir columnas nuevas y escribir dualmente.
2. Backfill desde plaintext legacy.
3. Lectura prioriza columna cifrada.
4. Cuando el backfill termine, borrar secretos del `JSONB` legacy.

---

## 8. Alcance por fases

### Fase A — PMV DB-first (opcional en instalación)

**Objetivo:** cifrar en PostgreSQL **solo lo sensible**: PII + secretos + keys persistidos en DB.

Esta fase debe poder activarse/desactivarse en instalación (Helm/env). Si se desactiva, el sistema opera en modo legacy (plaintext) pero manteniendo el enmascarado/redacción en APIs como ya existe hoy.

Incluye:

- Introducir/usar `internal/cryptoenvelope/` para cifrar payloads sensibles persistidos.
- Definir una lista inicial (PMV) de campos DB a cifrar: `secrets de app`, `API keys`, `client_secret`/`provider secrets`, y **PII** (por ejemplo email/nombres si se decide como objetivo).
- Definir un flag de instalación, por ejemplo:
  - `GRATIA_ENCRYPTION_AT_REST_DB_ENABLED=true|false`
  - o equivalente Helm (p.ej. `apiConfig.encryption.db.enabled`)
- Diseñar lectura dual para compatibilidad:
  - si una fila es legacy (plaintext) se devuelve/usa como tal;
  - si es ciphertext se descifra.

Entrega:

`PMV: DB encryption de PII+secrets+keys` — `M` / ~300–600 LOC (modelo + adaptadores + tests) / riesgo medio / superficie `internal/`, `migrations/` + handlers / verificación: `make test`

### Fase B — Librería de cifrado de aplicación

**Objetivo:** introducir un único primitive reutilizable.

Incluye:

- `internal/cryptoenvelope/`
- tests unit de roundtrip, key mismatch, ciphertext corrupto, rotación
- carga fail-closed si falta clave en perfiles que requieren encryption

Entrega:

`Crypto envelope service` — `M` / ~200–300 LOC backend+tests / riesgo medio / superficie `internal/` / verificación `make test`

### Fase C — Persisted secrets (entendiendo configs mixtas)

**Objetivo:** eliminar plaintext para los secretos de mayor impacto.

Orden recomendado:

1. OIDC provider secrets
2. vector store external API keys
3. datasource inline secrets
4. knowledge source inline secrets

Entrega:

`Persisted secrets encryption` — `L` / ~400–700 LOC backend+migrations+tests / riesgo medio / superficie `migrations/`, `handlers/`, `datasources/`, `knowledgesvc/` / verificación `make test` + fixtures de migración

### Fase D — Rotación y observabilidad mínima

**Objetivo:** no quedar atrapados en una única clave eterna.

Incluye:

- `key_id` en ciphertext
- soporte decrypt con clave previa
- comando/runbook de rewrap
- métrica simple de filas legacy pendientes de migrar

Entrega:

`Key rotation + rewrap` — `M` / ~200–350 LOC / riesgo medio / superficie `internal/cryptoenvelope/`, jobs/runbook / verificación `make test` + smoke con dos claves

### Fase E — Compliance docs

**Objetivo:** cerrar el hueco documental.

Incluye:

- `docs/CRYPTO_POLICY.md`
- política de backups cifrados
- checklist de instalación para infra (volúmenes cifrados / PVC / storage) como “fase opcional”
- decisión explícita sobre KMS opcional

Entrega:

`Crypto policy docs` — `S` / ~100–180 LOC docs / riesgo bajo / superficie `docs/` / verificación revisión documental

---

## 9. Cambios concretos por área

### 9.1 Backend

- Nuevo paquete `internal/cryptoenvelope/`
- helpers de marshal/unmarshal de payload secreto
- adaptación de `datasources.MergeSecrets`
- redacción de responses sin cambios funcionales hacia el cliente

### 9.2 Migraciones Goose

Agregar columnas `*_encrypted BYTEA` o `config_secret_encrypted BYTEA`.

Evitar migraciones destructivas en el primer paso.

### 9.3 Helm / deploy

- mover claves de cifrado a `Secret`
- eliminar placeholders que parezcan válidos para prod
- documentar dependencia de storage encryption en infra

### 9.4 CLI / export

Si a futuro hay export/import de configuración:

- el formato exportado debe omitir secretos o ir cifrado con passphrase
- nunca serializar plaintext por defecto

---

## 10. Decisiones explícitas

### 10.1 Lo que sí

- **AES-256-GCM**
- **cifrado por aplicación para secretos persistidos** (y PII/keys en PMV)
- **cifrado de volumen para datos generales** (recomendado, pero no PMV)
- **rotación con clave actual + previa**
- **migración gradual compatible**

### 10.2 Lo que no

- **RSA** para cifrado de columnas
- **pgcrypto como estrategia principal** si la clave vive en la misma DB o en SQL ad hoc
- **TDE como único control** sin resolver secretos en dumps
- **cifrar embeddings/chunks** en V1

---

## 11. Riesgos y tradeoffs

| Riesgo | Impacto | Mitigación |
|-------|---------|------------|
| Complejidad en configs mixtas JSONB | media | separar `public` vs `secret` |
| Legacy rows en plaintext durante transición | media | dual read + backfill + métrica |
| Rotación mal ejecutada | alta | `key_id` + clave previa + runbook |
| Falsa sensación de seguridad (“ya hay encryption at rest”) | alta | documentar límites de TDE/volume encryption |
| Logs accidentales de secretos antes de cifrar | alta | revisar logs en rutas de create/update |

---

## 11b. Desventajas (funcionalidad)

1. **Compatibilidad dual**: mientras convive plaintext y ciphertext, aparecen reglas distintas en código (leer, redactar, decidir cuándo descifrar). Eso aumenta superficie de bugs.
2. **Cambios de schema**: mover campos a `BYTEA` (o agregar columnas cifradas) implica migraciones coordinadas con handlers + tests + fixtures.
3. **Menos “inspectabilidad”**: debug operativo y soporte requieren herramientas internas para ver datos descifrados (o trazas seguras). Ver el valor “a mano” en SQL deja de ser trivial.
4. **PII en particular**: si se cifra email/nombres, operaciones como búsqueda por email, filtros o uniqueness constraints pueden requerir hashes deterministas/índices auxiliares (no se asume en PMV).
5. **Redacción vs capacidad real**: si el cifrado es opcional y se desactiva, hay que seguir garantizando que los endpoints jamás devuelven secretos en claro (como ya hace el repo para `*_inline_has_secret` y vaciado).

## 11c. Desventajas (performance)

1. **Overhead CPU**: AES-GCM añade coste por encrypt/decrypt; el impacto será mayor si hay muchos writes/reads de configs y secretos (no suele ser el camino más caliente del chat, pero sí afecta a endpoints de update/create de datasources/knowledge).
2. **Latencia extra en lecturas**: para endpoints que devuelven objetos completos (datasources/knowledge), descifrar en caliente aumenta tiempo de respuesta si la carga crece.
3. **Tamaño de fila**: ciphertext suele ser más grande que el plaintext; puede aumentar I/O y presión sobre cache de buffer.
4. **Indexación y consultas**: no se pueden usar búsquedas/joins/sorts sobre el plaintext cifrado. Para funcionalidades (p.ej. buscar por email) se necesitarían columnas hash separadas o limitar PMV a campos no consultables.
5. **Backfill**: en migraciones de “plaintext → encrypted” puede haber picos al rewrap si se hace en lote. Mitigación: backfill incremental, jobs con límites y ventanas de baja carga.

---

## 12. Verificación

### 12.1 Tests

- unit: encrypt/decrypt roundtrip
- unit: ciphertext corrupto falla
- unit: clave incorrecta falla
- unit: rewrap conserva plaintext
- integration: create/update datasource no persiste secreto en claro
- integration: migración legacy → encrypted

### 12.2 Checks manuales

1. Crear datasource con secreto inline.
2. Verificar que `GET` sigue mostrando flags redacted.
3. Consultar la fila en PostgreSQL y confirmar que el secreto no aparece en plaintext.
4. Ejecutar backup lógico de muestra y confirmar que el contenido exportado sigue cifrado.

### 12.3 Comandos de cierre

```bash
make test
make test-v
```

Si la fase toca migraciones sensibles o concurrencia en jobs de backfill:

```bash
make test-race
```

---

## 13. Orden recomendado de ejecución

1. **Fase A (PMV)**: DB encryption opcional para PII+secrets+keys (fields iniciales)
2. **Fase B**: consolidar `cryptoenvelope` como primitive único + tests/rotación básica
3. **Fase C**: ampliar cobertura a configs persistidas más completas (datasources/knowledge inline secrets)
4. **Fase D**: key rotation + rewrap
5. **Fase E**: infra checklist + `CRYPTO_POLICY.md` + KMS opcional

Razón: primero cerrar el patrón para datos nuevos, luego migrar legacy. Así se evita perseguir múltiples formatos de secreto a la vez.

---

## 14. Recomendación final

La recomendación para GratiaMesh es:

- tratar **`encryption at rest` como opcional de instalación** (DB-first en PMV);
- tratar **secretos persistidos como problema aparte** y resolverlos con **AES-GCM a nivel aplicación**;
- dejar **cifrado de volumen (infra)** y **KMS/HSM** como integración posterior, no como prerequisito del PMV.

Con esto GratiaMesh cubre el hueco más importante sin romper su arquitectura actual ni sabotear RAG, vectores o debugging operativo.
