---
name: Deep Mesh & Core Glow
colors:
  surface: '#051425'
  surface-dim: '#051425'
  surface-bright: '#2c3a4d'
  surface-container-lowest: '#010f20'
  surface-container-low: '#0d1c2e'
  surface-container: '#122032'
  surface-container-high: '#1d2b3d'
  surface-container-highest: '#283648'
  on-surface: '#d5e3fc'
  on-surface-variant: '#c2c7cd'
  inverse-surface: '#d5e3fc'
  inverse-on-surface: '#233144'
  outline: '#8c9197'
  outline-variant: '#42474c'
  surface-tint: '#abcae6'
  primary: '#abcae6'
  on-primary: '#113349'
  primary-container: '#0a2e44'
  on-primary-container: '#7796b0'
  inverse-primary: '#43627a'
  secondary: '#73d4ea'
  on-secondary: '#00363f'
  secondary-container: '#349db2'
  on-secondary-container: '#002f37'
  tertiary: '#ffb957'
  on-tertiary: '#462b00'
  tertiary-container: '#3f2600'
  on-tertiary-container: '#ca8400'
  error: '#ffb4ab'
  on-error: '#690005'
  error-container: '#93000a'
  on-error-container: '#ffdad6'
  primary-fixed: '#cae6ff'
  primary-fixed-dim: '#abcae6'
  on-primary-fixed: '#001e30'
  on-primary-fixed-variant: '#2b4a61'
  secondary-fixed: '#a8edff'
  secondary-fixed-dim: '#73d4ea'
  on-secondary-fixed: '#001f26'
  on-secondary-fixed-variant: '#004e5b'
  tertiary-fixed: '#ffddb5'
  tertiary-fixed-dim: '#ffb957'
  on-tertiary-fixed: '#2a1800'
  on-tertiary-fixed-variant: '#643f00'
  background: '#051425'
  on-background: '#d5e3fc'
  surface-variant: '#283648'
typography:
  display-lg:
    fontFamily: Geist
    fontSize: 48px
    fontWeight: '700'
    lineHeight: 56px
    letterSpacing: -0.02em
  headline-lg:
    fontFamily: Geist
    fontSize: 32px
    fontWeight: '600'
    lineHeight: 40px
    letterSpacing: -0.01em
  headline-md:
    fontFamily: Geist
    fontSize: 24px
    fontWeight: '600'
    lineHeight: 32px
  body-lg:
    fontFamily: Geist
    fontSize: 18px
    fontWeight: '400'
    lineHeight: 28px
  body-md:
    fontFamily: Geist
    fontSize: 16px
    fontWeight: '400'
    lineHeight: 24px
  label-md:
    fontFamily: JetBrains Mono
    fontSize: 14px
    fontWeight: '500'
    lineHeight: 20px
  label-sm:
    fontFamily: JetBrains Mono
    fontSize: 12px
    fontWeight: '500'
    lineHeight: 16px
  headline-lg-mobile:
    fontFamily: Geist
    fontSize: 28px
    fontWeight: '600'
    lineHeight: 36px
rounded:
  sm: 0.125rem
  DEFAULT: 0.25rem
  md: 0.375rem
  lg: 0.5rem
  xl: 0.75rem
  full: 9999px
spacing:
  base: 8px
  xs: 4px
  sm: 12px
  md: 24px
  lg: 40px
  xl: 64px
  gutter: 16px
  margin: 24px
---

## Brand & Style

This design system is engineered for a high-performance orchestration layer, blending enterprise-grade reliability with a modern, technical aesthetic. The brand personality is authoritative yet innovative—reflecting a "command center" for complex AI infrastructure.

The visual style is a hybrid of **Corporate Modern** and **Glassmorphism**, emphasizing depth through "Deep Mesh" layers. The interface communicates speed and precision through "Core Glow" accents—subtle luminosity that guides the user's attention to active orchestration nodes and critical system states. The default state is a sophisticated dark mode, utilizing high-contrast borders and deep tonal stacking to maintain clarity in data-dense environments.

## Colors

The palette is anchored by **Deep Ocean**, which serves as the structural foundation for sidebars, headers, and primary containers. This creates a focused, high-contrast workspace where information density is high. 

**Mesh Teal** is the engine of the UI, reserved for primary actions, active navigation states, and interactive mesh nodes. **Core Amber** acts as the "glow" element—used sparingly for high-priority notifications, warnings, and accents that signify system heat or critical paths. 

For the light-mode surface (Ghost White) and secondary text (Steel Text), the system maintains a crisp, legible hierarchy. Semantic colors follow industry standards but are treated with a slight "glow" effect in the dark-mode context to represent live system telemetry.

## Typography

The design system utilizes **Geist** as its primary typeface to achieve a clean, developer-friendly aesthetic. Its neutral but precise letterforms support the technical nature of the AI mesh platform. 

For telemetry data, code snippets, and system labels, **JetBrains Mono** is employed to provide a distinct monospaced contrast. This helps users quickly differentiate between descriptive UI text and technical system outputs. 

Typography scales are optimized for high-density dashboards. Headlines use tighter letter-spacing to appear more impactful, while labels and body text prioritize legibility and air.

## Layout & Spacing

The system follows a **12-column fluid grid** for dashboard views, allowing content to stretch and fill the viewport to maximize the visibility of complex mesh networks. 

**Spacing Principles:**
- **Rhythm:** An 8px base unit drives all padding and margin decisions.
- **Sidebars:** Sidebars are fixed at 280px on desktop to provide a consistent navigation anchor in the "Deep Ocean" color.
- **Margins:** Page margins remain at 24px on desktop but contract to 16px on mobile.
- **Adaptive Reflow:** On tablet, the 12-column grid collapses to 8 columns; on mobile, it shifts to a single-column stack with condensed vertical spacing to maintain the orchestration focus.

## Elevation & Depth

This design system uses **Tonal Layers** combined with **subtle glowing outlines** rather than traditional soft shadows.

1.  **Base Layer:** The deepest level (Deep Ocean), used for the main application background.
2.  **Surface Layer:** A slightly lighter tint of Deep Ocean used for cards and containers, separated by a 1px "Border Gray" stroke.
3.  **Active Elevation:** Elements in focus or active mesh nodes receive a `0 0 8px` outer glow in Mesh Teal. 
4.  **Critical Elevation:** Warnings or urgent nodes receive a similar glow effect in Core Amber.

Depth is communicated through "stacking" where higher-hierarchy elements have increased border opacity and a subtle backdrop-blur effect (glassmorphism) when overlaying the mesh grid.

## Shapes

The system uses **Soft (1)** roundedness (0.25rem/4px) to maintain a professional, technical appearance. This sharp-but-refined approach suggests modularity and precision.

- **Buttons & Inputs:** Use the standard 4px radius.
- **Cards & Modal Containers:** Use `rounded-lg` (8px) to provide a clear container hierarchy.
- **Nodes/Chips:** Use `rounded-xl` (12px) or full pills for status indicators to distinguish them from structural layout components.

## Components

### Buttons
- **Primary:** Mesh Teal background with white text. On hover, apply a soft Mesh Teal outer glow.
- **Secondary:** Transparent background with a 1px Mesh Teal border.
- **Warning:** Core Amber background for destructive or high-impact actions.

### Input Fields
- Dark backgrounds (a deeper shade of Deep Ocean) with Ghost White text and 1px Border Gray outlines. Focus states transition the border to Mesh Teal with a subtle inner glow.

### Cards & Mesh Nodes
- Cards use the Surface Layer styling with a clean 1px border. 
- **Mesh Nodes:** Circular or hexagonal components representing AI processes. Use the Core Glow effect to show status: Teal for active, Amber for high-load, and Gray for idle.

### Chips & Badges
- Used for metadata and tags. These should use JetBrains Mono for the font to emphasize technical data.

### Progress Bars
- Use the Sky Blue (Process) semantic color with a pulsing animation to indicate active AI mesh orchestration.