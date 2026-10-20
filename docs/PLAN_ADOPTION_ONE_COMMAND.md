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
| **A** | `curl -fsSL …/try-gratia.sh \| bash` | Evaluador OSS, laptop Linux/macOS (WSL) | ✅ `scripts/try-gratia.sh` |
| **B** | `docker run …` (imagen “try” o compose embebido) | Quien ya usa Docker | 📋 diseño |
| **C** | `gratiamesh platform install --mode=bare` | Mismo que A, segunda iteración | 📋 revisar [`PLAN_CLI_PLATFORM_INSTALL.md`](PLAN_CLI_PLATFORM_INSTALL.md) — **pivot D2** de k3s-only a **bare default** |
| **D** | `git clone` + `make bare-host-up` | Maintainers, tu VPS OVH | ✅ viable hoy |

**Default recomendado para GTM:** **A o B** (fricción mínima); **D** para quien contribuye.

---

## 3. Contenido mínimo del stack “try”

Igual filosofía que producción bare ([`deploy/bare/README.md`](../deploy/bare/README.md)):

| Componente | Try default | Notas |
|----------|-------------|--------|
| Postgres + Bifrost + SeaweedFS | Docker Compose | Sin Tika por defecto (RAM); `extraction_mode=internal` |
| api + worker | Binarios host **o** contenedores estáticos en imagen try | CGO api=0, worker=1 |
| TLS | localhost: Caddy mkcert o HTTP `:8080` | Wizard pregunta “solo local” vs dominio |
| UI | Embebida en api | Sin paso Node en el usuario final del try.sh |

**Recursos mínimos comunicados:** 4 Gi RAM (8 Gi cómodo), 2 vCPU, 20 Gi disco.

---

## 4. Wizard (F4 bare) — pasos funcionales

El detalle y el corte de implementación están en [`PLAN_FIRST_RUN_WIZARD.md`](PLAN_FIRST_RUN_WIZARD.md). Esta tabla queda alineada con ese veredicto: `JWT_SECRET` no se pide en `/v2/setup` (lo genera el instalador, en el secreto de plataforma).

UI (`/v2/setup` en la primera visita de un superadmin, base nueva):

| Paso | Qué configura | Obligatorio | Quién |
|------|----------------|-------------|--------|
| 1 | Password del superadmin de la sesión (sustituir `root/root`) | Sí | Formulario |
| 2 | **Proveedor LLM** + modelo de chat + probe | Sí para que el asistente hable; se puede aplazar | Formulario. La API key no va al chat |
| 3 | Asignar ese LLM a `gratia-assistant` | Sí si el probe pasó | Formulario |
| 4 | Idioma, primer uso, usuarios extra, colección vacía, atajo de eval | No | Asistente, con `confirm=true` |
| 5 | Health deps (PG, Bifrost, S3) | Auto | Ya en `/health` |

**Criterio de éxito:** tras wizard, `GET /api/v1/ready` verde y usuario en `/v2/` o wizard eval con un run `completed`.

---

## 5. Entregables por fase

### Fase 1 — “Try en 1 comando” (P0)

| Entregable | Complejidad | Superficie |
|------------|-------------|------------|
| `scripts/try-gratia.sh` (curl pipe) | M | `scripts/`, `deploy/bare/` |
| Detect OS, Docker, RAM; abort con mensaje claro | S | script |
| Levantar `docker compose -f docker-compose.deps.yml` (sin tika/observability) | S | ya soportado por perfiles |
| Descargar binarios release **o** `docker compose` api/worker prod-like | M | release assets públicos (bloqueante OSS) |
| Abrir `http://127.0.0.1:8080/v2/login` | S | — |
| README quickstart = **este script**, no k3s | S | `README.md` |

**Verificación:** máquina limpia Ubuntu 22.04/24.04 con Docker; script exit 0; login; `/health` OK.

### Fase 2 — Wizard (P1)

| Entregable | Complejidad | Superficie |
|------------|-------------|------------|
| Flujo setup primera visita (o CLI `platform configure`) | L | frontend `/v2/setup`, API settings |
| Persistir keys en `deploy/bare/.env` / `app_settings` | M | bare-env, Bifrost reconcile |
| Rama eval: enlace a import dataset + template suite | M | eval UI existente |
| `docker run gratia/try` equivalente al script | M | Dockerfile try |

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
| Binarios en GitHub Releases | Publicar `gratia-*-linux-amd64` + checksums (bloqueante try.sh sin clone) |
| `PLAN_CLI` vs `try.sh` | try.sh = bash mínimo v1; CLI absorbe en v2 |
| Eval sin API key | Wizard debe explicar: judges LLM y chat requieren key; suite `exact_match` puede funcionar sin |

---

## 8. Estado actual (referencia)

- VPS OVH: `make vps-sync` / `vps-deploy` / `bare-host-up` — validación interna ✅  
- Eval MVP: Operate `/v2/operate/eval-*` ✅  
- P0 ✅ `scripts/try-gratia.sh` + `make try-gratia` + README quickstart  
- Falta: wizard (P1, ver [`PLAN_FIRST_RUN_WIZARD.md`](PLAN_FIRST_RUN_WIZARD.md)) + landing `#quickstart` + binarios release sin clone
