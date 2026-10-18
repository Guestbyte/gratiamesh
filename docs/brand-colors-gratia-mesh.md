# GratiaMesh — Paleta de colores

**Nombre de la paleta:** *Deep Mesh & Core Glow*

Documento de referencia para identidad visual, UI del dashboard y estados semánticos. Los códigos hex deben usarse de forma consistente en web (CSS/design tokens) y en material de marketing.

---

## 1. Colores primarios (identidad)

Definen la marca y se alinean con el logotipo.

| Token           | Nombre       | Hex       | Uso recomendado |
|-----------------|-------------|-----------|------------------|
| **Base**        | Deep Ocean  | `#0A2E44` | Fondos de barras laterales (sidebar), encabezados principales, texto de alta jerarquía sobre superficies claras o con contraste controlado. |
| **Acción**      | Mesh Teal   | `#1F90A5` | Botones primarios, iconos de sección, elementos activos (pestañas, navegación seleccionada). |
| **Highlight**   | Core Amber  | `#F9A825` | Notificaciones importantes, estados *warning*, puntos de énfasis en gráficas, CTAs que deben destacar sin sustituir al teal primario. |

---

## 2. Colores de interfaz (dashboard y UI)

Neutros para legibilidad y densidad de datos.

| Token        | Nombre       | Hex       | Uso recomendado |
|--------------|-------------|-----------|------------------|
| **Fondo**    | Ghost White | `#F4F7F9` | Fondo general del dashboard (área de trabajo). |
| **Borde**    | Border Gray | `#E0E6ED` | Divisores de tablas, bordes de tarjetas (*cards*), campos de formulario. |
| **Texto sec.** | Steel Text | `#475569` | Texto secundario, etiquetas de datos, metadatos. |

---

## 3. Escala semántica (estados del sistema)

Uso imprescindible en una plataforma de IA y gestión de datos: feedback claro sin depender solo del color (acompañar con icono y texto cuando sea posible — accesibilidad).

| Estado   | Nombre    | Hex       | Descripción |
|----------|-----------|-----------|-------------|
| Éxito    | Emerald   | `#10B981` | Modelos desplegados, API activa, operación correcta. |
| Error    | Crimson   | `#EF4444` | Fallo de conexión, error de Docker, fallos críticos de servicio. |
| Proceso  | Sky Blue  | `#3B82F6` | Inferencia en curso, carga de datos, operaciones en progreso. |

---

## Notas de implementación

- **Contraste:** validar combinaciones texto/fondo respecto a WCAG (especialmente Deep Ocean y Mesh Teal con texto claro u oscuro).
- **Tokens en código:** variables CSS y utilidades Tailwind (`bg-gm-teal`, `text-gm-ocean`, etc.) viven en `frontend/src/lib/gratia-theme.css` (importado desde los layouts). `frontend/src/styles/global.css` mantiene solo `@import "tailwindcss"`; el tema GratiaMesh se carga vía ese fichero.
- **Modo oscuro / claro:** por defecto la UI usa **tema oscuro** (`data-theme="dark"` en `<html>`). El usuario puede cambiar a claro con el botón junto a Logout; la preferencia se guarda en `localStorage` bajo la clave `gratia-mesh-theme` (`dark` | `light`).
- **Procedencia:** esta paleta fue definida como guía de marca (*Deep Mesh & Core Glow*); cualquier excepción de producto debe documentarse aquí o en el sistema de diseño del frontend.
