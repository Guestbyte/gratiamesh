# Documentación interna (fuera del clon OSS)

Estrategia comercial, backlog detallado, GTM, investigaciones y runbooks con hostnames reales **no** viven en el árbol público de `main` (carpeta `docs/private/` gitignored).

## Repositorio privado recomendado

| Repo | Visibilidad | Contenido |
|------|-------------|-----------|
| [Guestbyte/gratiamesh](https://github.com/Guestbyte/gratiamesh) | Público (OSS) | Código, `docs/PLAN_*` técnicos, `PUBLIC_ROADMAP.md` |
| **`Guestbyte/gratiamesh-internal`** | **Privado** | `TODO.md`, `PRODUCT_STRATEGY`, informe GTM, `ops/`, etc. |

## Crear y publicar `gratiamesh-internal`

Desde este monorepo (con acceso a GitHub que pueda crear repos privados):

```bash
chmod +x scripts/bootstrap-gratiamesh-internal.sh scripts/sync-to-gratiamesh-internal.sh
./scripts/bootstrap-gratiamesh-internal.sh
```

Si el agente/CI no tiene permiso `createRepository`, crea el repo vacío **Private** en GitHub (`Guestbyte/gratiamesh-internal`) y ejecuta:

```bash
./scripts/bootstrap-gratiamesh-internal.sh
git -C gratiamesh-internal remote add origin git@github.com:Guestbyte/gratiamesh-internal.git
git -C gratiamesh-internal push -u origin main
```

## Actualizar tras cambios en la rama backup

```bash
./scripts/sync-to-gratiamesh-internal.sh
cd gratiamesh-internal && git commit -am "docs: sync from gratiamesh" && git push
```

Fuente por defecto: `origin/backup/private-strategy-plans-5786`.

## Rama `backup/*` en gratiamesh

Históricamente se usó `backup/private-strategy-plans-5786` como copia en el mismo remoto. En un **repo público**, esa rama **no** es privada. Tras migrar a `gratiamesh-internal`, usar el repo privado como fuente de verdad y valorar borrar la rama backup del remoto público.
