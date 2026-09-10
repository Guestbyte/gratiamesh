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

En resumen: OWL de **plataforma** aporta el contrato de gobierno; Gold aporta las **definiciones de dominio** como objetos operables. Juntos convierten data products en algo auditable dentro de la malla. Canonical de la distinción: §10.

---

## 8) Plan de implementacion propuesto (iterativo)

### Fase 1 - Fundacional (rapida)

- Crear namespace `gm:` y ontologia **de plataforma** con clases/relaciones de esta propuesta (no el modelo de negocio del cliente).
- Persistir metadatos minimos en PostgreSQL (APIs actuales). SQLite no es el datastore.
- Añadir campos de clasificacion y nivel de seguridad en `knowledge/datasource/data product`.
- En Gold (`data_products`): `kind ∈ {entity, event, metric, relationship, rule}` + owner de negocio — ver §10.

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
4. Enlazar `Agent -> DataProduct` (`production`) con validacion previa de politica; el knowledge crudo no es el bind del agente (NN 21).
5. Registrar en auditoria la razon de autorizacion o bloqueo.
6. Tool `lookup_definition(term)` contra el glosario certificado — si no hay fila `production`, el agente no inventa la definicion (§10.4).

Con estas piezas, GratiaMesh obtiene una base semantica util de corto plazo y prepara gobierno enterprise sin montar un triple store.

---

## 10) Ontologia de plataforma vs ontologia de dominio (2026-08-18)

> **Origen:** Kanerika, *[Data Ontology for AI Agents: A Business Guide](https://medium.com/@kanerika/data-ontology-for-ai-agents-a-business-guide-14b4a71f5752)* (2026-08-06). Absorcion en planes: [`DATA_AGENT_PLAN.md`](DATA_AGENT_PLAN.md) §4.2.4 · NN 21 · C4b.
>
> **Filtro:** no se copia el stack Purview/Fabric/Databricks ni metricas de su agente “Karl”. Se absorbe la gramatica de objetos, los principios y el criterio de producto.

Hasta esta fecha, `OWL.md` modelaba **la plataforma** (`gm:Agent`, `gm:Knowledge`, `gm:Policy`). El articulo describe **la ontologia de negocio del cliente** (que es un *customer*, como se calcula *revenue*, que regla define *churn*). Son dos capas. Mezclarlas produce o un runtime OWL prematuro, o un grafo de extraccion que se vende como “definicion canonica”.

| Capa | Que define | Donde vive en GM | Estado |
|------|------------|------------------|--------|
| **Plataforma** (`gm:`) | Que es un Agent, Knowledge, DataProduct, Policy, clasificacion PII | Este documento + APIs + (futuro) `internal/ontology` | Diseno; sin runtime OWL/SPARQL |
| **Dominio del cliente** | Que es *customer* / *revenue* / *churn* en *su* negocio | Gold: `data_products` + `glossary` con `kind` (§10.2) | Diseno NN 21 / #9; no implementar hasta detonante |
| **Grafo operativo (LPG)** | Entidades extraidas de chunks, traversal para RAG | `graph_nodes` / `graph_edges` (Fases 1–4) | Implementado. **No** es diccionario canonico (gap C4) |

**Criterio de producto (pregunta que un piloto debe poder responder):**

> Si un agente responde manana sobre *churn* / *revenue* / *cliente activo*, **de que definicion tira?**

Hoy: del chunk que mejor rankee. Correcto: de un Data Product `production` con owner, formula (si es metrica) y fila de glosario consultable. Un humano duda si el numero huele mal; el agente no — por eso la definicion tiene que ser **dato**, no codigo embebido en un prompt o un dashboard.

### 10.1 Semantic layer vs ontologia (vocabulario)

Kanerika distingue:

- **Semantic layer:** como se *calcula* una metrica (`net_revenue = sales − returns − discounts`). Equivale a `data_products.semantics` / `formula` + grain.
- **Ontologia:** que *es* el concepto, como se relaciona, que reglas aplican. Equivale a `kind` + relaciones Silver/grafo + `rules` versionadas + `gm:Policy`.

En GM “capa semantica” (NN 21) cubria ambas. A partir de aqui:

- NN 21 / Gold = **catalogo de objetos de dominio** (ontologia ligera + formulas).
- `OWL.md` plataforma = **contrato de gobierno** (PII, roles, linaje, ENS).
- Un metric layer solo (dbt/LookML) no basta para agentes: acierta el numero si ya saben interpretar la pregunta; no les dice por que se movio ni con que entidad conecta.

GM **no** es el lakehouse del cliente. Es el sitio donde el agente **no puede** responder un termino de negocio sin un objeto certificado.

### 10.2 Gramatica de cinco tipos (Gold)

Todo objeto en el golden layer declara `kind`. Lo que no encaje **no entra** en Gold (evita que Gold se pudra en otro warehouse de metadata).

| `kind` | Representa | Ejemplo de dominio | En GM |
|--------|------------|--------------------|--------|
| `entity` | Cosa que existe; **una identidad estable** | customer, product, supplier | Silver `entities.canonical_name` → DP Gold; Fase 5 ER del grafo es el prerrequisito |
| `event` | Algo que ocurrio; **inmutable**, dos timestamps (ocurrio / se registro) | order_placed, shipment_dispatched | Opt-in. Correccion = evento nuevo, no UPDATE. No modelar “porque el patron existe” — solo UC que lo necesite (fulfillment, obligaciones) |
| `metric` | Propiedad medida con formula y **grain sagrado** | net_revenue, on-time delivery | `formula` + `grain` (“una fila por…”) + `anchors` (entidades/eventos de los que parte). Mezclar grains en un join es error de diseno |
| `relationship` | Arista tipada de primer nivel | order → customer | `entity_relations` / `graph_edges`. Un FK invisible al agente no cuenta |
| `rule` | Politica de negocio versionada, owned, ejecutable | definicion de churn, umbral fraude | Fila en Gold + (futuro) predicado; no logica enterrada en un pipeline. Plataforma: `gm:Policy` / guardrails YAML |

Prefijos de catalogo (documentacion / `name` slug, no tablas separadas): `entity_*`, `evt_*`, `metric_*`, `rel_*`, `rules_*`.

### 10.3 Principios absorbidos (operativos)

1. **Meaning is data, not code.** Definicion que solo vive en prompt, LookML o script no es consultable ni auditable. Vive en `glossary` + `data_products`.
2. **Una identidad estable.** Alias/natural keys al lado del canonical key; no reemplazarlo. Puente: Fase 5 entity resolution + `entities.synonyms`.
3. **Grain declarado.** Metricas sin grain no se certifican.
4. **Metricas ancladas.** Sin `anchors` → no `production`.
5. **Relaciones first-class.** El agente recorre `rel_*` / grafo, no adivina joins.
6. **Rules are data.** Churn/fraude = fila versionada con owner, no un `if` en un job.
7. **Una definicion, un owner.** `UNIQUE (tenant_id, term)` en glosario ya lo fuerza. El owner es una **funcion de negocio** (Finance, Sales), no “IT” ni `created_by` solo. Acuerdo Sales vs Finance = **servicio** ([`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §4.2), no feature-gate.
8. **Catalogo introspectable.** Governance tool, NLQ y agente consultan el mismo catalogo (`draft` / `in_review` / `production` / `deprecated`). `certified` es **propiedad** (fila en `data_product_certifications` + historial de reconciliacion), no un claim en un slide.
9. **Clasificacion hereda por objeto.** PII/restricted en la entidad se propaga a metricas y agentes downstream (PAR / PII tags del DP).
10. **Estrecho y usado > amplio y abandonado.** No modelar el dominio entero del cliente en el OSS. GM aporta el contrato; el cliente (o el SOW) llena las diez definiciones que de verdad opera.

### 10.4 Tool de glosario (enforcement minimo)

Sin motor SHACL. El primer corte de “ontologia para agentes”:

- Tool `lookup_definition(term)` / `list_certified_objects(kind?, domain?)` contra `glossary` + DPs `production`.
- Si no hay fila certificada: el agente **declara el hueco** (no elige el primer chunk).
- Retrieval del agente acotado a DPs `production` (`agent.data_product_ids`), no a `knowledge_ids` crudos.
- Opcional posterior: `data_product_reconciliations` (pass/fail vs fuente de verdad externa) — convierte “certified” en dato queryable. Complejidad `M`; detonante: el cliente pide cuadrar metrica vs dashboard X.

Esto es tambien token rationing: no re-derivar semantica en cada query.

### 10.5 Que no se absorbe

- Runtime RDF/SPARQL/OWL (opcion D C4: rompe PostgreSQL unico). Default C4b: **A — LPG + IRIs `gm:` opcionales**.
- Ontologia de dominio generica (`Customer`, `Order`) dentro del binario OSS.
- Confundir GraphRAG / extraccion de triples con definicion canonica con owner.
- Medallion bronze/silver/gold como lakehouse interno de GM: bronze = knowledge actual; silver/gold = metadatos sobre ese knowledge, no un segundo datastore.

### 10.6 Complejidad del absorbido (cuando #9 se active)

`Gramatica `kind` + owner + grain/formula/anchors + tool lookup` — `M` / ~250 LOC backend + ~150 UI / medio (regresion bind agente) / `dataproducts` + `glossary` + tools / tests: termino sin fila `production` → no se afirma; metrica sin grain → no certifica.

El trabajo grande sigue siendo el workflow L2 de certificacion ya disenado (NN 21). La gramatica evita que Gold sea un JSON libre.

---

## 10.7 Capa CDM (datos de intercambio) distinta de ontologia y grafo (2026-08-24)

> **Origen:** Thilo Hermann, *Stop Mixing CDM, Ontology, and Knowledge Graphs* (2026-07). Refuerza la distincion ya absorbida en §10: SON tres capas, NO una.
> **Filtro:** no se absorbe runtime OWL/SPARQL ni taxonomia generica; solo se nombra y gobierna una capa que hoy esta **implicita** en GM.

Posicion tres capas (y donde vive cada una en GM):

| Capa | Pregunta | En GM | Origen |
|------|----------|-------|--------|
| **CDM** | Como **formato** el dato para intercambiar/exponer | Parquet manifest por DP + contrato REST `/api/v1` + entrega SOW | Hoy implicito -> §10.7 |
| **Ontologia** | Que **significa**, reglas y relaciones | Plataforma `gm:` + dominio `glossary`/`data_products` (`kind` + grain + owner) | §10.1–10.4 |
| **Knowledge graph (LPG)** | Cual es el **estado real** | `knowledge_graph_nodes`/`edges`, extraido | `GRAPH_MEMORY_PLAN.md` Fase 4–5 |

El articulo condena el anti-patron verbal "construyamos un knowledge graph" para resolver integracion (structure/meaning/data colapsados en uno). En GM, la decision ya estaba tomada (C4b: LPG + IRIs `gm:`, sin SPARQL); lo que faltaba era **nombrar la capa de intercambio como CDM propio** y apuntar a sus riesgos.

### 10.7.1 Que es el CDM en GM

CDM = **contrato de formato de intercambio**, no significado, no estado, no inferencia. Su unico trabajo: N sistemas (agentes, tools, SOW, clientes externos) → N mappings a un formato compartido, en vez de N×(N-1) traducciones punto a punto (patron Canonical Data Model, Hohpe & Woolf 2003).

En estado de productos Gold tras `PublishCatalogSnapshotJob` (`PLAN_KNOWLEDGE_DISCOVERY.md` §11.6):

```text
gold/{dp_name}/v{semver}.parquet   <- CDM por DP (formato de intercambio)
gold/{dp_name}/manifest.json        <- schema/version/grain/owner
bronze|silver/...                  <- no CDM (metadatos internos, no contrato expuesto)
```

### 10.7.2 Reglas (CDM de GM)

1. **CDM != ontologia; mergearlos es el error del articulo.** El manifest declara `grain`/`formula` de un DP (formato), no la definicion del termino (es de `glossary` + `data_products`). No poner semantica entera en el manifest.
2. **CDM != knowledge graph.** El grafo extrae estado (`rel_*`, alias); no es el diccionario de intercambio. Ese gap (C4) ya esta marcado en §10.5.
3. **Versionado por DP** (`v{semver}`) + diff entre runs silver = CDM versionable y auditable; conecta con `data_product_reconciliations` (§10.4) para cuadrar la metrica.
4. **Export/Import = capa CDM.** Al publicar un DP (`production` + snapshot), el zip de oro + glosario JSON es el CDM que el cliente consume. No es la ontologia; es su proyeccion serializada.
5. **Parquet gold sin columnas `block`** (PII). La PII de `block` queda en silver/offline; no entra al contrato de oro. Reflejarlo en `manifest.json`.

### 10.7.3 Complejidad del absorbido

`Nombrar capa CDM + versionado + manifest.json` — `S`-`M` / ~200 LOC backend + UI minima / medio (revisar import/export, no tocar retrieval) / `dataproducts` + `source_config` + UI bind agente / verificación: exportar DP → consumir sin glosario; PII `block` no entra en gold.

Es un hallazgo de **gobierno**, no de arquitectura nueva. No rompe la decision C4b; la refuerza (el CDM vive en PG + Parquet, no en un triple store).