# GratiaMesh — Color palette

**Palette name:** *Deep Mesh & Core Glow*

Reference for visual identity, dashboard UI, and semantic states. Hex codes must be used consistently on the web (CSS/design tokens) and in marketing material.

---

## 1. Primary colors (identity)

Define the brand and align with the logo.

| Token           | Name       | Hex       | Recommended use |
|-----------------|-------------|-----------|------------------|
| **Base**        | Deep Ocean  | `#0A2E44` | Sidebar backgrounds, primary headers, high-hierarchy text on light surfaces or with controlled contrast. |
| **Action**      | Mesh Teal   | `#1F90A5` | Primary buttons, section icons, active elements (tabs, selected navigation). |
| **Highlight**   | Core Amber  | `#F9A825` | Important notifications, *warning* states, chart emphasis points, CTAs that should stand out without replacing primary teal. |

---

## 2. Interface colors (dashboard and UI)

Neutrals for readability and data density.

| Token        | Name       | Hex       | Recommended use |
|--------------|-------------|-----------|------------------|
| **Background**    | Ghost White | `#F4F7F9` | General dashboard background (work area). |
| **Border**    | Border Gray | `#E0E6ED` | Table dividers, card borders, form fields. |
| **Secondary text** | Steel Text | `#475569` | Secondary text, data labels, metadata. |

---

## 3. Semantic scale (system states)

Essential on an AI and data platform: clear feedback without relying on color alone (pair with icon and text when possible — accessibility).

| State   | Name    | Hex       | Description |
|----------|-----------|-----------|-------------|
| Success    | Emerald   | `#10B981` | Models deployed, API active, successful operation. |
| Error    | Crimson   | `#EF4444` | Connection failure, Docker error, critical service failures. |
| In progress  | Sky Blue  | `#3B82F6` | Inference in progress, data loading, operations in progress. |

---

## Implementation notes

- **Contrast:** validate text/background pairs against WCAG (especially Deep Ocean and Mesh Teal with light or dark text).
- **Code tokens:** CSS variables and Tailwind utilities (`bg-gm-teal`, `text-gm-ocean`, etc.) live in `frontend/src/lib/gratia-theme.css` (imported from layouts). `frontend/src/styles/global.css` only has `@import "tailwindcss"`; the GratiaMesh theme loads via that file.
- **Dark / light mode:** Console default is **light** (`data-theme="light"`). Preference is stored in `localStorage` under `gratia-mesh-theme` (`dark` | `light`). Dark only applies when the user chooses it.
- **Single hex source:** `gratia-frontend/src/lib/theme/brand.css` (`--gm-deep-ocean`, `--gm-mesh-teal`, …). Chat (`theme/tokens.css`) and Console (`gratia-console-theme.css`) both `@import` it; do not re-hardcode these hex values.
- **Console semantics:** `gratia-console-theme.css` maps `--g2-*` to brand vars (teal primary CTAs). Honey/amber = warnings and mascot art only — see [`PLAN_CONSOLE_UX_UI.md`](PLAN_CONSOLE_UX_UI.md).
- **Chat semantics:** `theme/tokens.css` keeps `--bg` / `--surface` / `--accent` over the same brand primitives.
- **Origin:** this palette was defined as the brand guide (*Deep Mesh & Core Glow*); any product exception should be documented here or in the frontend design system.