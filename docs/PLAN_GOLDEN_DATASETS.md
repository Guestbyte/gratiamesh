# PLAN_GOLDEN_DATASETS.md — Corpus golden Acme (extracción, dominio, PII)

> **Estado:** packs en repo + mirror SeaweedFS · **Fecha:** 2026-08-23  
> **No es:** harness `make` · manifiestos YAML de asserts · versionado `v1/` · datos reales de personas.

**Refs:** [`OWL.md`](OWL.md) §10 · [`DATA_AGENT_PLAN.md`](DATA_AGENT_PLAN.md) · [`PLAN_KNOWLEDGE_DISCOVERY.md`](PLAN_KNOWLEDGE_DISCOVERY.md) · [`PLAN_EXTRACTION_MIME_ROUTER.md`](PLAN_EXTRACTION_MIME_ROUTER.md) · `fixtures/golden/` · `scripts/generate_golden.py`

---

## 1. Objetivo

Mantener un **corpus sintético coherente (Acme Corp)** que sirva para:

1. **Extracción / MIME `auto`** — formatos text, Office, PDF, imagen, legacy.
2. **Dominio Gold** — entidades, eventos, métricas, relaciones, reglas enlazadas por ID.
3. **PII** — columnas y documentos con tipos detectables (`email`, `dni`, `telefono`, `nombre`, `direccion`, `tarjeta`, más `iban` / salud). Inventario: `domain-acme/pii-inventory.md`.
4. **Glosario de dominio** — términos descubribles + ciclo admin igual que PII. Inventario: `domain-acme/glossary-inventory.md`.
5. **RAG smoke** — FAQ ES con hechos únicos y homónimos (contrato laboral vs cloud).
6. **Acceptance Data Intelligence** — ver [`PLAN_KNOWLEDGE_DISCOVERY.md`](PLAN_KNOWLEDGE_DISCOVERY.md) (perfil Off\|Light\|Standard\|Deep → bandeja → validate → bind / snapshot).

El seed de producto (`fixtures/seed/`) **no** se sustituye: enseña la UI; el golden **evalúa** calidad y gobierno.

---

## 2. Ubicación

| Sitio | Ruta |
|-------|------|
| Local (fuente editable) | `fixtures/golden/<pack>/` |
| Object store (dev) | `s3://gratia/golden/<pack>/…` (SeaweedFS k3s-dev, bucket `gratia`) |
| Regeneración binarios | `scripts/generate_golden.py` · `scripts/generate_rag_golden.py` |

Sync manual (sin target Make):

```bash
kubectl -n gratiamesh port-forward svc/gratiamesh-dev-seaweedfs 8333:8333 &
AWS_ACCESS_KEY_ID=gratia AWS_SECRET_ACCESS_KEY=gratia_dev_secret AWS_EC2_METADATA_DISABLED=true \
  aws --endpoint-url http://127.0.0.1:8333 s3 sync fixtures/golden/ s3://gratia/golden/
```

Credenciales = defaults de `.env.example` en k3s-dev (rotar en cualquier entorno no-dev).

---

## 3. Packs

| Pack | Rol | Contenido típico |
|------|-----|------------------|
| `extraction-text` | MIME / parsers texto | md, csv, json, html |
| `extraction-office` | OOXML internal | docx, xlsx, pptx |
| `extraction-pdf` | PDF + cascada | informe texto; factura “pobre” |
| `extraction-image` | OCR / skip | png con texto |
| `extraction-legacy` | Tika / skipped | rtf, eml |
| `mime-mixed` | Smoke `auto` | 1 archivo por familia |
| `rag-faq-es` | precision@k manual | 8 docs ES enlazados al dominio |
| **`domain-acme`** | **Gold + PII + glosario** | CSV canónicos, glosario, org, eventos, inventarios PII/glosario |

### Fuera del dominio Acme

`extraction-text/gratia-faq.md` = FAQ de **plataforma** GratiaMesh. No entra en DPs de negocio (`domain-acme/NOTE-platform-vs-domain.md`).

---

## 4. Modelo de dominio (Gold)

Universo único **Acme Corp**. IDs estables:

```text
Customer (C-00N) ──rel_order_customer──► Order (1xxx / 2093)
                         │
                         └──rel_order_line_product──► Product (SKU)
Employee (E-0xx) ──governedBy──► rules_* (vacaciones, teletrabajo, seguridad, prensa)
Ventas ──evt_license_renewal_proposed──► LIC-202 (12×240 = 2.880 EUR)
Pedido 2093 ──evt_delivery_committed──► Nova Consulting (C-005), 3.659,85 EUR, 30-abr-2026
```

| kind | Ejemplos | Ficheros ancla |
|------|----------|----------------|
| entity | customer, product, order, employee | `customers.csv`, `products.csv`, `orders.csv`, `employees.csv` |
| event | order_placed, delivery_committed, license_renewal | `orders.csv`, `events.md`, eml/RTF |
| metric | `metric_gmv_paid_q1` = **15.419,32 EUR**; vacation days = 25; license ARR | `order_lines` + PDF informe; políticas |
| relationship | order→customer, line→sku | CSV FK |
| rule | vacation, telework, security, press | rag-faq + `glossary.md` |

Definiciones: `domain-acme/glossary.md`.

---

## 5. PII

### 5.1 Identificado en el corpus previo

- **nombre** / **email** de clientes y portavoz  
- **teléfono** centralita RRHH (+34 900…)  
- emails corporativos `@acme.example`

Insuficiente para probar `pii_registry` (faltaban DNI, IBAN, tarjeta, dirección, categoría especial).

### 5.2 Añadido (sintético)

| Fichero | Qué aporta |
|---------|------------|
| `employees.csv` | nombre, emails (work+personal), teléfono, **DNI**, **IBAN**, fecha nac., dirección |
| `customers.csv` (enriquecido) | teléfono, dirección, **tax_id** (DNI/CIF) |
| `payment_instruments.csv` | IBAN + **card_last4** + `handling_hint` |
| `leave-request-e031.md` | PII embebido en prosa + **salud** (categoría especial GDPR) |
| `pii-inventory.md` | mapa columna → `pii_type` / handling esperado |

Tipos alineados con plan DP: `email`, `dni`, `telefono`, `nombre`, `direccion`, `tarjeta`; extensión documentada `iban` / salud.

Handling sugerido: clientes **mask**; empleados e IBAN empleado **block**; tarjeta **mask|redact**; salud en leave-request **block** fuera de knowledge RRHH.

### 5.3 Uso previsto

- Regex / heurísticas V1 (`PiiScanJob`) sobre CSV y markdown.  
- Certificación DP con `pii_tags` + `pii_handling`.  
- No indexar `leave-request-e031.md` en un knowledge “público” de demo sin `block`.

---

## 5bis. Glosario de dominio (discovery)

**¿Se puede identificar glosario desde el golden?** Sí — ver `domain-acme/glossary-inventory.md`.

- ≥ 8 términos alta confianza (customer, product, order, employee, GMV, LIC-202, vacaciones, telework, delivery_committed, order_line).  
- Homónimo **contrato** (laboral vs cloud) → dos entradas o flag `ambiguous`.  
- Ciclo admin **igual que PII**: finding → bandeja → validar → fila `glossary` production (`PLAN_KNOWLEDGE_DISCOVERY.md`).  
- Definiciones de referencia: `glossary.md` (no son auto-certificadas).

---

## 6. Convenciones

1. Solo datos **sintéticos** (`*.example`, DNI/IBAN de prueba).  
2. Un solo universo narrativo (Acme); cifras cruzadas deben cuadrar.  
3. Binarios Office/PDF/PNG: regenerar con script; texto/CSV/JSON: editar en sitio.  
4. Mirror S3 = copia de trabajo del cluster; **git** guarda la fuente legible (CSV/MD) y scripts.  
5. Sin versionado de prefijo por ahora (`golden/` plano).

---

## 7. Cómo consumir

| Escenario | Cómo |
|-----------|------|
| Knowledge S3 sync | Prefijo `golden/domain-acme/` o `golden/mime-mixed/` · `extraction_mode=auto` |
| Upload UI / CLI | Subir pack local |
| Eval Gold / discovery | Hallazgos vs `pii-inventory.md` + `glossary-inventory.md` |
| Eval PII | Scanner sobre `employees.csv` / leave-request |
| Eval glosario | Headers/headings → términos; validate → `lookup_definition` |

---

## 8. Estimación de follow-ups

| Ítem | Complejidad / ~LOC / riesgo / superficie / verificación |
|------|--------------------------------------------------------|
| MVP Data Intelligence inbox ([PLAN_KNOWLEDGE_DISCOVERY](PLAN_KNOWLEDGE_DISCOVERY.md)) | I1–I3 ✅ · I4 promote/certify `M` / ~350 / medio / registry+DP / golden inventarios |
| Harness assert keywords / status (opcional) | `M` / ~200 / bajo / scripts o CLI / smoke ingest |
| Extender `pii_type` enum (`iban`, health) en mig | `S` / ~50 SQL+Go / medio / dataproducts / unit |
| Knowledge RRHH aislado + PAR | `L` / ~500 / alto / auth+retrieval / E2E |
| Regenerar factura pobre como imagen OCR-only | `S` / script / bajo / extraction-pdf / cascade test |

---

## 9. Checklist de integridad (manual)

- [ ] `SUM(paid order_lines)` = 15.419,32 = texto del PDF informe  
- [ ] Pedido 2093 total = 3.659,85 = RTF compromiso  
- [ ] 12 × 240 = 2.880 = email renovación LIC-202  
- [ ] Todo `customer_id` / `sku` / `person_id` referenciado existe en CSV  
- [ ] `pii-inventory.md` cubre columnas nuevas tras cada ampliación  
- [ ] `glossary-inventory.md` alineado con headers/políticas tras cada ampliación  

---

## 10. Resumen ejecutivo

El golden set es un **mini medallón Acme** en `fixtures/golden` + `s3://gratia/golden`: extracción, Gold, PII y **glosario descubrible** con inventarios para acceptance del discovery ([`PLAN_KNOWLEDGE_DISCOVERY.md`](PLAN_KNOWLEDGE_DISCOVERY.md)).
