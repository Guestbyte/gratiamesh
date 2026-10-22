# Release binaries (bare-metal) — F1

> Plan: [`PLAN_BARE_METAL_DEPLOY.md`](PLAN_BARE_METAL_DEPLOY.md) §F1 · Decisión D8: **solo Linux** amd64/arm64 como binarios de servidor.

## Qué produce el target

```bash
make build-binaries
```

Genera 4 binarios Linux (`GOOS=linux`, `-trimpath`, `ldflags '-s -w'`) en `bin/`:

- **api:** `CGO_ENABLED=0`, tag `api` (sin DuckDB).
- **worker:** `CGO_ENABLED=1`, tag `worker` (paridad con imagen `gratiamesh-worker`).

| Fichero | Rol | Build tag |
|---|---|---|
| `bin/gratia-api-linux-amd64` | API HTTP (`GRATIA_ROLE=api`) | `api` |
| `bin/gratia-api-linux-arm64` | idem, ARM64 | `api` |
| `bin/gratia-worker-linux-amd64` | Worker (`GRATIA_ROLE=worker`) | `worker` |
| `bin/gratia-worker-linux-arm64` | idem, ARM64 | `worker` |

- Solo API o solo worker: `make build-binaries-api` / `make build-binaries-worker`.
- Otras arquitecturas: `make build-binaries GOARCHES="amd64"`.
- Versión inyectada vía `-X gratia/internal/build.Version=<VERSION>-<git sha corto>` (p. ej. `0.2.0-3ab12cd`); visible en el endpoint de build info. Override: `make build-binaries VERSION=1.0.0`.
- Las imágenes de Docker Hub (`api-X.Y.Z`, `worker-X.Y.Z`) y el tag git `vX.Y.Z` los publica CI. Ver [`RELEASE_IMAGES.md`](RELEASE_IMAGES.md).
- Requiere Go 1.26+ (`make check-go` corre primero). `bin/` está en `.gitignore`.

## Dependencias (compose)

Los binarios hablan por URL con las deps de [`deploy/bare/docker-compose.deps.yml`](../deploy/bare/docker-compose.deps.yml) (Postgres 18, Bifrost, Tika, SeaweedFS):

```bash
cd deploy/bare && docker compose -f docker-compose.deps.yml up -d
```

No hay que levantar los contenedores `api`/`worker` del compose: el binario corre en el host (o en otra VM) apuntando a los mismos servicios.

## Variables de entorno mínimas

API y worker leen la misma config por entorno (ver `deploy/bare/env.dev.example`):

```bash
export GRATIA_ROLE=api            # o worker
export JWT_SECRET="cambia-esto-por-un-secreto-de-32-caracteres-minimo"  # REQUERIDO: el binario no arranca sin él
export DATABASE_URL="postgres://gratiamesh:***@127.0.0.1:5432/gratiamesh?sslmode=disable&search_path=gratia,public"
export BIFROST_BASE_URL="http://127.0.0.1:8080"
export BIFROST_ENCRYPTION_KEY="changeme"
export S3_ENDPOINT="http://127.0.0.1:8333"
export S3_ACCESS_KEY="gratia"
export S3_SECRET_KEY="gratia_dev_secret"
export S3_BUCKET="gratia"
export S3_REGION="us-east-1"
export S3_FORCE_PATH_STYLE="true"
export TIKA_BASE_URL="http://127.0.0.1:9998"
```

(El worker hereda la config de DB/S3; los roles se seleccionan con `GRATIA_ROLE`, decisión D3 — sin cambios respecto a la imagen Docker.)

## Arranque

```bash
./bin/gratia-api-linux-amd64    # HTTP :8080 (puerto por defecto)
GRATIA_ROLE=worker ./bin/gratia-worker-linux-amd64
```

Para cambiar el puerto usa `PORT` como **entero sin dos puntos** (`PORT=8090`;
el formato `:8090` falla con "too many colons in address"). El worker expone
además métricas en `:9091` (`METRICS_PORT`) y gRPC en `:8081` (`GRPC_PORT`).

## systemd mínimo (ejemplo)

`/etc/systemd/system/gratia-api.service`:

```ini
[Unit]
Description=GratiaMesh API
After=network-online.target
Wants=network-online.target

[Service]
User=gratia
EnvironmentFile=/etc/gratia/env
Environment=GRATIA_ROLE=api
ExecStart=/usr/local/bin/gratia-api
Restart=on-failure
RestartSec=5
# Hardening básico
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

`/etc/systemd/system/gratia-worker.service` es idéntico con `GRATIA_ROLE=worker` y `ExecStart=/usr/local/bin/gratia-worker`.

`/etc/gratia/env` (chmod 600) contiene las variables de la sección anterior.

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now gratia-api gratia-worker
systemctl status gratia-api
```
