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

## Despliegue sugerido

Seguir [`deploy/bare/README.md`](../deploy/bare/README.md) y [`docs/PLAN_BARE_METAL_DEPLOY.md`](PLAN_BARE_METAL_DEPLOY.md): deps en Docker, API/worker bare o compose prod-like, TLS con dominio propio o Caddy en el host.

## Seguridad

- Rotar la contraseña si se expuso en un canal inseguro.
- Preferir clave SSH (`~/.ssh/authorized_keys`) y desactivar password auth cuando el acceso esté estable.
- No commitear `vps-ovh-test.env`.
