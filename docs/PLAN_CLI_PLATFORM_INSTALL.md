# Plan: CLI `platform install` (instalación local de GratiaMesh)

> Estado: **WIP** — grill pausado (2026-08-28). Decisiones D1–D7 cerradas; TLS/acceso local y varios detalles de implementación **sin cerrar**.  
> Fecha inicio: 2026-08-26  
> Backlog: [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) § *CLI platform install*  
> Relacionado: [`docs/CLI.md`](CLI.md) · [`docs/GRATIAMESH_CLI_PLAN.md`](GRATIAMESH_CLI_PLAN.md) · [`docs/DEPLOY.md`](DEPLOY.md) · [`deploy/k3s-dev/README.md`](../deploy/k3s-dev/README.md) · [`docs/PLAN_OSS_PUBLICATION.md`](PLAN_OSS_PUBLICATION.md)

---

## 1. Objetivo

Añadir al CLI GratiaMesh el comando:

```bash
gratiamesh platform install
```

que **instale GratiaMesh en local** en la máquina del usuario (evaluador OSS / self-host), sin exigir clonar el repositorio.

**No confundir con:**

| Concepto | Qué es hoy | Este plan |
|----------|------------|-----------|
| `make install-cli` / GoReleaser / Homebrew | Instalar el **binario** del CLI | Fuera de alcance (packaging del CLI) |
| `marketplace install owner/repo` (análisis Dify) | Instalar **agentes/packs** | Fuera de alcance |
| `cd deploy/k3s-dev && make …` | Bootstrap **desde el clone** (devs) | Referencia de runtime; el CLI OSS no depende del checkout |

---

## 2. Decisiones acordadas

| # | Tema | Decisión |
|---|------|----------|
| D1 | Audiencia MVP | **Evaluador OSS / self-host** — CLI autónomo; no exige `git clone` |
| D2 | Runtime | **k3s + Helm** (camino oficial; docker-compose no se rehabilita) |
| D3 | Prerequisitos del host | Solo **detectar + sugerir** cómo instalarlos. El CLI **no** auto-instala k3s/helm/mkcert (sin `--install-deps` en MVP) |
| D4 | Perfil Helm MVP | Solo **`prod-local`** (`values-prod` / release `gratiamesh-prod`, namespace `gratiamesh-prod`). `lite` / `dev` fuera del happy path MVP |
| D5 | Imágenes Gratia | Deben publicarse en un **registry público** (ver §4). **Pendiente de realizar** — bloqueante para el happy path OSS |
| D6 | Nombre del comando | **`gratiamesh platform install`** (grupo `platform`; satélites `doctor` / `status` / `uninstall`). Sin alias `install` en MVP |
| D7 | Fuente del chart | **GitHub Release**: asset `gratiamesh-chart-vX.Y.Z.tgz` (+ manifest de tags/digests de imagen). OCI Helm = posible evolución, no MVP |

### Requisitos de UX acordados (preflight)

Antes de mutar el cluster, el CLI debe:

1. **Validar herramientas** en el PATH / servicios: al menos `k3s` o cluster usable + `kubectl`, `helm`; checks TLS según estrategia acordada (§7.1 — **WIP**).
2. Si falta algo → **abortar con instrucciones concretas** (comando o enlace a docs), no fallar en silencio.
3. **Analizar capacidad** del host: CPU, RAM, disco libre vs umbrales del perfil `prod-local` (baseline en `docs/DEPLOY.md`).
4. Mostrar un **resumen técnico** de lo que se pretende instalar (componentes, configuración, namespaces, URLs, versiones) y pedir confirmación explícita antes de `helm upgrade --install`.

---

## 3. Resumen técnico de lo que se pretende instalar (prod-local)

Fuente de verdad operativa hoy: `deploy/k3s-dev` + chart `helm/gratiamesh` con `values.yaml` + `values-prod.yaml`.

### 3.1 Capas

| Capa | Qué | Notas |
|------|-----|-------|
| Cluster | k3s single-node | Traefik ingress; sin MetalLB típico en single-node |
| Empaquetado | Helm chart `gratiamesh` | Release/namespace **prod-local**: `gratiamesh-prod` |
| App | `gratiamesh-api` + `gratiamesh-worker` | Imágenes distintas (api distroless CGO=0; worker debian-slim CGO=1 + DuckDB); réplicas 2+2 en values-prod actuales |
| Datos | PostgreSQL 18 + pgvector (pin `0.8.6-pg18`) | Schema `gratia`; migraciones al arrancar el binario; ver [`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md) |
| LLM gateway | Bifrost OSS | PG compartido cuando aplica |
| Object storage | SeaweedFS (S3) | Knowledge / branding / adjuntos |
| Extracción | Apache Tika | OCR/docs |
| TLS local | mkcert + Secret K8s + `/etc/hosts` | URL típica: `https://gratiamesh.prod.local` |
| Auth seed | usuario `root` / `root` | **Rotar** en cualquier uso no efímero |

### 3.2 Capacidad orientativa (preflight)

Valores de referencia (revalidar al implementar contra `DEPLOY.md` / mediciones actuales):

| Recurso | Umbral orientativo prod-local |
|---------|-------------------------------|
| CPU | ≥ 2 vCPU |
| RAM | ≥ 4 Gi (cómodo **8 Gi** si k3s + stack completo) |
| Disco libre | ≥ 20 Gi (imágenes + PVCs; k3s-dev docs hablan ≥25 Gi en escenarios más cargados) |

El CLI debe **medir** (p. ej. `/proc/meminfo`, `nproc`, disco en `/` o path configurable) y clasificar: OK / warn / fail. Fail → no instalar; warn → mostrar y pedir confirmación.

### 3.3 Ejemplo de bloque “resumen técnico” (UI CLI)

Texto ilustrativo (no final):

```text
GratiaMesh platform install — profile: prod-local
Version:     vX.Y.Z
Cluster:     k3s (existing) · kubecontext: default
Namespace:   gratiamesh-prod
Release:     gratiamesh-prod

Components:
  - gratiamesh-api      ×2   <registry>/gratiamesh-api:vX.Y.Z
  - gratiamesh-worker   ×2   <registry>/gratiamesh-worker:vX.Y.Z
  - postgresql (+pgvector)
  - bifrost
  - seaweedfs
  - tika
  - ingress (Traefik) + TLS secret (mkcert)

URLs (after install):
  - UI/API:  https://gratiamesh.prod.local
  - OpenAI:  https://gratiamesh.prod.local/v1

Host checks:
  - kubectl/helm: OK
  - CPU/RAM/disk: OK (or WARN/FAIL detail)

Proceed? [y/N]
```

Tras éxito: escribir/actualizar perfil en `~/.config/gratiamesh/config.yaml` (`server`, `insecure` si mkcert) y sugerir `gratiamesh health` / `auth login`.

---

## 4. Dependencia pendiente: registry público de imágenes Gratia

**Estado: PENDIENTE — bloqueante del happy path OSS (D1 + D5).**

Hoy el chart/prod local usa repositorios locales sin registry remoto, p. ej.:

- `gratiamesh-api` / `gratiamesh-worker` con tag `latest` (import a k3s vía `make prod` / `import-image.sh` en el flujo de desarrollo).

Para que `platform install` funcione **sin clone ni build local**, hace falta:

| Trabajo | Descripción | Complejidad / ~LOC / riesgo / superficie / verificación |
|---------|-------------|--------------------------------------------------------|
| Elegir registry | Preferencia natural: **GHCR** (`ghcr.io/gratiamesh/...`) — ya aparece como target aspiracional en planes de sandboxes/MCP runners | `S` / docs+CI / bajo / release / checklist |
| Publicar `gratiamesh-api` y `gratiamesh-worker` | Build multi-arch (al menos `linux/amd64`; valorar `arm64`) en CI de release; tags semver + `latest` opcional estable | `M`–`L` / CI+Dockerfile / medio / `.github` + `Makefile` / pull en cluster limpio |
| Actualizar values / overlay CLI | `image.repository` → `ghcr.io/gratiamesh/gratiamesh-api` (nombres finales TBD) | `S` / values + CLI / bajo / helm / helm template |
| Política de visibilidad | Paquetes **públicos** (pull anónimo) para evaluadores | `S` / ops / bajo / GH settings / `crane`/`docker pull` sin auth |
| SBOM / firmas (deseable) | Cosign + SBOM en release OSS | `M` / CI / medio / security / verify |

**Nota:** imágenes de terceros del chart (pgvector, Bifrost, SeaweedFS, Tika, …) ya suelen venir de registries públicos; el gap es **solo** (o principalmente) las imágenes propias de Gratia.

Hasta que esto exista, el CLI puede:

- implementar `platform doctor` / preflight + resumen, y
- fallar con mensaje claro: *“imágenes no publicadas aún; usa deploy/k3s-dev desde el clone”*,

sin fingir un install OSS completo.

### 4.1 Artefactos del install (cerrado parcialmente)

| Artefacto | Decisión |
|-----------|----------|
| Imágenes Gratia (`api` / `worker`) | Registry público (**pendiente de realizar**, §4) |
| Helm chart | **GitHub Release** `.tgz` (D7), versionado con `--version` |
| Metadata | Manifest en el mismo release: tags/digests de imagen + checksums del chart |

OCI Helm queda como evolución posterior, no bloquea el MVP.

---

## 5. Flujo MVP propuesto (alto nivel)

```text
gratiamesh platform install [--version vX.Y.Z] [--yes] [--dry-run]
        │
        ├─ 1. Preflight tools (k3s/kubectl, helm, …)
        │       missing → print how-to → exit ≠ 0
        ├─ 2. Preflight capacity (CPU/RAM/disk)
        │       fail → exit; warn → include in summary
        ├─ 3. Resolve version + image digests/tags from release metadata
        │       registry no listo → mensaje bloqueante (§4)
        ├─ 4. Print technical summary (§3.3)
        ├─ 5. Confirm (skip if --yes)
        ├─ 6. TLS / acceso local (§7.1 — estrategia WIP; siempre detect + suggest, **nunca** editar `/etc/hosts` desde el CLI)
        ├─ 7. helm upgrade --install … values prod-local + image repos públicos
        ├─ 8. Wait ready (kubectl/helm status + optional /health)
        └─ 9. Write CLI profile + next steps (login, health)
```

Comandos satélite deseables (fase cercana):

| Comando | Rol |
|---------|-----|
| `platform doctor` | Solo preflight + capacidad + resumen (sin instalar) |
| `platform status` | Pods/release/health |
| `platform uninstall` / `down` | Helm uninstall ns prod-local (**no** destruir k3s por defecto) |

---

## 6. Fuera de alcance MVP

- Auto-instalar k3s/helm/mkcert con sudo desde el CLI.
- Perfil `dev` (air + bind-mount del monorepo).
- Perfil `lite` (posible fase 2).
- Rehabilitar docker-compose como path soportado.
- Marketplace de agentes (`install owner/repo`).
- Destruir el cluster k3s entero (eso sigue en `deploy/k3s-dev/uninstall.sh` / docs).

---

## 7. Decisiones pendientes (grill)

- [x] **Nombre del comando**: `gratiamesh platform install` (D6).
- [x] **Fuente del chart**: GitHub Release `.tgz` (D7).
- [ ] **TLS / acceso local en MVP** — **WIP** (§7.1). Restricción acordada: el CLI **no** modifica `/etc/hosts` ni ejecuta sudo por su cuenta.
- [ ] **Confirmación**: siempre interactivo salvo `--yes`; ¿`--dry-run` imprime resumen y sale 0?
- [ ] **Secretos**: generar `JWT_SECRET` / passwords en install vs values débiles de demo (ver audits de secrets).
- [ ] **Alcance de `uninstall`**: solo release Helm vs wipe PVCs.
- [ ] **Multi-arch** (arm64 Apple Silicon / ARM boards) en el primer corte del registry.

### 7.1 TLS / acceso local — WIP (sin decisión)

El perfil `prod-local` actual asume Ingress Traefik + hostname (`gratiamesh.prod.local`) + mkcert. Para evaluadores OSS hay que elegir **cómo llega el usuario a la UI** sin que el CLI toque `/etc/hosts`.

| Opción | Acceso | Rol del CLI | Pros | Contras |
|--------|--------|-------------|------|---------|
| **A. Hostname + mkcert (oficial hoy)** | `https://gratiamesh.prod.local` | Detecta resolución DNS + mkcert/CA; si falta → **instrucciones** (usuario edita hosts o usa su DNS local) | Alineado con `deploy/k3s-dev`; HTTPS real | Fricción manual en hosts/mkcert |
| **B. Port-forward / localhost** | `http://127.0.0.1:…` | Tras Helm, documenta o arranca port-forward; perfil CLI apunta a localhost | Cero `/etc/hosts` | No ejercita Ingress/TLS como prod; UX distinta |
| **C. Híbrido A + fallback B** | A si checks OK; si no, B con aviso | Preflight A; install puede continuar con perfil localhost | Un comando “siempre abre algo” | Dos caminos a mantener y testear |
| **D. DNS wildcard tipo sslip.io / nip.io** | Hostname público sin editar hosts | Chart/values con host alternativo + cert acorde | Sin `/etc/hosts` | Dependencia DNS externa; desalineado del chart actual |

**Restricciones ya acordadas (independientes de la opción):**

- D3: solo **detectar + sugerir** prerequisitos (k3s, helm, mkcert, etc.).
- El CLI **nunca** escribe en `/etc/hosts` ni invoca `sudo` para ello.

**Siguiente paso cuando se retome el grill:** cerrar A vs B vs C (D como spike opcional) y actualizar el resumen técnico (§3.3) + preflight en consecuencia.

---

## 8. TODO (backlog ejecutable)

Estado **WIP** — orden sugerido; no bloquear implementación de `platform doctor` mientras tanto.

| # | Ítem | Estado | Depende de | Complejidad / verificación |
|---|------|--------|------------|----------------------------|
| T1 | **Registry público** `gratiamesh-api` + `gratiamesh-worker` (GHCR u otro) | ⬜ | — | `M`–`L` / CI release / pull anónimo |
| T2 | **GitHub Release**: empaquetar chart `.tgz` + manifest (tags/digests/checksums) | ⬜ | T1 (tags en manifest) | `M` / CI / `helm template` |
| T3 | **Decidir estrategia TLS/acceso** (§7.1) | 🔬 WIP | producto | docs + spike 1 máquina limpia |
| T4 | **`gratiamesh platform doctor`**: tools + CPU/RAM/disk + resumen | ⬜ | T3 parcial (checks TLS) | `M` / tests unit |
| T5 | **`gratiamesh platform install`**: download release + helm apply + wait | ⬜ | T1, T2, T3 | `L` / smoke prod-local |
| T6 | **Post-install**: perfil `~/.config/gratiamesh/config.yaml` + next steps | ⬜ | T5 | `S` / manual |
| T7 | **`platform status` / `platform uninstall`** | ⬜ | T5 | `M` / manual |
| T8 | **Docs** `CLI.md` + quickstart OSS | ⬜ | T4–T5 | `S` / revisión |
| T9 | **Secretos en install**: generación segura vs demo | ⬜ | T5 | `M` / audit secrets |
| T10 | **Flags UX**: `--yes`, `--dry-run`, `--version` | ⬜ | T4–T5 | `S` / tests |

**Bloqueantes del happy path OSS completo:** T1 + T2 + T3 (TLS) antes de prometer `platform install` end-to-end a evaluadores sin clone.

---

## 9. Estimación (matriz repo; sin tiempo)

| Ítem | Complejidad / ~LOC / riesgo / superficie / verificación |
|------|--------------------------------------------------------|
| Preflight doctor (tools + CPU/RAM/disk + resumen) | `M` / ~300–500 CLI / bajo–medio / `gratiamesh-cli/` / tests unit + máquina limpia |
| Publicar imágenes en registry público | `M`–`L` / CI + docs / medio / release pipeline / pull anónimo + helm |
| `platform install` helm apply + wait + profile | `L` / ~400–700 / alto / CLI + chart overlay / smoke prod-local |
| Docs usuario (`CLI.md` + quickstart OSS) | `S` / ~150 docs / bajo / `docs/` / revisión manual |

---

## 10. Historial de grill

| Fecha | Pregunta | Respuesta |
|-------|----------|-----------|
| 2026-08-26 | Audiencia MVP | **A** — evaluador OSS / self-host |
| 2026-08-26 | Runtime | **A** — k3s + Helm |
| 2026-08-26 | Prerequisitos faltantes | **A** — solo detectar + sugerir |
| 2026-08-26 | Perfil default | **A** — solo `prod-local` en MVP |
| 2026-08-26 | Artefactos / imágenes | Registry público de imágenes Gratia = **pendiente de realizar**; documentar como bloqueante. Chart versionado aún por cerrar (Release vs OCI). |
| 2026-08-26 | Nombre del comando | **A** — `gratiamesh platform install` |
| 2026-08-26 | Fuente del chart | **A** — GitHub Release `.tgz` (+ manifest de imágenes) |
| 2026-08-28 | TLS / acceso local | **WIP** — sin decisión; grill pausado. Restricción: CLI no edita `/etc/hosts`. Opciones documentadas en §7.1. |

---

*Documento vivo: actualizar al cerrar cada decisión del grill o al completar ítems de §8.*
