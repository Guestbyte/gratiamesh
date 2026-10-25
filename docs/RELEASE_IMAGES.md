# Imágenes y versión semver

La versión de una instalación es la tag de la imagen, y esa tag sale de un tag git `vX.Y.Z`.

## Qué publica cada push a `main`

El workflow `.github/workflows/docker-publish.yml` corre cuando cambia el `Dockerfile`, `gratia-backend/`, `gratia-frontend/`, `scripts/next-semver.sh` o el propio workflow. `scripts/next-semver.sh plan` lee los commits desde el último tag `vX.Y.Z`:

| Commit | Bump | Ejemplo |
|--------|------|---------|
| `feat:` o `feat(scope):` | minor | `0.2.0` → `0.3.0` |
| `fix:` o `fix(scope):` | patch | `0.2.0` → `0.2.1` |
| `type!:` o cuerpo `BREAKING CHANGE:` | major | `0.2.1` → `1.0.0` |
| `docs`, `chore`, `refactor`, `perf`, `test`, `ci` | ninguno | no hay tag nuevo |

Si en el mismo rango hay un `feat` y un `fix`, gana el minor. El major gana a los dos.

Sin ningún tag `vX.Y.Z` en el repo, el primer build publica el contenido actual de `VERSION` (hoy `0.2.0`) y crea `v0.2.0`. No recorre todo el historial: si lo hiciera, el primer release saltaría de versión por commits antiguos.

## Tags

| Dónde | Forma | Cuándo se mueve |
|-------|--------|-----------------|
| Git | `vX.Y.Z` | Solo en un release. Apunta al commit de producto, no al commit `chore(release)`. |
| Docker Hub | `guestbyte/gratiamesh:api-X.Y.Z` y `:worker-X.Y.Z` | El mismo release. Sin el prefijo `v`. |
| Docker Hub | `:sandbox-operator-X.Y.Z`, `:mcp-go-X.Y.Z` | Compose MCP operator y runner Go (sandboxes `runtime_language=go`). |
| Docker Hub | `:api`, `:worker`, `:sandbox-operator`, `:mcp-go` | Canal móvil en cada build que toque backend/frontend/workflow. |
| Docker Hub | `:worker-amd64` y `:worker-arm64` | Piezas de una sola arquitectura. El manifiesto `:worker` y `:worker-X.Y.Z` las junta. No son versiones. |

No se publican tags `api-<sha>` ni `worker-<sha>`. El commit va dentro del binario (`/api/v1/version`) y en el tag git. Cada publicación borra las tags de ese tipo que hayan quedado en el Hub. `api-amd64` y `api-arm64` son restos de un build antiguo. La imagen de API se publica ya multi-arch bajo `:api` y `:api-X.Y.Z`.

El binario lleva `Version`, `Commit` y `BuildDate` por `-ldflags`. `GET /api/v1/version` y `GET /api/v1/footer/status` leen ese valor. `GRATIA_VERSION` y `APP_VERSION` siguen pudiendo pisarlo. La consola muestra `vX.Y.Z` en la cabecera (al lado de la pastilla `v2`, que es la generación de la UI) y en el footer; el login muestra `vX.Y.Z · <sha corto>`. El título del footer incluye el commit.

## Fijar un entorno

```bash
GRATIA_API_IMAGE=docker.io/guestbyte/gratiamesh:api-0.2.1
GRATIA_WORKER_IMAGE=docker.io/guestbyte/gratiamesh:worker-0.2.1
```

Las dos imágenes del mismo release comparten el número. `:api` y `:worker` avanzan con `main` aunque el push no sea un release (un `refactor` que toca el backend publica imagen nueva bajo el canal móvil, y no mueve `api-0.2.0`).

## Qué escribe el workflow además de las imágenes

En un release, antes de etiquetar:

1. Inserta `## [X.Y.Z] - fecha` en `CHANGELOG.md`, delante de `## [Unreleased]`, con los asuntos `feat` / `fix` / breaking de ese rango. Las notas ya escritas bajo Unreleased se quedan.
2. Actualiza `VERSION`.
3. Hace commit `chore(release): X.Y.Z [skip ci]` y lo empuja a `main`.
4. Crea el tag anotado `vX.Y.Z` sobre el SHA del push que disparó el build.

Ese commit no vuelve a disparar el workflow: solo toca `VERSION` y `CHANGELOG.md`, fuera de los paths, y lleva `[skip ci]`. Si la protección de rama rechaza el push del token, el build de la imagen sigue. En ese caso hay que dar a `github-actions[bot]` permiso de push a `main` y de tags; si no, el siguiente push sin tag volvería a intentar publicar el mismo `VERSION`.

## Local

`make build-binaries` inyecta `<VERSION>-<sha corto>` (ver `docs/RELEASE_BINARIES.md`). `make docker-build-api` y `make docker-build-worker` inyectan el `VERSION` del fichero, el SHA completo y la fecha, en imágenes locales `gratiamesh-api` / `gratiamesh-worker`, no en Docker Hub.
