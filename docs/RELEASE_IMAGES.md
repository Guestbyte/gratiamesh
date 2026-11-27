# Images and semver version

An installation's version is the image tag, and that tag comes from a git tag `vX.Y.Z`.

## Current publish path (maintainer VPS)

**As of 2026-11-27**, versioned Hub tags for the compose/all **worker** image are
pushed **from the maintainer VPS**, not from GitHub Actions:

```bash
make vps-compose-deploy    # builds gratiamesh-worker:$VERSION on the VPS
make vps-hub-push-worker   # tags + pushes guestbyte/gratiamesh:worker-$VERSION and :worker
```

The VPS already has `docker login` as `guestbyte`. Script: `scripts/vps-hub-push-worker.sh`.

`.github/workflows/docker-publish.yml` still exists but has been failing (jobs exit in seconds / no usable runner). Do not treat a green Hub publish as automatic on `main` until that workflow is fixed. Optional `:api-X.Y.Z` still needs a separate api build if required.

## What each push to `main` was designed to publish

The `.github/workflows/docker-publish.yml` workflow runs when `Dockerfile`, `gratia-backend/`, `gratia-frontend/`, `scripts/next-semver.sh`, or the workflow itself changes. `scripts/next-semver.sh plan` reads commits since the last `vX.Y.Z` tag:

| Commit | Bump | Example |
|--------|------|---------|
| `feat:` or `feat(scope):` | minor (evolutivo) | `0.16.17` → `0.17.0` |
| `fix:` or `fix(scope):` | patch (bugfix) | `0.17.0` → `0.17.1` |
| `type!:` or body `BREAKING CHANGE:` | major | see **v1 gate** below |
| `docs`, `chore`, `refactor`, `perf`, `test`, `ci` | none | no new tag |

If both `feat` and `fix` appear in the same range, minor wins. Major wins over both.

**v1 gate:** do not publish `1.0.0` (or any `≥1.0.0`) without explicit maintainer permission. `scripts/next-semver.sh` refuses `0.x → 1.0.0` unless `FORCE_V1=1`. Agents must stop and ask; never assume. Agent rule: `.cursor/rules/version-bump.mdc`.

With no `vX.Y.Z` tag in the repo, the first build publishes the current `VERSION` file contents (today `0.2.0`) and creates `v0.2.0`. It does not walk full history: doing so would bump the first release from old commits.

## Tags

| Where | Form | When it moves |
|-------|--------|-----------------|
| Git | `vX.Y.Z` | Only on a release. Points at the product commit, not the `chore(release)` commit. |
| Docker Hub | `guestbyte/gratiamesh:api-X.Y.Z` and `:worker-X.Y.Z` | Same release. Without the `v` prefix. |
| Docker Hub | `:sandbox-operator-X.Y.Z`, `:mcp-go-X.Y.Z` | Compose MCP operator and Go runner (sandboxes `runtime_language=go`). |
| Docker Hub | `:api`, `:worker`, `:sandbox-operator`, `:mcp-go` | Moving channel on every build that touches backend/frontend/workflow. |
| Docker Hub | `:worker-amd64` and `:worker-arm64` | Single-architecture slices. Manifest `:worker` and `:worker-X.Y.Z` combine them. Not versions. |

Tags `api-<sha>` and `worker-<sha>` are not published. The commit is embedded in the binary (`/api/v1/version`) and in the git tag. Each publish removes leftover tags of that kind on the Hub. `api-amd64` and `api-arm64` are leftovers from an old build. The API image is already published multi-arch under `:api` and `:api-X.Y.Z`.

The binary carries `Version`, `Commit`, and `BuildDate` via `-ldflags`. `GET /api/v1/version` and `GET /api/v1/footer/status` read that value. `GRATIA_VERSION` and `APP_VERSION` can still override it. The console shows `vX.Y.Z` in the header (next to the `v2` pill, which is the UI generation) and in the footer; login shows `vX.Y.Z · <short sha>`. The footer title includes the commit.

## Pin an environment

```bash
GRATIA_API_IMAGE=docker.io/guestbyte/gratiamesh:api-0.2.1
GRATIA_WORKER_IMAGE=docker.io/guestbyte/gratiamesh:worker-0.2.1
```

Both images of the same release share the number. `:api` and `:worker` advance with `main` even when the push is not a release (a `refactor` touching the backend publishes a new image under the moving channel and does not move `api-0.2.0`).

## What the workflow writes besides images

On a release, before tagging:

1. Inserts `## [X.Y.Z] - date` in `CHANGELOG.md`, before `## [Unreleased]`, with `feat` / `fix` / breaking items in that range. Notes already under Unreleased stay.
2. Updates `VERSION`.
3. Commits `chore(release): X.Y.Z [skip ci]` and pushes to `main`.
4. Creates annotated tag `vX.Y.Z` on the SHA of the push that triggered the build.

That commit does not re-trigger the workflow: it only touches `VERSION` and `CHANGELOG.md`, outside watched paths, and includes `[skip ci]`. If branch protection rejects the token push, the image build still runs. In that case grant `github-actions[bot]` push to `main` and tags; otherwise the next push without a tag would try to publish the same `VERSION` again.

## Local

`make build-binaries` injects `<VERSION>-<short sha>` (see `docs/RELEASE_BINARIES.md`). `make docker-build-api` and `make docker-build-worker` inject the file `VERSION`, full SHA, and date into local `gratiamesh-api` / `gratiamesh-worker` images, not Docker Hub.