# OVH VPS — entorno de pruebas remoto

Host dedicado para desplegar y probar GratiaMesh fuera del entorno local (k3s-dev / bare compose en laptop).

| Campo | Valor |
|-------|--------|
| Proveedor | OVH VPS |
| Host | `vps-78b52581.vps.ovh.net` |
| Usuario SSH | `ubuntu` |
| Conexión | `ssh ubuntu@vps-78b52581.vps.ovh.net` |

## Credenciales

Las contraseñas **no** están en este documento. Están en `.secrets/vps-ovh-test.env` (gitignored).

```bash
cp .secrets/vps-ovh-test.env.example .secrets/vps-ovh-test.env
# Editar y rellenar VPS_TEST_SSH_PASSWORD / VPS_TEST_SUDO_PASSWORD
set -a && source .secrets/vps-ovh-test.env && set +a
ssh "${VPS_TEST_SSH_USER}@${VPS_TEST_HOST}"
```

En este VPS, la misma contraseña aplica para login SSH y `sudo`.

## Inventario (comprobado 2026-10-16)

| Recurso | Valor |
|---------|--------|
| vCPU | 2 (Intel Haswell, 1 thread/core, KVM) |
| RAM | 3,8 Gi total (~3,2 Gi disponible en idle) |
| Disco | 40 Gi (`/dev/sda1` ~38 Gi, **~35 Gi libres**, 8 % usado) |
| SO | Ubuntu 26.04.1 LTS, kernel 7.0.0-28-generic |
| Docker / Compose | **Docker CE 29.x** + **Compose v2** (`docker compose`; instalado 2026-10-16) |
| Swap | **4 Gi** (`/swapfile`, `vm.swappiness=10`) |
| Toolchain build | **Go 1.26.10** → `~/sdk/go1.26.10` · **Node 22.12** (nvm) · `make`, `git`, `build-essential`, `rsync` |
| Código | `~/gratiamesh/` (sync con `rsync` desde el agente; el repo GitHub es privado) |
| Carga | load ~0,1; máquina casi vacía (solo servicios base) |
| Red / firewall | UFW inactivo; solo SSH (22) escuchando en público |
| Acceso | SSH y `sudo` OK desde el entorno de agente (`sshpass` + `.secrets/vps-ovh-test.env`) |

## ¿Recursos suficientes para GratiaMesh?

Referencia de consumo (stack prod-like en k3s, [`DEPLOY.md`](DEPLOY.md)): ~450 m CPU en *requests*, ~1,2 Gi RAM en *requests*, límites hasta ~3,5 vCPU / ~3,2 Gi en pods; Tika `latest-full` es el componente más pesado (hasta ~768 Mi límite). Bare mínimo documentado: **~4 Gi** si Tika está off o S3 remoto ([`PLAN_BARE_METAL_DEPLOY.md`](PLAN_BARE_METAL_DEPLOY.md) §12); **~8 Gi** “cómodo” con stack completo + margen.

| Escenario | Veredicto en este VPS |
|-----------|------------------------|
| **k3s-dev / Helm completo** | No recomendado (RAM insuficiente; docs apuntan a ~8 Gi en nodo) |
| **bare compose** (Postgres + Bifrost + Seaweed + api/worker + Caddy) | **Ajustado**: 2 vCPU alcanzan; RAM queda por debajo del mínimo “cómodo” de 4 Gi — viable para **smoke / pruebas ligeras** si se limita Tika (internal/off), no se indexa corpus grande y se vigila `free` |
| **Solo binarios api/worker** + deps en otro sitio | OK si Postgres/Bifrost/S3 son externos |
| **Disco** | OK para entorno de prueba (decenas de Gi libres; reservar volumen PG/object storage) |

Preparación en el VPS (hecho 2026-10-16):

1. Docker Engine + Compose v2 — script oficial `get.docker.com` (suite `resolute`).
2. Swap **4 Gi** en `/swapfile` + `vm.swappiness=10`.

## Compilar binarios en el VPS (opcional)

Sí: el VPS es **linux/amd64** y encaja con `make build-binaries` / despliegue bare ([`RELEASE_BINARIES.md`](RELEASE_BINARIES.md)). Útil para validar el artefacto en el mismo host donde se ejecutará, sin depender del pod del agente Cursor.

- Regla Cursor (cuándo y cómo): [`.cursor/rules/vps-remote-build.mdc`](../.cursor/rules/vps-remote-build.mdc)

Toolchain en `~/.bashrc` (bloque `gratia-toolchain`): PATH a Go y Node.

```bash
# Go (descarga directa IPv4; go.dev vía IPv6 puede devolver 404 en este host)
wget -4 -O /tmp/go.tgz https://dl.google.com/go/go1.26.10.linux-amd64.tar.gz
# Tras nvm: node -v → v22.12.0

cd ~/gratiamesh && GOARCHES=amd64 make build-binaries
```

Verificado 2026-10-16: `gratia-api-linux-amd64` y `gratia-worker-linux-amd64` (~112 MiB c/u); `make frontend-install && make frontend-build` OK.
- En el agente suele seguir siendo más rápido: `make test`, `frontend-embed` y E2E; el VPS compensa en **paridad de destino** y smoke bare.

## Instalación Compose pública (recomendada)

Directorio dedicado en el VPS (sin clonar el repo). DNS del host → IP del VPS; puertos 80/443 abiertos.

```bash
mkdir -p ~/gratiamesh-compose && cd ~/gratiamesh-compose
curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/deploy/compose/docker-compose.yml -o docker-compose.yml
cat << EOF > .env
JWT_SECRET=$(openssl rand -base64 32)
GRATIA_MCP_PUBLISH_KEY=$(openssl rand -hex 24)
AI_MEMORY_ROOT_TOKEN=aim_$(openssl rand -hex 24)
AI_MEMORY_TOKEN_PEPPER=$(openssl rand -base64 32)
# Comma-separated: one LE cert block, same API on all names (session cookie is per host).
GRATIA_PUBLIC_HOST=gratiamesh.com, www.gratiamesh.com, vps-78b52581.vps.ovh.net
GRATIA_PUBLIC_BASE_URL=https://gratiamesh.com
GRATIA_COOKIE_SECURE=true
ACME_EMAIL=admin@example.com
EOF
chmod 600 .env
docker compose --profile memory --profile public up -d
```

- Home: `https://gratiamesh.com/` → landing (`landing/` vía Caddy). Console: `https://gratiamesh.com/admin/login`.
- UI (hostname VPS): `https://vps-78b52581.vps.ovh.net/admin/login` (Caddy en el mismo Compose).
- Tras el wizard, añadir `APP_ENV=production` a `.env` y volver a hacer `up`.
- Borrado completo: `docker compose --profile memory --profile public down -v`.

## Stack host (deps Docker, api/worker binarios, TLS público)

Sin Tika (perfil `tika` no levantado). Postgres + Bifrost + SeaweedFS en Docker; api/worker con `make build-binaries` (`CGO=0` api, `CGO=1` worker).

```bash
# Desde el repo (agente / portátil), con .secrets/vps-ovh-test.env:
make vps-sync              # solo rsync
make vps-compose-deploy    # producción gratiamesh.com: imágenes Docker 0.x + compose (recomendado)
make vps-deploy            # bare host (binarios en ~/gratiamesh; no sustituye compose en :443)
VPS_DEPLOY_EMBED=0 make vps-deploy   # solo Go (UI ya embebida en el sync)

# En deploy/bare/.env (make bare-env):
# BARE_USE_RELEASE_BINARIES=1
# GRATIA_PUBLIC_HOST=vps-78b52581.vps.ovh.net
# GRATIA_COOKIE_SECURE=true

make bare-host-up          # deps + build + procesos host + Caddy LE
make bare-host-restart     # tras rsync + rebuild
make bare-host-down

# E2E desde el agente / portátil:
make test-e2e-vps GRATIA_PUBLIC_URL=https://vps-78b52581.vps.ovh.net
make functional-vps GRATIA_PUBLIC_URL=https://vps-78b52581.vps.ovh.net
```

## Sidecar ai-memory (deps, aún sin tools de agente)

Perfil compose `memory` (loopback `:49374`). Tras `make vps-sync`:

```bash
# En el VPS:
cd ~/gratiamesh && make memory-up
make memory-status
```

Embeddings `none` (RAM). Producto previsto: [`PLAN_SHARED_AGENT_MEMORY.md`](PLAN_SHARED_AGENT_MEMORY.md). Hasta MEM-1/D1, las peticiones sin Bearer reciben 401.

Pendiente opcional:

1. Valorar **upgrade OVH a 8 Gi RAM** si queréis stack completo + indexación + margen.
2. No usar k3s en esta talla; priorizar [`deploy/bare/`](../deploy/bare/).
3. Clonar repo + `.env` / `make secrets-init` en el host (o despliegue tarball según bare plan).

## Despliegue sugerido

Seguir [`deploy/bare/README.md`](../deploy/bare/README.md) y [`docs/PLAN_BARE_METAL_DEPLOY.md`](PLAN_BARE_METAL_DEPLOY.md): deps en Docker, API/worker bare o compose prod-like, TLS con dominio propio o Caddy en el host.

## Guión de prueba manual en la UI

Consola: `https://vps-78b52581.vps.ovh.net/admin/login` (`root` / `root`).

El guión numerado para devolver feedback por paso está en [`UI_MANUAL_TEST.md`](UI_MANUAL_TEST.md). El seed de agentes, modelos, tools y datasources es `make seed` con `GRATIA_URL=https://vps-78b52581.vps.ovh.net`. Los modelos se crean si el proveedor `openrouter` ya tiene clave, o si `OPENROUTER_API_KEY` está definida. La clave vive en el proveedor compartido, no en cada fila LLM.

## Seguridad

- Rotar la contraseña si se expuso en un canal inseguro.
- Preferir clave SSH (`~/.ssh/authorized_keys`) y desactivar password auth cuando el acceso esté estable.
- No commitear `vps-ovh-test.env`.
