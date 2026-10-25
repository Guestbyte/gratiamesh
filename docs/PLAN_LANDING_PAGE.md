# Plan — Landing page de GratiaMesh (GitHub Pages)

> **Estado:** plan aprobado → siguiente paso: implementación.
> **Objetivo:** divulgar y comunicar el *producto* GratiaMesh con una **SPA de 1 página** hospedada en **GitHub Pages**.
> **Fuentes internas:** `docs/brand/BRAND_GRATI.md` (mascota) · `docs/brand-colors-gratia-mesh.md` (paleta Deep Mesh & Core Glow) · `gratia-frontend/src/lib/gratia-v2-theme.css` (tema *Silk Moth* `--g2-*`) · `docs/OPEN_SOURCE_STRATEGY.md` (posicionamiento) · `docs/EDUCATION_QUICKSTART.md` · `deploy/bare/README.md` (quickstart actual) · `PUBLIC_ROADMAP.md` · `STATUS.md`.
> **Skill usada en investigación:** `frontend-design` (dirección estética, anti-"AI slop") + búsqueda web de best practices para landing pages de developer tools / OSS (2026).

> **Nota de idioma (decisión validada):** el contenido de la página (copy, secciones, CTA) va **en inglés** — idioma por defecto del sitio ya que el público OSS es global y el technical-buyer evalúa mejor en EN. Este documento de plan mantiene el metadato y explicaciones en español (idioma de comunicación del repo), pero **todo copy de producción será EN-first**, con ES como idioma alternativo opcional (toggle), nunca al revés.

---

## 1. Objetivo y alcance

| Aspecto | Decisión |
|---------|----------|
| Propósito | Página única de producto: qué es GratiaMesh, para quién es, cómo empezar (self-host) |
| Audiencia primaria | Equipos técnicos + coordinadores IT de **educación, ONG y PYME** (segmento prioritario del modelo Open Max) |
| Audiencia secundaria | Integradores/partners que venden servicios sobre el binario |
| Formato | **1 página** (`index.html`), SPA estática, sin build system obligatorio (HTML+CSS+JS vanilla) |
| Idiomas | **EN por defecto** + ES con toggle JS en la misma página (`?lang=` + `localStorage`) |
| Hosting | GitHub Pages: `guestbyte.github.io/gratiamesh/` (proyect page) vía GitHub Action |
| Dominio custom | **`gratiamesh.com`** — ver [`PLAN_GRATIAMESH_COM.md`](PLAN_GRATIAMESH_COM.md) (landing en `/` vía Caddy + CTA Demo → `/admin/login`) |
| Fuera de alcance | Blog, docs de producto, pricing de servicios (la landing enlaza al repo, no duplica) |

**Métrica de éxito inicial (no vanity):** CTA hacia GitHub repo / quickstart; Lighthouse ≥ 95 en Performance, Accessibility, SEO; cero JS frameworks.

---

## 2. Hallazgos de la investigación (best practices aplicables)

De la investigación (Martians/AppSignal +14% activación, Orbix hero SaaS 2026, "8 sections of a developer-tools site", OSSInsight trust signals, Flowout):

1. **Hero que nombra el producto y el resultado, no la categoría.** "Observabilidad moderna" no dice nada; "un gateway para tus modelos + RAG con citas en tu PostgreSQL" sí. Test de 5 segundos: un extraño debe poder decir qué es y para quién.
2. **Máximo 2 CTA en el hero, con jerarquía clara.** Primario matching al readiness del visitante técnico (self-host: "Despliega en 30 min" → quickstart), secundario ("GitHub" → repo). Nunca tres compitiendo.
3. **El desarrollador compra con las manos:** un bloque de código real copiable arriba vale más que tres feature cards.
4. **Workflow, no grid de features:** mostrar el trabajo hecho en secuencia (conectar → tejer → responder).
5. **Prueba honesta, no stats inventados:** sin "10x faster". La prueba en OSS = badges de repo (stars, commits, licencia), stack declarado y código visible. Números redondos no ganados matan credibilidad.
6. **CTA fricción-matched:** a visitante frío no se le pide "Book a demo"; se le ofrece quickstart gratuito. La oferta de servicios va en el footer/CTA final como camino opcional, no como gate.
7. **Objeciones manejadas donde aparecen:** seguridad/datos en su infraestructura, hardware, modelos locales → sección de principios + FAQ.
8. **Prueba social real o sustancia:** no logo wall vacío; en OSS el "social proof" es la salud del repo + presets + roadmap vivo.
9. **Momentum visible:** changelog/roadmap enlazado (el repo ya publica `PUBLIC_ROADMAP.md` y `STATUS.md`).
10. **Repetición del CTA** a lo largo de la página (hero, tras workflow, final) sin redundancia visual.
11. **Sin badges de contadores tipo stars en v1:** el research recomienda prueba honesta; un badge vacío ("★ 0") daña. Se usan chips de *hechos* (licencia, stack, self-host) — no pueden estar vacíos y responden objeciones (§12).

**Adaptación a GratiaMesh:** el segmento prioritario (educación/ONG/PYME) añade una capa que el dev-tool puro no tiene: el decisor valora **soberanía de datos, coste y gobernanza pedagógica** tanto como el código. Por eso la landing equilibra: código/quickstart (técnicos) + principios/casos de uso (no-técnicos), con la mascota Grati como hilo emocional (marca cálida, no "enterprise frío").

---

## 3. Estrategia de contenido

### 3.1 Mensaje único (one-liner)

> **ES:** GratiaMesh — la plataforma open source que conecta tu conocimiento con la IA y te deja el control.
> **EN:** GratiaMesh — the open-source platform that connects your knowledge to AI and keeps you in control.

**Iteración Jobs-first (2026-09-17):** el one-liner ya es *experience-first* ("te deja el control", no "es un gateway"). Se mantiene; la landing aplica el principio de [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §0.5: **la tecnología aparece como garantía de la experiencia, nunca como tesis**. El H1 actual ("Connect your knowledge. Govern your AI.") es la experiencia; la sección "Open stack" es la garantía al pie. No se invierte ese orden.

### 3.2 Pilares de mensaje (derivados de OPEN_SOURCE_STRATEGY.md)

| # | Pilar | Evidencia en repo |
|---|-------|-------------------|
| 1 | **Gateway LLM multi-proveedor** — Bifrost OSS, OpenAI-compatible (`/v1/responses`, `/v1/chat/completions`), 20+ providers, modelos locales incluidos | `handlers/`, Bifrost passthrough |
| 2 | **RAG híbrido trazable** — pgvector + pg_trgm + RRF en una sola query PostgreSQL; citas, reindex por documento | `internal/retrieval`, `vectorrepo` |
| 3 | **Agentes con guardrails** — eino graphs, cuotas por usuario/aula, allowlists, presets educativos listos | `internal/agents`, `presets/education/` |
| 4 | **Soberanía + FinOps** — un solo PostgreSQL 18 (datos+vectores+cola), self-host, atribución de coste por agente | migraciones, `usage_log`, Prometheus |
| 5 | **Evaluación con tus datos** — datasets, suites, judges y runs sobre los agentes reales de la plataforma; baseline y gates antes de publicar | Operate eval · [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) · copy: [`GTM_POSITIONING.md`](GTM_POSITIONING.md) |

### 3.3 Tono de voz

- **Cálido-técnico**: preciso con lo técnico, humano con lo social. Inspiración "franciscana" de Grati: humilde, útil, sin humo.
- Copys cortos, verbos activos, sin buzzwords ("revolucionario", "game-changer" prohibidos).
- **Inglés de producto nativo** con español de calidad equivalente (no traducción literal). La tierra de la landing es EN; ES solo como toggle.
- Grati nunca amenaza ni vende agresivamente: **teje y entrega**.

### 3.5 Leads de sección (experience-first)

Añadido en la iteración Jobs-first (2026-09-17). Cada sección principal lleva **una línea de lead** que expresa la *experiencia* que esa sección demuestra, en lugar de entrar directo a features. Los leads son una oración en voz activa con la persona como sujeto ("Tú puedes…", "Your data stays…"), la tecnología como medio, nunca como sujeto.

| Sección | Lead EN (fuente de verdad) | Lead ES |
|---------|----------------------------|---------|
| Why | "You don't adopt a platform to use a gateway. You adopt it to get grounded answers, controlled spend and guarded agents — on infrastructure that is yours." | "No adoptas una plataforma por usar un gateway. La adoptas para tener respuestas fundamentadas, gasto controlado y agentes con guardrails — en tu propia infraestructura." |
| Who | "Three kinds of teams use GratiaMesh. Each one keeps the control where it belongs." | "Tres tipos de equipos usan GratiaMesh. Cada uno mantiene el control donde debe estar." |
| Principles | "Governance isn't a settings page. It's the difference between an AI you can defend and one you can't." | "La gobernanza no es una página de ajustes. Es la diferencia entre una IA que puedes defender y una que no." |
| FAQ lead | "Answers to the objections we hear before someone deploys." | "Respuestas a las objeciones que escuchamos antes de que alguien despliegue." |

**Regla:** en la landing implementada, los leads se insertan como `<p class="section-lead">` bajo cada `<h2 class="section-title">`, con `data-i18n` (ver §9).

### 3.6 Mapa de CTAs

| Posición | Primario | Secundario |
|----------|----------|------------|
| Hero | En **gratiamesh.com:** `Live demo` → `/admin/login` (ver `PLAN_GRATIAMESH_COM.md`). En Pages: Demo absoluto a producción. | `Get started in 30 minutes` → `#quickstart` · `View on GitHub` → repo |
| Tras Workflow | `Try the quickstart` (anchor `#quickstart`) | `Read the architecture` → `ARCHITECTURE.md` |
| CTA final | `Start weaving` → GitHub repo | `Read the roadmap` → `PUBLIC_ROADMAP.md` |
| Footer | GitHub · Docs · Roadmap · Apache-2.0 license | — |

> **Nota de enlaces:** al servirse bajo `/gratiamesh/`, todos los enlaces internos a docs deben ser **relativos** (`docs/...`), no absolutos. Los anchors (`#quickstart`) funcionan en la misma página.

---

## 4. Arquitectura de la página (1 sola página, 10 secciones)

Orden optimizado para el funnels técnico + no-técnico (research §2):

| # | Sección (ES / EN) | Job to do | Componente visual clave |
|---|-------------------|-----------|------------------------|
| 1 | **Hero** / Hero | Qué es + para quién + trust en 5 s | Logo SVG Grati + H1 + 2 CTA + chips de trust + **captura UI `build/agents` + Grati greet** |
| 2 | **Trust strip** | Prueba sin scroll: Apache-2.0, PostgreSQL 18, OpenAI-compatible, self-host | Fila de badges estáticos |
| 3 | **Pilares** / Why GratiaMesh | Los 4 pilares del §3.2 con icono SVG inline | Grid 2×2 de cards |
| 4 | **Cómo funciona** / How it works | Workflow en 3 pasos (conectar → tejer → responder) + **captura real de UI Console** (modo claro, datos demo) | Ruta de hilo SVG + poses de Grati (`weave`, `thinking`, `guide`) + screenshot `/admin` |
| 5 | **Quickstart** / Get started | Código real copiable (research §2.3) | Terminal falsa con botón copy |
| 6 | **Para quién** / Who it's for | 3 audiencias con caso de uso concreto (Educación, ONG, PYME/equipos) | 3 cards con Grati en distintas poses |
| 7 | **Gobernanza** / Principles | 6 mini-tarjetas de principios éticos (soberanía, guardrails, IA≠juicio, anti-lock-in, auditoría, cuotas) | Grid compacto |
| 8 | **Stack abierto** / Open stack | Strip horizontal: PostgreSQL 18 · Bifrost · eino · Chi · Tika · Astro | Logos-texto sin logos de terceros |
| 9 | **FAQ** | 4–5 objeciones frecuentes (coste, hardware, modelos locales, seguridad, ¿por qué Go?) | Acordeón `<details>` nativo |
| 10 | **CTA final + footer** / Join | Cierre emocional con Grati + footer completo | Grati `greet` grande + footer |

**Longitud objetivo:** scroll ~5–6 pantallas. Sin carousel. Sin popups. Un solo `<h1>`.

---

## 5. Sistema visual — "Seda y Malla" (Silk & Mesh)

### 5.1 Dirección estética (skill frontend-design)

**Concepto:** *editorial cálido de papel y seda* — como una página de libro bien maquetada donde los hilos de Grati conectan las ideas. Marfil cálido + tinta tierra + acentos miel; textura de grano sutil; hilos SVG decorativos que cosen las secciones. **Nada de** gradientes morados, ni neón, ni dashboard-genérico.

- **Tipografía:** display **Fraunces** (serif editorial con carácter, variable) para H1/H2; cuerpo y UI **IBM Plex Sans** (ya es la fuente del producto → coherencia); código **IBM Plex Mono**. Auto-hospedadas (woff2 subset).
- **Espacio:** generoso; asimetría en el hero (texto 7 cols / Grati 5 cols); hilo decorativo diagonal cruzando el hero.
- **Movimiento:** una entrada escalonada en el hero (`animation-delay`), reveals suaves al scroll vía `IntersectionObserver` (vanilla), aleteo sutil de antenas en hover sobre Grati. **Todo respeta `prefers-reduced-motion`** (requisito de BRAND_GRATI.md §6.6).

### 5.2 Tokens (derivados del tema Silk Moth `--g2-*` + paleta de marca)

| Token | Light (default) | Dark | Uso |
|-------|-----------------|------|-----|
| `--bg` | `#F7F2E8` marfil | `#100D09` tinta | Canvas |
| `--surface` | `#FFFDF8` crema | `#17130E` | Cards |
| `--border` | `#D9CDBB` | `#3D3422` | Bordes |
| `--ink` | `#2B2418` | `#F5F2EC` | Texto principal |
| `--muted` | `#6A5943` | `#B4A68F` | Texto secundario |
| `--honey` | `#C08A32` | `#D9A94E` | Primario/CTA (miel) |
| `--honey-deep` | `#B98A2E` | `#E6C77F` | Hover / acento oscuro |
| `--moss` | `#4A7A3C` | `#8FB87C` | Éxito/verde musgo |
| `--earth` | `#5C4A36` | `#D4CBBB` | Contornos/antenas |
| `--paper-grain` | opacidad 0.03 | 0.05 | Textura de fondo |

Contraste verificado: `--honey` + tinta cálida ≥ 7:1 (mismos valores que usa la UI v2, ya auditados). Modo oscuro opcional con toggle (mismo mecanismo `localStorage` que la app).

### 5.3 Uso de la mascota Grati (reglas de BRAND_GRATI.md)

| Sección | Pose | Uso |
|---------|------|-----|
| Hero | `grati-greet.png` | Bienvenida, mirada al visitante |
| Workflow paso 1 | `grati-weave.png` | Conectando fuentes |
| Workflow paso 2 | `grati-thinking.png` | Procesando/tejiendo contexto |
| Workflow paso 3 | `grati-guide.png` | Entregando respuesta con citas |
| CTA final | `grati-greet.png` o `grati-rest.png` | Cierre amable |
| Favicon/OG | pack `docs/brand/favicon/` | Copiar tal cual |

**Prohibiciones aplicadas:** sin pose de ataque/horror, sin larva/capullo, iridiscencia solo como acento mínimo, y **nunca** en estados de error. Alt texts descriptivos en inglés ("Grati, the GratiaMesh mascot, greeting with open wings").

---

## 6. Componentes visuales (inventario)

| Componente | Descripción | Notas |
|------------|-------------|-------|
| `TopBar` | Sticky, translúcido con blur al scroll; logo SVG inline + **4 anchors internos** (Why, How it works, Quickstart, FAQ) + toggle ES/EN + toggle tema + CTA `Get started`. Enlace externo discreto `GitHub ›` en el extremo derecho (desktop) | Sin JS salvo toggles/copy |
| `Hero` | Badge pill (Apache-2.0 · open source), H1 display serif, subhead 1 frase, 2 CTAs, **captura de UI Console (`/admin/build/agents`) inclinada de fondo + Grati `greet` superpuesta en primer plano**, hilo SVG animado sutl | Entrada escalonada |
| `TrustChips` | Fila de 4-5 badges de **hechos** (no contadores): `Apache-2.0 license` · `Self-host · no cloud` · `PostgreSQL 18` · `OpenAI-compatible API` · `Local models supported`. Sin badge de stars en v1 (dependencia externa + señales vacías si <100); se añade un badge live en v1.1 con tracción real | Estático, sin imágenes externas |
| `PillarCard` | Icono SVG inline (trazado a mano, trazo 2px tinta) + título + 2 frases + enlace "→ detalle en docs" | Grid 2×2 |
| `WorkflowStep` | Número grande serif, mini-illustración Grati, texto; conectados por hilo SVG punteado que se dibuja al scroll (`stroke-dashoffset`) | Uno por paso |
| `Terminal` | Ventana estilo terminal con dot-headers, código con highlight manual mínimo, botón copy (`navigator.clipboard`) | El bloque más importante de la página |
| `AudienceCard` | Grati pose + título público + caso de uso en 3 líneas + enlace al preset/quidkstart correspondiente | 3 unidades |
| `ConsoleShot` | Captura real de la UI Console: **`/admin/build/agents`** tras `make seed` (modo claro, datos `dev-baseline.json`), dentro de un marco de navegador/hilo; ancla visual del producto | 1 pieza, hero-adjacent |
| `PrincipleChip` | Icono + título + 1 frase; grid 3×2 | Sin imágenes |
| `StackStrip` | Lista horizontal de tecnologías en Plex Mono con separadores de hilo | — |
| `FAQ` | `<details>/<summary>` nativo estilizado | Accesible sin JS |
| `FooterCTA` | Grati grande + frase de cierre + 2 botones | — |
| `SiteFooter` | Logo + columnas de enlaces (Producto/Recursos/Comunidad) + licencia + © | — |

### 6.1 Logo SVG (grati-icon inline)

Versión mínima de marca según BRAND_GRATI.md §6 (silueta polilla: dos lóbulos de ala, cuerpo oval, dos antenas plumosas):

```html
<svg viewBox="0 0 64 64" width="28" height="28" aria-hidden="true">
  <!-- body -->
  <ellipse cx="32" cy="38" rx="7" ry="16" fill="var(--earth)"/>
  <!-- left wing -->
  <path d="M27 26 C14 18 6 26 10 38 C13 47 22 50 27 46 Z" fill="var(--honey)" opacity="0.9"/>
  <!-- right wing -->
  <path d="M37 26 C50 18 58 26 54 38 C51 47 42 50 37 46 Z" fill="var(--honey)" opacity="0.9"/>
  <!-- antennae -->
  <path d="M29 22 C27 14 24 10 20 8" stroke="var(--earth)" stroke-width="2.5" fill="none" stroke-linecap="round"/>
  <path d="M35 22 C37 14 40 10 44 8" stroke="var(--earth)" stroke-width="2.5" fill="none" stroke-linecap="round"/>
</svg>
```

*Ajuste fino de curvas durante la implementación; la referencia de arte es `docs/brand/images/grati-favicon-source.png`.*

---

## 7. Copy propuesto (EN — fuente de verdad; ES equivalente en implementación)

> El contenido de la landing es **inglés por defecto**. El copy siguiente es EN-first; el ES es traducción para el toggle opcional.

### Hero
- **Badge:** `Apache-2.0 · open source · self-hosted`
- **H1:** `Connect your knowledge. Govern your AI.`
- **Sub:** `GratiaMesh is the open-source platform that connects your documents with LLMs: hybrid RAG with citations, agents with guardrails, and cost control — on your own infrastructure, on a single PostgreSQL.`
- **CTA primario:** `Get started in 30 minutes` · **Secundario:** `View on GitHub ↗`
- **Chips:** `Apache-2.0 license` · `PostgreSQL 18` · `OpenAI-compatible API` · `Local models supported` · `Self-host · no cloud`

### Pilares (títulos + 2 líneas)
1. **LLM gateway, no lock-in** — Route to OpenAI, Anthropic, Gemini, OpenRouter or local Ollama behind one OpenAI-compatible API. Switch providers without touching your code.
2. **Hybrid RAG with citations** — Vector (pgvector) + textual (pg_trgm) search fused with RRF. Every answer can cite the exact fragment it came from.
3. **Agents with guardrails** — Per-user and per-classroom quotas, tool allowlists, PostgreSQL memory, and ready-to-import education presets.
4. **Sovereignty & FinOps** — Data, vectors and queue in a single PostgreSQL 18 that is yours. Metrics, per-agent cost attribution and kill-switch included.

### Cómo funciona (3 pasos) / How it works
1. **Connect your sources** — Upload PDFs, sync Git, crawl the web, read RSS or connect SharePoint. Tika extracts, the chunker prepares.
2. **Weave the context** — Embeddings and a hybrid index build in your PostgreSQL. Reindex one document without touching the rest.
3. **Deliver answers with citations** — Streaming chat (SSE), OpenAI-compatible API and evaluable agents. The mesh is ready.

### Quickstart (terminal)
```bash
# compose DEV (recommended) — api + worker + postgres + bifrost + caddy
# prereqs: Docker Compose v2 · mkcert certs · /etc/hosts entries (see bare README)
make bare-compose-up          # first build 2–4 min (Air cold build)
make bare-restore             # optional: restore baseline seed
# → https://gratiamesh.local  # login root / root — change in production
```
Nota bajo la terminal: `~30 min to your first RAG chat after the stack is up · Docker Compose + ~4 GB RAM · first build 2–4 min`.

### Para quién / Who it's for
- **Education** — Tutors with mandatory citations, exam mode and per-student quotas. Ready presets: `tutor-with-citations`, `exam-mode`, `literacy-pack-es`.
- **NGOs & third sector** — Reports with source traceability and data that never leaves your server. Preset `ngo-transparency-pack`.
- **Teams & SMBs** — Your internal knowledge searchable by chat, without sending documents to any third-party cloud.

### Gobernanza (6 principios) / Principles
Data sovereignty · AI ≠ human judgment · Configurable guardrails · No provider lock-in · Exportable audit · Pedagogical quotas

### FAQ
1. **How much does it cost?** The software is Apache-2.0, free and complete. You can deploy it yourself; optional professional services (installation, support, training) exist.
2. **Do I need the cloud?** No. Everything runs on your infrastructure; models can be local (Ollama, vLLM) or the cloud you choose.
3. **What hardware do I need?** For the platform, Docker and ~4 GB RAM. Local models require their own hardware.
4. **Why Go and PostgreSQL?** A ~25 MB binary, embedded UI, no Redis or external queues: fewer pieces to operate, easier to audit.
5. **Is it production-ready?** The platform matures L1→L2: gateway, RAG, agents and evaluation work today (see `STATUS.md`); the public roadmap shows what's next.

### CTA final / Final CTA
- **H2:** `Knowledge is a gift. Weave yours.`
- **Texto:** `Clone, deploy and share. GratiaMesh belongs to whoever makes it work.`
- **Botones:** `Start with the quickstart` · `Contribute on GitHub ↗`

---

## 8. Assets y pipeline de optimización

Las ilustraciones de Grati en `docs/brand/images/` son 1402×1122 y pesan 1,3–1,8 MB cada una → **inaceptable para web**. Pipeline con ImageMagick (disponible):

```bash
# landing/assets/grati/*.webp — hero 900w, cards 480w
mkdir -p landing/assets/grati
for pose in greet weave thinking guide rest; do
  convert docs/brand/images/grati-${pose}.png -resize 900x \
          -quality 82 -strip landing/assets/grati/${pose}-900.webp
  convert docs/brand/images/grati-${pose}.png -resize 480x \
          -quality 82 -strip landing/assets/grati/${pose}-480.webp
done
# favicon: copiar pack existente
cp docs/brand/favicon/{favicon.ico,favicon-32x32.png,apple-touch-icon.png} landing/assets/
```

- Uso con `<picture>` + fallback PNG. Presupuesto total de página: **< 500 KB** (hero ~120 KB, 3 cards ~60 KB c/u, fuentes ~60 KB, CSS+JS ~40 KB).
- **OG image:** generar 1200×630 desde `grati-greet.png` (recorte con margen, texto mínimo) — pendiente de arte (misma pose `fly`/`greet` que recomienda BRAND_GRATI §7 para redes).
- **Captura de UI Console (`ConsoleShot`):** durante la implementación, levantar `make bare-compose-up` + `make seed` (fixture `dev-baseline.json`), loguearse en `/admin` modo claro y capturar **`/admin/build/agents`** (vista de lista de agentes con avatares — la más storytelling-friendly; webhook `poc-python`, `murcia-tourism` visible) con Playwright viewport ~1440×900. Optimizar a WebP (≤ 150 KB) → `landing/assets/ui-console.webp`. Se usa con `<picture>` igual que las ilustraciones. *(Requiere datos demo — seed; ver §12.5.)*

---

## 9. Implementación técnica

| Aspecto | Decisión |
|---------|----------|
| Estructura | `landing/` en la raíz del repo: `index.html`, `styles.css`, `landing.js`, `assets/` |
| Stack | HTML5 + CSS moderno (custom properties, grid) + JS vanilla ~150 líneas (toggle idioma/tema, copy, IntersectionObserver, badge stars) |
| i18n | Diccionario ES/EN en `<script type="application/json">` + `data-i18n` en nodos; toggle actualiza `<html lang>`, URL `?lang=` y `localStorage` |
| Fuentes | IBM Plex Sans + Fraunces auto-hospedadas (woff2 subset, `font-display: swap`) |
| SEO | `<title>`, meta description, Open Graph + Twitter card, `canonical`, sitemap mini, JSON-LD `SoftwareApplication` con `license: Apache-2.0` |
| Accesibilidad | landmarks (`header/main/footer/nav`), skip-link, focus visible, alt en Grati, contraste AA, `<details>` nativo, `aria-live` para el copy button |
| Performance | Sin frameworks, imágenes WebP con `loading="lazy"` (salvo hero), `fetchpriority="high"` en hero, LCP objetivo < 2.5 s |
| **Nota de procesos** | La UI del producto requiere `make frontend-embed`; **esta landing NO toca `gratia-frontend/` ni el embed** — es un sitio estático independiente en `landing/` |

### 9.1 Deploy a GitHub Pages (GitHub Action)

Repo actual: `Guestbyte/gratiamesh` (rama `main`, sin `.github/`). Pages servirá en `https://guestbyte.github.io/gratiamesh/`. Action propuesta (`.github/workflows/landing.yml`):

```yaml
name: landing-pages
on:
  push:
    branches: [main]
    paths: ['landing/**', '.github/workflows/landing.yml']
permissions:
  contents: read
  pages: write
  id-token: write
concurrency:
  group: pages
  cancel-in-progress: true
jobs:
  deploy:
    environment:
      name: github-pages
      url: ${{ steps.deployment.outputs.page_url }}
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/upload-pages-artifact@v3
        with:
          path: landing/
      - id: deployment
        uses: actions/deploy-pages@v4
```

+ crear `landing/.nojekyll` (evita procesado Jekyll). Configurar Pages: *Source = GitHub Actions* en Settings del repo.

---

## 10. Métricas y evolución

- **Objetivo inicial:** tráfico hacia repo (clics en CTAs GitHub/quickstart). Medición: simple — badge stars +, si se quiere, análisis respetuoso (Plausible/GoatCounter self-host, opt-in; nada de GA).
- **v1.1 (posible):** sección de changelog enlazada a releases, screenshots reales de la UI Console (con consentimiento de contenido), página 2 "Casos de uso".
- **v2 (futuro):** dominio propio (`gratiamesh.dev`?), OG image dedicada, formulario de comunidad/newsletter.

---

## 11. Estimación (sin tiempo — regla del repo §14)

| Ítem | Complejidad / LOC / riesgo / superficie / verificación |
|------|--------------------------------------------------------|
| Este plan | `S` / ~450 docs / bajo / `docs/PLAN_LANDING_PAGE.md` / revisión |
| Optimización assets Grati | `S` / ~20 cmd + ~10 archivos binarios / bajo / `landing/assets/` / peso y calidad visual |
| Landing 1 página (HTML+CSS+JS+copy ES/EN) | `M` / ~900 LOC / bajo-medio / `landing/` nuevo / Lighthouse ≥ 95 · validador W3C · revisión visual móvil+desktop |
| Workflow Pages + `.nojekyll` | `S` / ~30 LOC yaml / bajo / `.github/workflows/` · config repo / deploy verde + URL accesible |
| OG image 1200×630 | `S` / 1 asset / bajo / `landing/assets/` / preview en herramientas de social |

Riesgos: **badge de stars de shields.io eliminado de la TopBar** (decisión §12) — es dependencia externa y diluye el CTA; si se desea confianza OSS, un badge de licencia estático en el hero basta; imágenes WebP (fallback PNG incluido); Pages sirve bajo subruta `/gratiamesh/` → todas las rutas relativas, sin `/` absoluto.

---

## 12. Preguntas abiertas (decidir antes de implementar)

1. **Dominio:** ✅ GitHub Pages sigue como mirror/staging. **Producción:** `gratiamesh.com` sirve la misma `landing/` en `/` en el VPS (Caddy); canonical/OG pasan a `https://gratiamesh.com/` tras cutover. Plan operativo: [`PLAN_GRATIAMESH_COM.md`](PLAN_GRATIAMESH_COM.md).
2. **Idioma por defecto:** ✅ **EN por defecto** (decisión validada — público OSS global y technical-buyer evalúa mejor en EN). ES como alternativa opcional en toggle; el copy EN es fuente de verdad.
3. **CTA de servicios:** ¿incluimos ya una mención discreta a "servicios profesionales opcionales" en el FAQ (recomendado por estrategia Open Max) o mantenemos la página 100 % comunidad? *(recomendación: incluirla — es coherente con el modelo Open Max y responde la objecion de coste)*
4. **Tema por defecto:** ✅ marfil claro (identidad Silk Moth) con toggle oscuro.
5. **Screenshots reales de la UI Console** en la landing (mejor conversión según research) vs ilustraciones puras de Grati: ✅ **incluimos una captura real de la UI Console** (`/admin`, modo claro, datos demo) en la sección *How it works* — la más potente según research. Grati acompaña como hilo emocional. La captura se genera con una **sesión demo** (seed + `make bare-compose-up` local) durante la implementación; requiere que decidas si hago yo el seed o prefieres capturarla tú con tus datos reales.

---

## 13. Checklist de aceptación de la landing

- [ ] Test de 5 segundos (en inglés): un visitante nuevo sabe qué es GratiaMesh, para quién y qué puede hacer.
- [ ] **Experience-first (§3.5):** cada sección principal tiene un lead que expresa la *experiencia* (persona como sujeto, tecnología como medio). La tecnología solo aparece como *garantía* (stack strip al pie), nunca como tesis en el hero.
- [ ] 1 CTA dominante + 1 secundario en hero; CTA repetido en ≥ 3 puntos sin saturar.
- [ ] Bloque de código real, copiable, correcto (comandos verificados contra `deploy/bare/README.md` — `make bare-compose-up`, no targets antiguos).
- [ ] Grati cumple checklist BRAND_GRATI.md §10 (poses canónicas, paleta, sin prohibiciones).
- [ ] Todo texto con contraste ≥ AA; navegación por teclado completa; `prefers-reduced-motion` respetado.
- [ ] EN completo y fuente de verdad; ES traducido correctamente; `<html lang>` correcto en ambos.
- [ ] Lighthouse: Performance ≥ 95, Accessibility ≥ 95, SEO ≥ 95, Best practices ≥ 95.
- [ ] Página total < 500 KB; LCP < 2.5 s en móvil emulado.
- [ ] Deploy Pages verde y URL pública funcionando (subruta `/gratiamesh/`); enlaces internos relativos.
- [ ] Sin tocar `gratia-frontend/` ni el embed del binario (sitio 100 % independiente).

---

*Plan creado el 2026-09-12 · Iterado con el principio experience-first (2026-09-17, [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §0.5). Próximo paso natural: implementación de `landing/` según este documento.*