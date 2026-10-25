# Plan — Adopción: un comando + wizard (P0/P1)

> **Secuencia acordada:** cerrar este plan **antes** de la ola P2 ([`PLAN_PRODUCTION_READINESS.md`](PLAN_PRODUCTION_READINESS.md) G-3/G-4/G-5).  
> **Posicionamiento:** [`GTM_POSITIONING.md`](GTM_POSITIONING.md).  
> **Bare-metal:** F0–F2 ✅ · **F4 wizard** = núcleo de este plan · F3/F5 en paralelo menor.

## 1. Objetivo (experiencia)

Un desarrollador o evaluador **sin clonar el repo** (o con clone opcional) ejecuta **un comando**, obtiene URL local o pública, pasa un **wizard corto** (LLM, secretos, opcional seed) y llega a:

1. **Login** en Gratia Console, y  
2. **Primer valor** en &lt;30 min: **chat con cita RAG** *o* **import de dataset + un eval run**.

k3s-dev queda como **advanced / contributors**, no como puerta de entrada OSS.

---

## 2. Caminos de instalación (MVP → completo)

| # | Camino | Audiencia | Estado |
|---|--------|-----------|--------|
| **A** | `deploy/compose/docker-compose.yml` + `.env` | Evaluador OSS / VPS público, sin clone | ✅ `deploy/compose/` · `scripts/install-compose.sh` |
| **B** | `docker run …` (imagen all-in-one o compose embebido) | Quien ya usa Docker | 📋 diseño |
| **C** | `gratiamesh platform install --mode=bare` | Mismo que A, segunda iteración | 📋 revisar [`PLAN_CLI_PLATFORM_INSTALL.md`](PLAN_CLI_PLATFORM_INSTALL.md) — **pivot D2** de k3s-only a **bare default** |
| **D** | `git clone` + `make bare-host-up` | Maintainers, tu VPS OVH | ✅ viable hoy |

**Default recomendado para GTM:** **A o B** (fricción mínima); **D** para quien contribuye.

---

## 3. Contenido mínimo del stack Compose (`deploy/compose`)

Igual filosofía que producción bare ([`deploy/bare/README.md`](../deploy/bare/README.md)):

| Componente | Default Compose | Notas |
|----------|-----------------|--------|
| Postgres + Bifrost + SeaweedFS | Docker Compose | Sin Tika por defecto (RAM); `extraction_mode=internal` |
| api + worker | Imágenes `guestbyte/gratiamesh:api` / `:worker` | Perfil `memory` opcional (ai-memory) |
| TLS | Local: HTTP `:8080` · VPS: Caddy + ACME (`--profile public`) | `GRATIA_COOKIE_SECURE` en `.env` |
| UI | Embebida en api | Sin paso Node en el instalador |

**Recursos mínimos comunicados:** 4 Gi RAM (8 Gi cómodo), 2 vCPU, 20 Gi disco.

---

## 4. Wizard (F4 bare) — pasos funcionales

El detalle y el corte de implementación están en [`PLAN_FIRST_RUN_WIZARD.md`](PLAN_FIRST_RUN_WIZARD.md). Esta tabla queda alineada con ese veredicto: `JWT_SECRET` no se pide en `/admin/setup` (lo genera el instalador, en el secreto de plataforma).

UI (`/admin/setup` en la primera visita de un superadmin, base nueva):

| Paso | Qué configura | Obligatorio | Quién |
|------|----------------|-------------|--------|
| 0 | Postgres, Bifrost y storage en `GET /health` | Sí, antes del formulario | La página espera y reintenta |
| 1 | Password del superadmin de la sesión (sustituir `root/root`) | Sí | Formulario. El login admin redirige aquí |
| 2 | Proveedor + API key, modelo de chat y probe, en la misma página. Barra: no embedding, entrada imagen, contexto ≥ 16384, tools, probe ≤ 20 s | Sí | Formulario. Asigna ese LLM a `gratia-assistant` |
| 3 | Salud del entorno, uso primario y plan de configuración | Sí para cerrar el wizard | Asistente, con `confirm=true` |

Copy en inglés. Importar un dataset o lanzar un eval no es un paso del wizard.

**Criterio de éxito:** `/health` verde, contraseña distinta de `root`, modelo base asignado al asistente, y la primera respuesta del asistente dice la salud y un plan de configuración.

---

## 5. Entregables por fase

### Fase 1 — Compose en un comando (P0)

| Entregable | Complejidad | Superficie |
|------------|-------------|------------|
| `deploy/compose/docker-compose.yml` + `install-compose.sh` | M | `deploy/compose/`, `scripts/` |
| Detect OS, Docker, RAM; abort con mensaje claro | S | script |
| Levantar `docker compose -f docker-compose.deps.yml` (sin tika/observability) | S | ya soportado por perfiles |
| Descargar binarios release **o** `docker compose` api/worker prod-like | M | release assets públicos (bloqueante OSS) |
| Abrir `http://127.0.0.1:8080/admin/login` | S | — |
| README quickstart = **este script**, no k3s | S | `README.md` |

**Verificación:** máquina limpia Ubuntu 22.04/24.04 con Docker; script exit 0; login; `/health` OK.

### Fase 2 — Wizard (P1)

| Entregable | Complejidad | Superficie |
|------------|-------------|------------|
| Flujo setup primera visita (o CLI `platform configure`) | L | frontend `/admin/setup`, API settings |
| Persistir keys en `deploy/bare/.env` / `app_settings` | M | bare-env, Bifrost reconcile |
| Rama eval: enlace a import dataset + template suite | M | eval UI existente |
| `docker run` all-in-one equivalente al script | M | Dockerfile opcional |

**Verificación:** E2E `e2e/setup-wizard.spec.ts` (nuevo); eval import + 1 run smoke.

### Fase 3 — Pulido GTM

| Entregable | Notas |
|------------|--------|
| Landing `#quickstart` = script único | [`PLAN_LANDING_PAGE.md`](PLAN_LANDING_PAGE.md) |
| [`GTM_POSITIONING.md`](GTM_POSITIONING.md) en copy de pilares | Añadir pilar “Eval integrado” explícito en landing §3.2 |
| CLI install doc actualizada | bare-first |

---

## 6. Explícitamente después (P2 — no empezar antes)

- G-3 proyección de costo pre-run  
- G-4 validación formal de tool calls  
- G-5 eval continuo / CI gate en producción  

Se comunican en roadmap como “production hardening”, no en el primer comando.

---

## 7. Tensiones a resolver

| Tema | Decisión propuesta |
|------|-------------------|
| CLI install plan asume k3s | **Cambiar default a bare**; k3s = `platform install --mode=k8s` advanced |
| Binarios en GitHub Releases | Publicar `gratia-*-linux-amd64` + checksums (bloqueante sin clone) |
| `PLAN_CLI` vs `install-compose.sh` | script bash mínimo v1; CLI absorbe en v2 |
| Eval sin API key | Wizard debe explicar: judges LLM y chat requieren key; suite `exact_match` puede funcionar sin |

---

## 8. Estado actual (referencia)

- VPS OVH: `make vps-sync` / `vps-deploy` / `bare-host-up` — validación interna ✅  
- Eval MVP: Operate `/admin/operate/eval-*` ✅  
- P0 ✅ `deploy/compose/` + `install-compose.sh` + `make compose-up` + README quickstart  
- Falta: wizard (P1, ver [`PLAN_FIRST_RUN_WIZARD.md`](PLAN_FIRST_RUN_WIZARD.md)) + landing `#quickstart` + binarios release sin clone
