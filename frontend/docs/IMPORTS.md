# Imports y TypeScript

## Path aliases

El proyecto usa **TypeScript estricto** (`astro/tsconfigs/strict`) y aliases en `tsconfig.json` y en Vite para evitar imports relativos profundos.

| Alias           | Resuelve a   | Ejemplo                          |
|-----------------|-------------|-----------------------------------|
| `@/*`           | `src/*`     | `import X from "@/lib/api"`       |
| `@components/*` | `src/components/*` | `import B from "@components/Button.astro"` |
| `@layouts/*`    | `src/layouts/*`   | `import BaseLayout from "@layouts/BaseLayout.astro"` |
| `@lib/*`        | `src/lib/*`       | `import { fetchHealth } from "@lib/api"` |
| `@pages/*`      | `src/pages/*`     | (uso interno si se importan páginas) |
| `@styles/*`     | `src/styles/*`    | `import "@/styles/global.css"`    |

Los mismos aliases están configurados en `astro.config.mjs` (Vite `resolve.alias`) para que el bundler los resuelva en build y dev.
