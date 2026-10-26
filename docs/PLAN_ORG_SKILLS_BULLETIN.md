# Plan: Org skills / software bulletin + apply idempotente

> **Estado:** ⬜ pendiente · **Prioridad:** **media**  
> **Inspiración:** COSMOS `specs/runtime-contract/runtime-skills-v1alpha1.md` — modelo “tablón de anuncios, no llave maestra”  
> **Informe:** [`INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md`](INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md) · **Backlog:** [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) § *Sokai/COSMOS inspiration*

**Refs:** [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md) · [`PLAN_HERMES_WORKER.md`](PLAN_HERMES_WORKER.md) · [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) · [`PLAN_RUNTIME_CONFORMANCE.md`](PLAN_RUNTIME_CONFORMANCE.md)

---

## 1. Objetivo

Permitir que **admin publica estado deseado** (skills org, paquetes software/sandbox snapshots, presets de tools) en un **bulletin versionado**; cada runtime (agente, sandbox, Hermes Job) **reconcilia localmente** de forma **idempotente**, sin push remoto al pod ni overwrite ciego de customizaciones del operador.

| | |
|---|---|
| Complejidad | `L` |
| ~LOC | ~600–1k |
| Riesgo | medio |
| Superficie | `migrations/`, admin API, `internal/platform/bulletin/`, UI v2 Manage |
| Verificación | apply 2× = mismo hash · user override preserved · conformance |

---

## 2. Problema que resuelve

| Sin esto | Con esto |
|----------|----------|
| Seed manual + CRUD disperso | Catálogo org único, git-friendly |
| Integrador copia JSON a mano en N clientes | Export/import bulletin |
| Skills mezcladas org/user sin trazabilidad | Carpetas `org/` vs `local/` |
| No saber qué versión corre en prod | Pin + checksum en bulletin |

---

## 3. Experiencia funcional (UX)

### 3.1 Admin — Manage → Org catalog (bulletin)

**Vista principal:** tabla de ítems publicados

| Columna | UX |
|---------|-----|
| Kind | `skill` · `sandbox_snapshot` · `tool_preset` · `agent_preset` |
| Name | slug + título legible |
| Version / pin | semver o sha256 |
| Roles | quién lo ve (futuro #6; V1: global org) |
| Status | `published` · `draft` |
| Applied | última reconcile OK / drift detectado |

**Acciones**

1. **Publicar skill** — upload `SKILL.md` o carpeta; preview markdown; *“Se aplicará en el próximo apply del runtime; no reinicia pods.”*
2. **Publicar sandbox snapshot** — enlace desde flujo publish existente; bulletin registra referencia.
3. **Apply now** — botón en agente/sandbox: *“Reconciliar con bulletin”* → toast *“3 skills org aplicadas; 0 conflictos.”*
4. **Drift indicator** — badge amarillo si operador editó local y difiere del bulletin (no auto-overwrite).

### 3.2 Operador — agente / sandbox

- Pestaña **Org packages**: lista read-only de lo que la org impone + lo que el operador añadió localmente.
- Toggle **Disable org skill X** (Hermes-style `skills.disabled`) — auditado; no borra del bulletin.

### 3.3 Integrador

- **Export bulletin** → tarball/JSON para otro cluster.
- **Import** con diff preview antes de publicar.

### 3.4 Sector público (avatar E)

- Catálogo de tools/skills **aprobado por la organización** visible en documentación de transparencia interna.
- Ciudadano no ve bulletin; operador ve qué tools están en el asistente público.

---

## 4. Modelo (V1)

```text
gratia.org_bulletin_items (kind, name, version, payload_ref, checksum, published_at)
gratia.org_bulletin_apply_log (target_type, target_id, applied_at, drift_report JSON)

Runtime reconcile:
  POST /api/v1/admin/bulletin/apply { target: agent|sandbox|job, id }
  → merge org/ into target home/config
  → never delete user-local without explicit flag
```

Inspiración COSMOS: `POST /cosmos/skills/apply` sin restart.

---

## 5. Fases

| Fase | Entregable |
|------|------------|
| OB1 | Tabla bulletin + CRUD admin API |
| OB2 | Skill kind: store in S3/DB + apply to Hermes worker path |
| OB3 | Sandbox snapshot reference kind |
| OB4 | UI v2 Manage catalog + apply + drift badge |
| OB5 | Export/import + conformance idempotency test |

---

## 6. Avatares / UC

| Avatar | Beneficio |
|--------|-----------|
| Integrador | Repetir pack en N despliegues |
| CISO | Inventario centralizado |
| Platform IA | Desired state explícito |
| Sector público (E) | Catálogo aprobado auditable |

---

## 7. Verificación

- [ ] Double apply → same checksum, no duplicate files
- [ ] User local skill survives org apply
- [ ] Disable org skill respected at runtime
