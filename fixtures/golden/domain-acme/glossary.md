# Glosario de dominio Acme (candidatos Gold)

Definiciones canónicas sintéticas. Sirven como filas `glossary` + anclas de `data_products`.

## entity_customer
Cliente canónico de Acme. Identidad estable `customer_id` (C-00N). Alias = nombre comercial. Segmento ∈ {smb, midmarket, enterprise}.

## entity_product
Producto o plan comercial con `sku` estable. Categorías: hardware, licencia, servicios, saas. Precio de lista en EUR.

## entity_order
Pedido comercial con `order_id` entero. Estados: pending | paid | cancelled | refunded | committed.

## evt_order_placed
Evento inmutable: se registra al crear el pedido (`order_date`). Correcciones = nuevo evento / nuevo estado, no reescritura silenciosa del hecho.

## evt_delivery_committed
Compromiso de entrega con fecha límite. Ejemplo: pedido **2093** a Nova Consulting (C-005), entrega antes del **30 de abril de 2026**, total **3.659,85 EUR**.

## evt_license_renewal_proposed
Propuesta de renovación anual de Licencia Pro (LIC-202). Importe anual = 12 × 240 EUR = **2.880 EUR** (alineado con email ventas→gerencia).

## metric_gmv_paid_q1
**GMV pagado T1 2026** = suma de `line_amount_eur` de líneas cuyos pedidos tienen `status=paid` en T1.
Grain: una fila por trimestre · anclas: entity_order, entity_customer.
Fórmula: `SUM(order_lines.line_amount_eur) WHERE orders.status='paid' AND order_date IN Q1`.

## metric_license_arr
ARR de Licencia Pro = `list_price_eur(LIC-202) * 12` por unidad contratada, o importe de renovación acordado (2.880 EUR / unidad-año en la propuesta 2026).

## metric_vacation_days_entitlement
Días naturales de vacaciones por empleado y año completo = **25**. Grain: una fila por empleado·año.

## rel_order_customer
Pedido → Cliente (`orders.customer_id` → `customers.customer_id`).

## rel_order_line_product
Línea de pedido → Producto (`order_lines.sku` → `products.sku`).

## rel_customer_buys_category
Cliente compra categorías agregadas (hardware | licencias | servicios) vía líneas.

## rules_vacation
25 días/año; mínimo 5 días por tramo; máx. 10 días acumulables; antelación 15 días; cupo verano 30%.

## rules_telework
Máximo 3 días/semana; aprobación del responsable; soporte no teletrabaja los lunes.

## rules_security_credentials
Rotación de credenciales cada 90 días; MFA en producción; cifrado de disco obligatorio.

## rules_press_financials
Cifras financieras públicas requieren autorización del CFO; portavoz = Ana Costa (E-010).

## PII — clasificación de dominio
- Clientes (`entity_customer`): email, teléfono, dirección, tax_id → handling típico **mask**.
- Empleados (`entity_employee`): DNI, IBAN, email personal, fecha nacimiento → **block** en knowledge no-RRHH.
- Instrumentos de pago: IBAN / `card_last4` → **mask|redact**; empleados **block**.
- Documentos no estructurados con salud (`leave-request-e031.md`) → categoría especial → **block** fuera de cola RRHH.
- Inventario detallado PII: `pii-inventory.md`.
- Inventario términos discovery: `glossary-inventory.md` (acceptance bandeja glosario).
