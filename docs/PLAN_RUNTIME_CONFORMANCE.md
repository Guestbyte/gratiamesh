# Plan: Runtime specs + conformance gates

> **Estado:** ⬜ pendiente · **Prioridad:** **media**  
> **Inspiración:** COSMOS `specs/` + `tests/conformance/` (contrato antes de código)  
> **Informe:** [`INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md`](INFORME_SOKAI_COSMOS_VS_GRATIAMESH.md) · **Backlog:** [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) § *Sokai/COSMOS inspiration*

**Refs:** [`PLAN_BROWSER_TOOLS.md`](PLAN_BROWSER_TOOLS.md) · [`PLAN_HERMES_WORKER.md`](PLAN_HERMES_WORKER.md) · [`PLAN_ORG_SKILLS_BULLETIN.md`](PLAN_ORG_SKILLS_BULLETIN.md) · [`PLAN_CREDENTIAL_EGRESS_VAULT.md`](PLAN_CREDENTIAL_EGRESS_VAULT.md)

---

## 1. Objetivo

Establecer **contratos versionados** (`docs/specs/runtime/`) y **tests de conformance** en CI para capacidades de runtime inspiradas en Sokai/COSMOS — de modo que cambios en browser tools, Hermes Job, bulletin apply o vault no rompan comportamiento en silencio.

| | |
|---|---|
| Complejidad | `M` |
| ~LOC | ~200–400 (docs + bash/go tests) |
| Riesgo | bajo |
| Superficie | `docs/specs/runtime/`, `gratia-backend/tests/conformance/`, CI Makefile |
| Verificación | `make conformance` verde en PR que toque runtime |

---

## 2. Problema que resuelve

| Sin esto | Con esto |
|----------|----------|
| Planes largos desincronizados del código | Spec = fuente de verdad |
| Regresiones en idempotency / policy | CI falla antes de merge |
| Sector público / integrador piden evidencia | Artefactos auditables |

---

## 3. Experiencia funcional (UX)

### 3.1 Desarrollador / Platform IA

- `make conformance` local antes de PR — output legible por suite:
  ```text
  ✓ browser_tools_schema_v1
  ✓ bulletin_apply_idempotent
  ✓ vault_proxy_no_secret_in_env
  ✗ hermes_job_logs_linked  (fix: …)
  ```
- Docs en `docs/specs/runtime/README.md` con índice de contratos.

### 3.2 Integrador / CISO (evidencia)

- Informe ARS / dossier ENS puede adjuntar: *“Conformance suite v1 passed on commit X.”*
- No es UI de producto en V1; es **artefacto de release**.

### 3.3 CI

- Target `make test-conformance` en pipeline (junto a `go test`).
- Fallo bloquea merge si toca paths listados en `conformance/manifest.txt`.

---

## 4. Contratos iniciales (V1)

| Spec | Contenido | Test |
|------|-----------|------|
| `browser-tools-v1alpha1.md` | JSON schema 6 tools MVP + risk tier | static + golden invoke |
| `bulletin-apply-v1alpha1.md` | idempotency, org/local merge | fixture double-apply |
| `credential-egress-v1alpha1.md` | NO_PROXY LLM, proxy required in prod profile | env check script |
| `hermes-worker-v1alpha1.md` | Job lifecycle, log correlation id | kind smoke (optional k3s) |

Ubicación propuesta: `docs/specs/runtime/*.md` + `gratia-backend/tests/conformance/*.sh`.

---

## 5. Fases

| Fase | Entregable |
|------|------------|
| C0 | `docs/specs/runtime/README.md` + manifest |
| C1 | Static tests (schemas, helm policy patterns) |
| C2 | Bulletin idempotency fixture test |
| C3 | Browser tool golden JSON |
| C4 | Wire `make conformance` + CI |
| C5 | Extend per new runtime feature |

---

## 6. Avatares / UC

| Avatar | Uso |
|--------|-----|
| Platform IA | Calidad release |
| Integrador | Pre-go-live checklist |
| CISO | Evidencia verificable |
| Sector público (E) | Anexo técnico pliego |

---

## 7. Verificación

- [ ] `make conformance` documentado en CONTRIBUTING
- [ ] PR que rompe schema → CI red
- [ ] Specs referenciados desde planes browser/Hermes/vault/bulletin
