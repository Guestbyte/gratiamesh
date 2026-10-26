# VPS remoto — pruebas (plantilla pública)

Guía genérica para desplegar GratiaMesh en un VPS Linux con Docker Compose. **No incluye hostnames ni inventario de un servidor concreto.**

| Recurso | Dónde |
|---------|--------|
| Instalación Compose (local o VPS) | [`deploy/compose/README.md`](../deploy/compose/README.md) |
| Bare metal / binarios | [`deploy/bare/README.md`](../deploy/bare/README.md) |
| Despliegue general | [`DEPLOY.md`](DEPLOY.md) |
| Credenciales SSH de prueba | `.secrets/vps-ovh-test.env` (gitignored) — ver `.secrets/vps-ovh-test.env.example` |

## Requisitos típicos

- Ubuntu LTS (o equivalente), **Docker CE + Compose v2**
- DNS `A`/`AAAA` → IP del VPS; puertos **22, 80, 443**
- RAM: **≥ 4 Gi** para smoke ligero con Compose; **~8 Gi** cómodo con stack completo + Tika (ver [`PLAN_BARE_METAL_DEPLOY.md`](PLAN_BARE_METAL_DEPLOY.md))

## Compose en el VPS (sin clonar el repo)

```bash
mkdir -p ~/gratiamesh-compose && cd ~/gratiamesh-compose
curl -fsSL https://raw.githubusercontent.com/Guestbyte/gratiamesh/main/deploy/compose/docker-compose.yml -o docker-compose.yml
# Rellena .env (JWT, MCP key, ai-memory, GRATIA_PUBLIC_HOST, GRATIA_PUBLIC_BASE_URL, ACME_EMAIL)
# Ver deploy/compose/.env.example
docker compose --profile memory --profile public up -d
```

Consola: `https://<tu-dominio>/admin/login` — rotar credencial `root` tras el wizard.

## Desde un checkout (sync / deploy)

Con variables en `.secrets/vps-ovh-test.env` (`VPS_TEST_HOST`, usuario, contraseñas):

```bash
make vps-sync              # rsync del repo al host
make vps-compose-deploy    # imágenes versionadas + compose en el VPS
# make vps-deploy          # bare host (no sustituye compose en :443 si usas Caddy público)
```

E2E contra URL pública:

```bash
make test-e2e-vps GRATIA_PUBLIC_URL=https://your-host.example.com
make functional-vps GRATIA_PUBLIC_URL=https://your-host.example.com
```

## Runbook interno (Guestbyte)

Hostname OVH, inventario, URLs de producción y guión UAT con datos reales de seed viven en la rama **`backup/private-strategy-plans-5786`**, carpeta `docs/private/ops/` (solo mantenedores; **visible si el repo GitHub es público** — ver `docs/private/README.md`).
