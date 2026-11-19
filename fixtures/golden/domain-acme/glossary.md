# Acme domain glossary (Gold candidates)

Synthetic canonical definitions. Used as `glossary` rows + `data_products` anchors.

## entity_customer
Canonical Acme customer. Stable identity `customer_id` (C-00N). Alias = trade name. Segment ∈ {smb, midmarket, enterprise}.

## entity_product
Commercial product or plan with stable `sku`. Categories: hardware, license, services, saas. List price in EUR.

## entity_order
Commercial order with integer `order_id`. States: pending | paid | cancelled | refunded | committed.

## evt_order_placed
Immutable event: recorded when the order is created (`order_date`). Corrections = new event / new state, not silent rewrite of the fact.

## evt_delivery_committed
Delivery commitment with deadline. Example: order **2093** for Nova Consulting (C-005), delivery before **30 April 2026**, total **3,659.85 EUR**.

## evt_license_renewal_proposed
Annual Pro License (LIC-202) renewal proposal. Annual amount = 12 × 240 EUR = **2,880 EUR** (aligned with sales→management email).

## metric_gmv_paid_q1
**Q1 2026 paid GMV** = sum of `line_amount_eur` for lines whose orders have `status=paid` in Q1.
Grain: one row per quarter · anchors: entity_order, entity_customer.
Formula: `SUM(order_lines.line_amount_eur) WHERE orders.status='paid' AND order_date IN Q1`.

## metric_license_arr
Pro License ARR = `list_price_eur(LIC-202) * 12` per contracted unit, or agreed renewal amount (2,880 EUR / unit-year in 2026 proposal).

## metric_vacation_days_entitlement
Calendar vacation days per employee per full year = **25**. Grain: one row per employee·year.

## rel_order_customer
Order → Customer (`orders.customer_id` → `customers.customer_id`).

## rel_order_line_product
Order line → Product (`order_lines.sku` → `products.sku`).

## rel_customer_buys_category
Customer buys aggregated categories (hardware | licenses | services) via lines.

## rules_vacation
25 days/year; minimum 5 days per block; max 10 days carryover; 15 days notice; summer quota 30%.

## rules_telework
Maximum 3 days/week; manager approval; support does not telework on Mondays.

## rules_security_credentials
Credential rotation every 90 days; MFA in production; disk encryption mandatory.

## rules_press_financials
Public financial figures require CFO authorization; spokesperson = Ana Costa (E-010).

## PII — domain classification
- Customers (`entity_customer`): email, phone, address, tax_id → typical handling **mask**.
- Employees (`entity_employee`): national ID, IBAN, personal email, birth date → **block** in non-HR knowledge.
- Payment instruments: IBAN / `card_last4` → **mask|redact**; employees **block**.
- Unstructured health documents (`leave-request-e031.md`) → special category → **block** outside HR queue.
- Detailed PII inventory: `pii-inventory.md`.
- Discovery term inventory: `glossary-inventory.md` (glossary queue acceptance).