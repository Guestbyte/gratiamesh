# Expected glossary inventory — Acme domain (discovery)

Terms a discovery job **must be able to propose** after ingesting
`golden/domain-acme` (+ aligned policy packs / CSV / email / PDF).

Admin cycle (= PII): finding `glossary_term` → edit definition/owner/synonyms →
`suggested|in_review|validated|rejected` → on validate → `glossary` row (`production`).

All text is synthetic. See also `glossary.md` (canonical reference definitions).

## High confidence (heuristic / headers / headings)

| term (suggested slug) | Evidence | Expected stub definition | Related DP kind | Suggested owner_function |
|----------------------|-----------|--------------------------|---------------------|-------------------------|
| customer | `customers.csv` header `customer_id`, name | Canonical customer with id C-00N | entity_customer | Sales |
| product | `products.csv` `sku` | Product/plan with stable SKU | entity_product | Sales |
| order | `orders.csv` `order_id` | Commercial order | entity_order | Sales |
| employee | `employees.csv` `person_id` | Acme employee E-0xx | entity_employee | HR |
| gmv_paid_q1 | PDF report + paid lines | Q1 paid GMV = 15,419.32 EUR | metric_gmv_paid_q1 | Finance |
| license_pro / LIC-202 | catalog, email 12×240=2880 | Pro License annual 240 EUR | entity + metric_license_arr | Sales |
| vacation_days | policy / rag-faq | 25 calendar days / year | metric + rules_vacation | HR |
| telework | telework rag-faq | Max 3 days/week | rules_telework | HR |
| delivery_committed | events.md, RTF 2093 | Delivery commitment with date | evt_delivery_committed | Sales |
| order_line | `order_lines.csv` | Order line → sku | rel_order_line_product | Sales |

## Medium confidence (requires review — homonyms / ambiguity)

| term | Evidence | Note for admin |
|------|-----------|-----------------|
| contrato | `contrato-laboral.md` vs `contrato-cloud.md` | **Two** glossary entries with different `context`; do not merge |
| licencia | LIC-202 vs PLAN-PRO SaaS | Distinguish on-prem annual vs 24 EUR monthly plan |
| Ana | Ana Torres (customer) vs Ana Costa (employee) | Not a glossary term; ER / entity |

## Low confidence / do not auto-validate

| Candidate | Why |
|-----------|---------|
| EUR, Q1, T1, Acme | Too generic without business definition |
| Hardware / Services (category) | Useful as taxonomy tag; glossary only if admin supplies definition |
| SLA 99.9% | Appears in cloud contract; metric/rule only after review |

## Glossary discovery acceptance (MVP)

After ingesting the domain-acme pack (minimum CSV + `glossary.md` or policies):

1. ≥ 8 findings `glossary_term` in `suggested` status from the “high confidence” table.  
2. Homonym “contrato” produces **≥ 2** findings or one with `ambiguous` flag.  
3. No finding moves to `validated` without admin action.  
4. After validating `gmv_paid_q1`, `lookup_definition("GMV")` / canonical term returns definition + owner Finance.  
5. Unvalidated term → agent states gap (does not invent from chunk).