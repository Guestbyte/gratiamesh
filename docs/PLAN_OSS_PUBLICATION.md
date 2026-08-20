# Plan de publicación OSS-first — separación público/privado

> **Estado:** planificado (grill GTM 2026-08-20)
> **Estrategia:** [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §9.1
> **Remote:** `https://github.com/Guestbyte/gratiamesh` (rama `main`)

---

## 1. Objetivo y alcance

Publicar el repo para **uso público** con preparación mínima, manteniendo la estrategia comercial y los planes de cliente **fuera del repo público**, y sin anunciar nada todavía ("publicar en silencio").

**En alcance:**
- Higiene de historia de git (ZIPs + docs privados fuera de TODO el historial).
- Separación de contenido público/privado vía carpeta no trackeada en `.gitignore`.
- Roadmap público resumido sin fechas ni pricing.
- Ajuste de referencias cruzadas en docs públicos.

**Fuera de alcance (diferido explícitamente, opción 1):**
- CI público (`make test` / `make lint` / imagen Docker en GitHub Actions).
- Labels `software` / `services` en backlog.
- Release semver formal con notas de producto.
- Anuncio público / changelog.

---

## 2. Contexto verificado (hallazgos 2026-08-20)

| Hallazgo | Dato | Implicación |
|----------|------|-------------|
| Remote | `https://github.com/Guestbyte/gratiamesh` | 404 sin auth → **privado o inexistente**: sin exposición pública actual |
| `.git` | 448 MB | Inflado por 2 ZIPs de mockups en historia |
| ZIPs en historia | `stitch_gratiamesh_unified_ai_runtime*.zip` (5,7 MB binarios) desde `205f35f6` (mayo 2026) | Sin secretos dentro (solo `code.html` + `screen.png`), pero inflan historia y son basura para un repo público |
| Docs a privatizar | 30 archivos trackeados | Contienen estrategia comercial (pricing, ICP negativo), planes de cliente real (Murcia) y roadmap interno |
| Docs públicos con refs rotas | `README.md`, `AGENTS.md`, `presets/enterprise/README.md`, `docs/OPEN_SOURCE_STRATEGY.md` | Hay que ajustar referencias al mover los privados |
| Herramientas purga | Sin `git-filter-repo` ni `bfg` instalados | Instalar `git-filter-repo` o usar `git filter-branch` |
| `roo_task_*.md` en root | No trackeados | No se publican — sin acción |

---

## 3. Decisión estratégica (grill GTM 2026-08-20)

**Opción 1 — preparación mínima + publicar en silencio.**

**Motivos:**
- El foco GTM del trimestre es la **investigación de mercado** (entrevistas, competitive wedge, design partner), no la máquina comercial. El OSS-first es **preparación en paralelo**, no el objetivo.
- Un checklist OSS completo (CI público, releases, labels) es un proyecto en sí que **roba tiempo al foco** por inercia: un CI roto o un release mal hecho obligan a dejar la investigación para arreglar el repo.
- La **higiene es irreversible y barata ahora, cara después**: GitHub no olvida la historia ni despublica docs filtrados. El CI y los releases se pueden añadir en cualquier momento; la historia de git y la fuga de docs comerciales no.
- El repo ya está en GitHub; publicarlo con higiene es casi gratis.

**Consecuencia:** los ítems 3, 4 y 5 del checklist §9 quedan **diferidos** hasta que la investigación valide el mensaje.

---

## 4. Fases

### Fase 0 — Snapshot y estado limpio

**Acciones:**
1. Commit del estado actual: las decisiones del grill (PLAN_USE_CASES §5 UC-07, OPEN_SOURCE_STRATEGY §9.1) están **sin commitear** — commit convencional `docs:` antes de tocar nada.
2. Confirmar con el usuario: estado del repo remoto (privado existente vs a crear), colaboradores, autorización de Murcia.

**Motivo:** empezar sobre un árbol limpio evita mezclar la purga de historia con cambios sin commitear — `git filter-repo` reescribe commits y un working tree sucio complica la verificación. El estado del remote condiciona si hay ventana para reescribir historia sin romper a colaboradores.

---

### Fase 1 — Purga de historia (solo local, antes de forzar push)

**Acciones:**
3. Instalar `git-filter-repo` (`pip install git-filter-repo`; fallback `git filter-branch`).
4. Purgar de **toda** la historia:
   - Los 2 ZIPs de mockups (`stitch_gratiamesh_unified_ai_runtime*.zip`).
   - Los 30 archivos privados (ver §5): **no pueden vivir en historia** si se van a una carpeta no trackeada.
5. Compactar: `git reflog expire --expire=now --all && git gc --prune=now --aggressive` → `.git` de 448 MB a decenas de MB.
6. **Parada de control:** `git log --all --oneline` para confirmar que no queda rastro de ZIPs ni docs privados.

**Motivo:** mover archivos a una carpeta no trackeada **no los borra de la historia** — cualquier clon los recupera con `git log`. Como el repo aún no es público, hay ventana para purgarlos sin coste. Es la única fase **irreversible** del plan y debe ejecutarse antes de cualquier push forzado. Los ZIPs además inflan el repo a 448 MB innecesarios para un público que no necesita mockups de diseño.

**Riesgo:** pérdida de historia de los docs privados (asumido — su contenido vive en disco en la carpeta privada; si se necesita historial, se conserva un bundle local aparte).

---

### Fase 2 — Separación público/privado

**Acciones:**
7. Crear carpeta privada no trackeada (`docs/private/`) + entrada en `.gitignore`.
8. `git rm --cached` de los 30 archivos (se quedan en disco, se mueven a `docs/private/`).
9. Crear **roadmap público resumido** (`PUBLIC_ROADMAP.md`): roadmap #1–#14 sin fechas ni pricing.
10. Ajustar referencias en docs públicos:
    - **Hallazgo de ejecución (2026-08-20):** el plan inicial asumía 4 docs, pero **16 docs públicos** tenían **24 enlaces Markdown rotos** a privados (mayoría a `TODO.md` → ahora `PUBLIC_ROADMAP.md`). Las demás menciones son texto plano sin link (no rompen nada). Se corrigieron mecánicamente con rutas relativas y 3 corrupciones de sed reparadas a mano.
    - `README.md` (líneas 59–67): quitar/reemplazar links a docs privados.
    - `AGENTS.md` (líneas 18, 91–92, 454): apuntar a `docs/private/…` (AGENTS.md es para agentes locales — el folder privado existe en disco).
    - `presets/enterprise/README.md` (línea 3): quitar link a PLAN_USE_CASES.
    - `docs/OPEN_SOURCE_STRATEGY.md` (líneas 9, 21, 117, 177–179): desvincular de privados.
11. Verificar higiene: `git ls-files | grep -iE "zip|secret|password|\.env"` → solo `.env.example` y `.secrets/*.example`.
12. Commit `chore(oss): separate public narrative from private strategy`.

**Motivo:** el repo público debe contener **solo narrativa + código** (§9.1): la estrategia comercial (pricing, scorecards, ICP negativo), los planes de cliente (Murcia) y el roadmap interno no aportan señal OSS y exponen información antes de que la investigación valide el mensaje. Mantener los archivos en disco (no borrarlos) conserva el conocimiento para el trabajo diario; la carpeta no trackeada los deja fuera del repo público sin perderlos. Las referencias se ajustan para que el repo público no tenga links rotos ni fuga de nombres de archivos privados.

---

### Fase 3 — Publicación en silencio

**Acciones:**
13. **Acción del usuario** (sin auth de agente): asegurar el repo remoto (crear o hacer público `Guestbyte/gratiamesh`).
14. `git push --force origin main` (historia reescrita; avisar si hay colaboradores que deban re-clonar).
15. Verificación post-push: clon fresco en `/tmp`, comprobar sin ZIPs, sin docs privados, `make test` no afectado (no toca docs).

**Motivo:** publicar "en silencio" significa que el repo queda accesible para `git clone`/consumo OSS **sin anuncio ni promesas** — coherente con la opción 1 (preparación mínima) y con el foco en investigación: el repo es un vehículo, no la campaña. El push forzado es necesario porque la Fase 1 reescribió la historia; el clon fresco verifica que la separación funciona desde la perspectiva de un tercero, que es exactamente la que importa.

---

## 5. Archivos a privatizar (30)

| Archivo | Contenido sensible |
|---------|--------------------|
| `docs/informe-go-to-market-gratiamesh-paridad-sofia.md` | 120 cuentas ABM, 600 contactos, precios, scorecards por avatar |
| `docs/PRODUCT_STRATEGY.md` | North star, ICP negativo, pilares |
| `docs/PLAN_USE_CASES.md` | Wedge, competitive wedge, packs de servicio |
| `docs/PLAN_MURCIA_AGENT_TOOLS.md` | Cliente real (ayuntamiento), despliegue, roadmap Fase 1–2 |
| `TODO.md` | Roadmap completo P0–P3 + índice de planes |
| `docs/TODO_DEFERRED.md` | Backlog largo plazo (tools, sandbox, marketplace) |
| `docs/TODO_INVESTIGATIONS/*` (25) | Investigaciones estratégicas (gobernanza, agentic, pricing) |

---

## 6. Matriz de trabajo (AGENTS.md §14)

| Ítem | Complejidad / ~LOC / riesgo / superficie / verificación |
|------|---------------------------------------------------------|
| Fase 0 · commit estado actual | `S` / ~0 LOC / bajo / raíz + `docs/` / `git status` limpio |
| Fase 1 · purga historia (ZIPs + 30 docs) | `M` / ~0 LOC / **alto** (irreversible) / git history / `git log --all` sin rastro + clon fresco |
| Fase 1 · compactación `.git` | `S` / ~0 LOC / bajo / `.git` / `du -sh .git` < 100 MB |
| Fase 2 · carpeta privada + gitignore | `S` / ~10 LOC / bajo / `.gitignore` / `git status` sin archivos privados |
| Fase 2 · roadmap público resumido | `S` / ~50 LOC docs / bajo / raíz `PUBLIC_ROADMAP.md` / revisión |
| Fase 2 · ajuste referencias (4 docs) | `S` / ~30 LOC / bajo / README, AGENTS, presets, OPEN_SOURCE_STRATEGY / `grep -rn "PLAN_\|PRODUCT_STRATEGY\|informe-gtm"` sin rotos |
| Fase 2 · verificación higiene | `S` / ~0 LOC / bajo / `git ls-files` / grep secreto vacío |
| Fase 3 · push force + verificación | `S` / ~0 LOC / **alto** (remoto) / remote `main` / clon fresco + `make test` |

---

## 7. Decisiones pendientes del usuario

1. **Purga total de los 30 docs de historia** — ¿sí (recomendado) o solo ZIPs?
2. **Estado del remote** — ¿existe privado ya, hay que crearlo? ¿Colaboradores?
3. **Nombre de carpeta privada** — `docs/private/` propuesto.
4. **Autorización Murcia** — ¿se menciona como "caso sector público" anonimizado o se omite del todo?

---

## 8. Referencias

- [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §9.1 — decisión separación público/privado
- `PLAN_USE_CASES.md` §5 — UC-07 (caso Murcia, en `docs/private/`, privado)
- [README.md](../README.md), [AGENTS.md](../AGENTS.md) — docs públicos con referencias a ajustar