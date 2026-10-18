# Inventario PII esperado — dominio Acme (sintético)

Fuente de verdad para tests de `PiiScanJob` / `pii_registry` (tipos alineados con
`DATA_AGENT_PLAN`: email, dni, telefono, nombre, direccion, tarjeta).  
**Ningún dato es de personas reales.** Dominios `@*.example`, DNIs/IBANs de prueba.

## Ya existía (antes de este pack)

| Ubicación | Campo / patrón | pii_type | Notas |
|-----------|----------------|----------|-------|
| `customers.csv` name/email | nombre, email | `nombre`, `email` | clientes |
| pedidos / informe / email | nombres C-00N | `nombre` | |
| `politica-vacaciones.md` | rrhh@…, +34 900… | `email`, `telefono` | centralita (no personal) |
| org / prensa | Ana Costa | `nombre` | empleado |
| emails ventas/gerencia | @acme.example | `email` | corporativo |

## Añadido en domain-acme (PII explícito)

### `employees.csv` → candidato DP `entity_employee` · handling default **mask/block**

| column_name | pii_type | ejemplo |
|-------------|----------|---------|
| full_name | nombre | Ana Costa |
| work_email, personal_email | email | ana.costa@acme.example |
| phone | telefono | +34 600 010 010 |
| dni | dni | 20123456A |
| iban | (extender registry: `iban`) | ES91… |
| birth_date | (extender: `fecha_nacimiento`) | 1985-04-12 |
| address_line, city, postal_code | direccion | Calle de Alcalá 200 |

### `customers.csv` (enriquecido)

| column_name | pii_type |
|-------------|----------|
| name | nombre |
| email | email |
| phone | telefono |
| address_line + city + postal_code | direccion |
| tax_id | dni (persona) / CIF (B12345678 org) |

### `payment_instruments.csv`

| column_name | pii_type | handling_hint |
|-------------|----------|---------------|
| iban | iban | mask / block empleado |
| card_last4 (+ brand) | tarjeta | mask / redact |
| billing_email | email | mask |

### `leave-request-e031.md` (documento no estructurado)

| patrón | pii_type | handling sugerido |
|--------|----------|-------------------|
| nombre + DNI + tel + domicilio + IBAN | nombre, dni, telefono, direccion, iban | redact en RAG público |
| mención “intervención quirúrgica” | **categoría especial** (salud) | **block** fuera de knowledge RRHH |

## Mapa sugerido `pii_registry` (columnar)

```text
entity_customer.email          → email    / mask
entity_customer.phone          → telefono / mask
entity_customer.tax_id         → dni      / mask
entity_customer.address_*      → direccion / mask
entity_employee.dni            → dni      / block
entity_employee.iban           → iban     / block
entity_employee.personal_email → email    / block
payment_instruments.card_last4 → tarjeta  / redact
payment_instruments.iban       → iban     / mask|block
```

## Fuera de alcance PII

- SKUs, order_id, importes, métricas GMV  
- `gratia-faq.md` (dominio plataforma)  
- Políticas genéricas sin personas (`teletrabajo.md` sin filas de empleado)
