# Propuesta OWL para GratiaMesh

## Objetivo

Definir una capa semantica basada en **OWL (Web Ontology Language)** para que GratiaMesh pueda:

- modelar el significado de entidades (`LLM`, `Agent`, `Knowledge`, `Datasource`, `Index`, `Tool`);
- razonar sobre reglas de seguridad y gobernanza;
- habilitar interoperabilidad entre multiples conocimientos y agentes;
- preparar el camino para **data products** como activo transversal.

Esta propuesta toma como base la vision de GratiaMesh como AI Mesh Platform y su backlog de paridad funcional (`gratiamesh/TODO.md`), especialmente los puntos de `knowledge`, `datasources`, `indexes`, gobierno ENS y data products.

---

## 1) Concepto: que aporta OWL en GratiaMesh

OWL no reemplaza a la base de datos ni a los modelos LLM; actua como una **capa de significado y reglas** encima de ellos.

En terminos practicos para GratiaMesh:

1. **Grounding ontologico**  
   Evita ambiguedades: "knowledge", "data product", "fuente sensible", "agente externo", etc. quedan tipados formalmente.

2. **Razonamiento (reasoning)**  
   Permite inferencias automáticas: por ejemplo, si un conocimiento contiene PII, entonces cualquier agente que lo consuma requiere controles reforzados.

3. **Gobierno y trazabilidad**  
   Las politicas de acceso/proteccion se expresan como reglas semanticas auditables, alineables con ENS.

4. **Interoperabilidad entre modulos**  
   Conecta de forma coherente API REST, flujo `/raw`, agentes, tools, datasources e indexes, sin hardcodear mapeos ad hoc.

---

## 2) Aplicabilidad al estado actual y roadmap de GratiaMesh

Relacion directa con funcionalidades actuales y del TODO:

- **LLMs y Agents** (`/api/v1/llm`, `/api/v1/agents`, `/raw/v1/models`): OWL define capacidades, restricciones y compatibilidades.
- **Knowledge + Indexes + Datasources** (secciones 6, 7 y 8 del TODO): OWL modela el linaje desde origen hasta uso por agentes/tools.
- **Guardrails, costes y limites** (ideas del TODO): OWL clasifica riesgos y politicas para activar controles por contexto.
- **Auditoria y cumplimiento**: OWL referencia eventos/auditorias como evidencia de decisiones.

Resultado: GratiaMesh pasa de "catalogo de configuraciones" a **grafo semantico operativo** para IA en produccion.

---

## 3) Propuesta de ontologia base (v1)

### 3.1 Clases principales

- `gm:LLM`
- `gm:Agent`
- `gm:Knowledge`
- `gm:DataProduct`
- `gm:Datasource`
- `gm:Index`
- `gm:Tool`
- `gm:User`
- `gm:Role`
- `gm:Policy`
- `gm:SecurityLevel`
- `gm:DataClassification`
- `gm:AuditEvent`

### 3.2 Relaciones recomendadas (object properties)

- `gm:usesLLM (Agent -> LLM)`
- `gm:usesKnowledge (Agent -> Knowledge)`
- `gm:publishesDataProduct (Knowledge -> DataProduct)`
- `gm:derivedFromDatasource (Knowledge|DataProduct -> Datasource)`
- `gm:indexedIn (Knowledge|DataProduct -> Index)`
- `gm:invokesTool (Agent -> Tool)`
- `gm:governedBy (Agent|Knowledge|DataProduct|Datasource -> Policy)`
- `gm:hasSecurityLevel (Knowledge|DataProduct|Datasource -> SecurityLevel)`
- `gm:hasClassification (Knowledge|DataProduct|Datasource -> DataClassification)`
- `gm:accessibleByRole (Knowledge|DataProduct|Tool -> Role)`
- `gm:ownedBy (Knowledge|DataProduct|Datasource -> User|Role)`
- `gm:producedAuditEvent (Agent|Tool|Policy -> AuditEvent)`

### 3.3 Atributos clave (data properties)

- `gm:containsPII` (boolean)
- `gm:containsSpecialCategoryData` (boolean)
- `gm:retentionDays` (integer)
- `gm:encryptionRequired` (boolean)
- `gm:maskingRequired` (boolean)
- `gm:allowedRegions` (string list)
- `gm:maxTokenBudget` (integer)
- `gm:costCenter` (string)

---

## 4) Vinculos entre entidades (LLMs, agentes, knowledge, etc.)

### Flujo semantico recomendado

1. `Datasource` ingiere datos.
2. `Knowledge` representa conocimiento curado desde una o varias `Datasource`.
3. `Index` materializa capacidades de recuperacion semantica.
4. `DataProduct` empaqueta conocimiento reutilizable con contrato de uso.
5. `Agent` consume `Knowledge`/`DataProduct` y llama `Tool`.
6. `LLM` ejecuta inferencia con restricciones definidas por `Policy`.

### Multiples knowledges y multiples agentes

Si, se puede y se recomienda:

- un `Agent` puede usar muchos `Knowledge` (`usesKnowledge` multivalor);
- un `Knowledge` puede ser usado por muchos `Agent` (grafo many-to-many);
- un `DataProduct` puede publicarse desde varios `Knowledge` (con versionado y linaje);
- distintos agentes pueden compartir un mismo `DataProduct` con politicas distintas por rol/entorno.

Esta estructura habilita reutilizacion sin duplicar datos y mejora control de cambios.

---

## 5) Reglas de ofuscacion y proteccion: si, y de forma declarativa

### 5.1 Que reglas se pueden modelar

- **Ofuscacion/masking** por clasificacion (`PII`, datos sensibles, secretos).
- **Minimizacion**: exponer solo atributos necesarios al agente/tool.
- **Control de acceso** por rol, tenant, entorno.
- **Retencion y borrado** por tipo de dato.
- **Restricciones por proveedor LLM** (ej. no enviar datos clasificados a modelos no autorizados).

### 5.2 Ejemplos de reglas (semantica de negocio)

- Si `Knowledge.hasClassification = PII`, entonces `maskingRequired = true`.
- Si `DataProduct.containsSpecialCategoryData = true`, entonces solo `Role=admin` o `Role=dpo` puede acceder.
- Si `Datasource` no cumple politica de cifrado, no se permite publicar `DataProduct`.
- Si `Agent` usa un `LLM` externo y la politica exige soberania, bloquear ejecucion o redirigir.

### 5.3 Donde ejecutar estas reglas

Arquitectura sugerida:

- OWL como modelo de dominio y relaciones;
- SHACL/SWRL (o motor de politicas equivalente) para validacion y reglas operativas;
- enforcement en los servicios de GratiaMesh (API, router de agentes, tools, pipeline de indexacion).

---

## 6) Gobierno de datos y alineacion ENS (Esquema Nacional de Seguridad)

Propuesta de controles por capas:

1. **Clasificacion y etiquetado**  
   Tipar activos (`Knowledge`, `DataProduct`, `Datasource`) con `SecurityLevel` y `DataClassification`.

2. **Control de acceso robusto**  
   RBAC/ABAC semantico: permisos por rol + contexto (tipo de dato, sensibilidad, origen, entorno).

3. **Proteccion criptografica y de secretos**  
   Cifrado en reposo/en transito; secretos fuera de payloads visibles; API keys enmascaradas y rotables.

4. **Trazabilidad y auditoria**  
   Cada decision de acceso/denegacion genera `AuditEvent` con causa semantica ("que regla aplico").

5. **Integridad y versionado**  
   Version de ontologia, version de politicas y version de data product para reproducibilidad.

6. **Gestion de riesgo operativo**  
   Limites de coste/tokens y guardrails vinculados a clasificacion de datos y criticidad del proceso.

Este enfoque encaja con la filosofia ENS: gestion proporcional del riesgo, trazabilidad, control de acceso, proteccion de informacion y mejora continua.

---

## 7) Relacion con Data Products en GratiaMesh

Si, esta directamente vinculado y es una de las aplicaciones mas fuertes.

En `TODO.md` ya aparece la idea de extraer data products desde knowledges, gestionarlos como activo transversal y publicarlos/vincularlos a agentes y llms. OWL permite materializarlo de forma gobernable:

- `DataProduct` como entidad de primer nivel (no solo metadata suelta).
- Linaje explicito: `DataProduct <- Knowledge <- Datasource`.
- Politicas heredables: un `DataProduct` puede heredar y extender reglas del `Knowledge` origen.
- Publicacion controlada: un `DataProduct` puede exponerse como `Knowledge` consumible por herramientas/agentes.

En resumen: OWL aporta el "contrato semantico" que convierte data products en objetos operables y auditables dentro de la malla.

---

## 8) Plan de implementacion propuesto (iterativo)

### Fase 1 - Fundacional (rapida)

- Crear namespace `gm:` y ontologia base con clases/relaciones de esta propuesta.
- Persistir metadatos minimos en SQLite (sin romper APIs actuales).
- Añadir campos de clasificacion y nivel de seguridad en `knowledge/datasource/data product`.

### Fase 2 - Gobierno operativo

- Motor de validacion de reglas (SHACL/SWRL o equivalente).
- Enforcement en APIs de alta criticidad (acceso knowledge, ejecucion agent/tool, export/publicacion).
- Auditoria enriquecida con motivo de politica aplicada.

### Fase 3 - Data Products AI-ready

- CRUD y versionado de `DataProduct`.
- Publicacion desde `Knowledge` hacia catalogo transversal.
- Vinculacion nativa de `DataProduct` con `Agent` y `LLM` bajo politicas.

### Fase 4 - Optimizacion y ENS hardening

- Controles avanzados de ofuscacion dinamica.
- Reglas de soberania/regiones/proveedores.
- Indicadores de cumplimiento y reportes de evidencia para auditoria.

---

## 9) Recomendaciones concretas para empezar en GratiaMesh

1. Incorporar `DataProduct` como modelo/endpoint en paralelo a `Knowledge`.
2. Extender `Knowledge` y `Datasource` con clasificacion (`PII`, `sensibilidad`, `retencion`, `owner`).
3. Implementar regla minima obligatoria: si hay `PII`, aplicar masking antes de exponer a LLM/Agent.
4. Enlazar `Agent -> Knowledge/DataProduct` con validacion previa de politica.
5. Registrar en auditoria la razon de autorizacion o bloqueo.

Con estas cinco piezas, GratiaMesh obtiene una base semantica util de corto plazo y prepara una evolucion robusta hacia AI governance enterprise.