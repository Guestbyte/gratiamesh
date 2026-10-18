# Inventario de glosario esperado — dominio Acme (discovery)

Términos que un job de discovery **debe poder proponer** tras ingerir
`golden/domain-acme` (+ packs de políticas / CSV / email / PDF alineados).

Ciclo admin (= PII): finding `glossary_term` → editar definición/owner/synonyms →
`suggested|in_review|validated|rejected` → al validar → fila `glossary` (`production`).

Todos los textos son sintéticos. Ver también `glossary.md` (definiciones canónicas de referencia).

## Alta confianza (heurística / headers / headings)

| term (slug sugerido) | Evidencia | Definición stub esperada | kind DP relacionado | owner_function sugerido |
|----------------------|-----------|--------------------------|---------------------|-------------------------|
| customer | `customers.csv` header `customer_id`, name | Cliente canónico con id C-00N | entity_customer | Sales |
| product | `products.csv` `sku` | Producto/plan con SKU estable | entity_product | Sales |
| order | `orders.csv` `order_id` | Pedido comercial | entity_order | Sales |
| employee | `employees.csv` `person_id` | Empleado Acme E-0xx | entity_employee | HR |
| gmv_paid_q1 | PDF informe + líneas paid | GMV pagado T1 = 15.419,32 EUR | metric_gmv_paid_q1 | Finance |
| license_pro / LIC-202 | catálogo, email 12×240=2880 | Licencia Pro anual 240 EUR | entity + metric_license_arr | Sales |
| vacation_days | política / rag-faq | 25 días naturales / año | metric + rules_vacation | HR |
| telework | rag-faq teletrabajo | Máx. 3 días/semana | rules_telework | HR |
| delivery_committed | events.md, RTF 2093 | Compromiso entrega con fecha | evt_delivery_committed | Sales |
| order_line | `order_lines.csv` | Línea pedido → sku | rel_order_line_product | Sales |

## Media confianza (requieren review — homónimos / ambigüedad)

| term | Evidencia | Nota para admin |
|------|-----------|-----------------|
| contrato | `contrato-laboral.md` vs `contrato-cloud.md` | **Dos** entradas de glosario con `context` distinto; no fusionar |
| licencia | LIC-202 vs PLAN-PRO SaaS | Distinguir on-prem anual vs plan mensual 24 EUR |
| Ana | Ana Torres (cliente) vs Ana Costa (empleada) | No es término de glosario; es ER / entidad |

## Baja confianza / no auto-validar

| Candidato | Por qué |
|-----------|---------|
| EUR, Q1, T1, Acme | Demasiado genéricos sin definición de negocio |
| Hardware / Servicios (categoría) | Útiles como taxonomy tag; glosario solo si admin aporta definición |
| SLA 99,9% | Aparece en contrato cloud; métrica/regla solo tras review |

## Acceptance discovery glosario (MVP)

Tras ingest del pack domain-acme (mínimo CSV + `glossary.md` o políticas):

1. ≥ 8 findings `glossary_term` en status `suggested` de la tabla “alta confianza”.  
2. Homónimo “contrato” genera **≥ 2** findings o uno con flag `ambiguous`.  
3. Ningún finding pasa a `validated` sin acción admin.  
4. Tras validar `gmv_paid_q1`, `lookup_definition("GMV")` / término canónico devuelve definición + owner Finance.  
5. Término no validado → agente declara hueco (no inventa desde chunk).
