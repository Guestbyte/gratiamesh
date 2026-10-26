# Plan: Credential egress proxy (patrón Agent Vault)

> **Estado:** ⬜ pendiente · **Prioridad:** **media**  
> **Inspiración:** COSMOS `specs/runtime-contract/runtime-credentials-v1alpha1.md` (Infisical Agent Vault MITM)  
> **Informe:** [`INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md`](INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md) · **Backlog:** [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) § *Sokai/COSMOS inspiration*

**Refs:** [`PLAN_HERMES_WORKER.md`](PLAN_HERMES_WORKER.md) · [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md) · [`PLAN_ENCRYPTION_AT_REST.md`](PLAN_ENCRYPTION_AT_REST.md) · [`SANDBOX_ADMIN.md`](SANDBOX_ADMIN.md)

---

## 1. Objetivo

Implementar el **patrón** “el agente/sandbox nunca tiene el secreto en disco”: tráfico HTTP(S) de tools pasa por un **proxy de egress** que inyecta credenciales desde una bóveda; el LLM (Bifrost) queda en bypass. Vendor-agnostic en diseño (adapter Infisical / Vault / GM-native store).

| | |
|---|---|
| Complejidad | `L`–`XL` |
| ~LOC | ~800+ |
| Riesgo | alto (MITM, CA trust, SSRF) |
| Superficie | sidecar o cluster service, admin credentials UI, sandbox/Hermes env |
| Verificación | integration: call API sin secret in pod env · revoke token cuts access |

**Nota TODO existente:** “Data Vault for compliance” en investigación — este plan es **egress consumption**, no data lake vault.

---

## 2. Problema que resuelve

```text
Hoy:  API key en env del sandbox / Hermes home → logs, dumps, exfil risk
Meta: sandbox tiene HTTPS_PROXY → vault injects Authorization → target API
      LLM calls → direct Bifrost (NO_PROXY)
```

| Stakeholder | Necesidad |
|-------------|-----------|
| CISO | Revocación inmediata; auditoría de consumo |
| Sector público | No secretos en código publicado por admin |
| Integrador | Mismo patrón en MCP, HTTP tools y Hermes worker |

---

## 3. Experiencia funcional (UX)

### 3.1 Admin — Manage → Credentials (bóveda)

**Lista de cuentas** (no raw secrets en list view)

| Campo | UX |
|-------|-----|
| Provider | `stripe`, `google`, `custom_api`, … |
| Account id | `prod`, `murcia-events`, … |
| Used by | sandboxes / agents / Hermes jobs |
| Last used | timestamp desde audit proxy |
| Actions | Rotate · Revoke · View audit (never “copy secret” post-create) |

**Depositar credencial (wizard)**

1. Elegir provider template (headers a inyectar).
2. Pegar secret **una vez** — mensaje: *“No podrás ver este valor de nuevo; solo rotar.”*
3. Asignar a **consumers**: sandbox X, agent Y, Hermes worker Z.
4. Confirmación: *“El pod recibirá solo un token de agente de bóveda, no la API key.”*

### 3.2 Admin — Sandbox / Agent

- Sección **Outbound credentials**: multi-select cuentas permitidas.
- **Egress mode:** `direct` (sin vault, legacy dev) · `vault_proxy` (prod default cuando vault enabled).
- Warning si `direct` + production host: banner ámbar CISO-friendly.

### 3.3 Operador — debug

- Logs de tool HTTP muestran `credential_account: stripe__prod` **sin** valor.
- Error: *“Credential revoked or vault unreachable”* — accionable.

### 3.4 Ciudadano / sector público

- Transparente: no gestiona credenciales.
- Operador del ayuntamiento rota keys sin redeploy de código MCP.

---

## 4. Arquitectura (V1 spike → prod)

```text
┌─────────────┐     HTTPS_PROXY      ┌──────────────┐     ┌────────────┐
│ sandbox /   │ ───────────────────▶ │ egress vault │ ──▶ │ external   │
│ Hermes job  │   (agent token only) │   proxy      │     │ API        │
└─────────────┘                      └──────────────┘     └────────────┘
       │
       └── NO_PROXY → Bifrost (LLM)
```

**Fases**

| Fase | Entregable |
|------|------------|
| V0 | Design ADR + threat model (MITM CA en cluster) |
| V1 | Spike: sidecar + 1 provider template + sandbox HTTP tool |
| V2 | Admin UI deposit + consumer binding |
| V3 | Hermes worker + MCP runner |
| V4 | Audit stream + revoke |
| V5 | Optional external adapter (Infisical) |

---

## 5. Avatares / UC

| Avatar | KPI |
|--------|-----|
| CISO | % tool egress vía vault en prod |
| Sector público (E) | Rotación sin tocar código ciudadano |
| Platform IA | Menos secretos en Helm/env |
| FinOps | Neutro (coste sidecar) |

---

## 6. Riesgos / mitigaciones

| Riesgo | Mitigación |
|--------|------------|
| SSRF vía proxy | Host allowlist ([`SANDBOX_PLAN`](SANDBOX_PLAN.md) egress) |
| CA compromise | Rotación CA; doc ops |
| LLM accidentalmente por proxy | NO_PROXY estricto + test |

---

## 7. Verificación

- [ ] Pod env grep: no API key plaintext
- [ ] Revoke → next call 403
- [ ] Bifrost chat still works with vault profile enabled
