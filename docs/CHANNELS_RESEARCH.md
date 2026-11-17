# Canales de exposición de agentes (investigación)

> Estado: **investigación** · 2026-11-17 · no es plan de implementación.  
> Referencias: Copilot Studio channels · Microsoft Foundry publish to Teams/Copilot · Gratia `/v1/*`, webhooks, `/app`.

## 1. Qué es un “canal” (funcional)

Un **canal** es *dónde* el usuario final habla con el agente, fuera (o al lado) de la Console Gratia. El agente es el mismo; cambia el **adaptador** (auth, UI, protocolo).

Patrón de industria (Studio / Foundry / Bot Framework):

```
Usuario ↔ Cliente (Teams / iframe / app) ↔ Protocolo de canal ↔ Runtime del agente
```

El admin no reescribe el agente por canal: **publica** el agente y **activa** canales.

---

## 2. Cómo lo hace Copilot Studio

Fuente: [Publish to channels](https://learn.microsoft.com/en-us/microsoft-copilot-studio/guidance/channels), [Channels overview](https://learn.microsoft.com/en-us/microsoft-copilot-studio/agents-experience/publication-channels-overview), [Web / SDK](https://learn.microsoft.com/en-us/microsoft-copilot-studio/publication-integrate-web-or-native-app-m365-agents-sdk).

| Idea | Comportamiento |
|------|----------------|
| **Publish first** | Hay que publicar el agente antes de conectar canales |
| **Channels page** | Lista de destinos: Teams, Microsoft 365 Copilot, Web app (iframe), demo site, messaging, contact center, MCP/A2A (preview) |
| **Cliente nativo vs custom** | Teams ya trae UI; Web/custom necesita **iframe** o **Direct Line** / Agents SDK |
| **Auth por canal** | “Authenticate with Microsoft” para Teams/M365; “No authentication” habilita embed iframe público (riesgo: cualquiera con el link) |
| **Direct Line** | API REST/WebSocket para apps propias; mapea conversaciones externas al agente |

UX admin: *Channels → Add → configurar branding/auth → share link / embed code / app store*.

---

## 3. Cómo lo hace Microsoft Foundry

Fuente: [Publish to Copilot and Teams](https://learn.microsoft.com/en-us/azure/foundry/agents/how-to/publish-copilot), [Configure agent](https://learn.microsoft.com/en-us/azure/foundry/agents/how-to/configure-agent).

| Idea | Comportamiento |
|------|----------------|
| **Stable endpoint** | El agente tiene endpoint estable; las versiones ruedan detrás (latest o pinned) |
| **Protocols** | p. ej. **Activity** (Bot Framework) para Teams/M365 |
| **Publish dialog** | Metadata (nombre, desc, versión) + alcance (solo yo / org con aprobación admin) |
| **Teams sin Bot resource manual** | Foundry registra el bot y el manifiesto al publicar |
| **Web chat** | No es el primer botón: suele ser endpoint + cliente propio, o Bot Service **Direct Line** / Web Chat clásico |

Diferencia vs Studio: Foundry enfatiza **endpoint + protocolo + publish a M365**; Studio enfatiza **catálogo de canales** con embed listo.

---

## 4. Qué tiene Gratia hoy (mapeo)

| Capacidad Gratia | Rol como “canal” |
|------------------|------------------|
| Chat `/app` | Canal **first-party** end-user (ya existe) |
| `POST /v1/responses` · `/v1/chat/completions` | Canal **API** (integradores, apps, scripts) con JWT / `sl_*` |
| Inbound webhooks `agent_prompt` | Canal **event-driven** (sistema externo → run) |
| Outbound webhooks | No es entrada de chat; notifica a otros sistemas |
| Playground / Console | Admin / prueba, no producto externo |

**Hueco:** no hay objeto de producto “Canal” ni adaptadores Teams / iframe embed / Direct Line-like con UI de un clic.

---

## 5. Modelo de producto recomendado para Gratia

**Entidad `channel` (por agente o por “publicación”):**

| Campo conceptual | Ejemplo |
|------------------|---------|
| Tipo | `api` · `web_embed` · `teams` · `webhook_inbound` · (luego Slack…) |
| Agente | UUID del agente publicado |
| Auth | API key scoped · JWT SSO · anonymous (solo demo) · HMAC |
| Branding | título, color, avatar (reusa brand pack) |
| Estado | draft / live / disabled |
| Credenciales | secret show-once, rotación |

Flujo admin (como Studio):

1. Elegir agente (ya “bueno”).  
2. **Añadir canal**.  
3. Copiar: URL embed / API base + key / instrucciones Teams.  
4. Ver uso (invocations / runs ya existentes).

---

## 6. Prioridad MVP (ponytail)

| Orden | Canal | Por qué | Complejidad |
|-------|--------|---------|-------------|
| **1** | **Web embed** (iframe → `/app` o mini-shell + API key/session) | Demanda típica “poner el chat en mi web”; no depende de Microsoft | M |
| **2** | **API channel pack** (UI que emite base URL + `sl_*` scoped al agente + snippet curl/`/v1/responses`) | Ya existe el tubo; falta el producto “canal” | S |
| **3** | **Webhook inbound como canal tipado** (plantilla `agent_prompt` ligada a un agente) | Ya existe el motor | S |
| **4** | **Teams** | Alto valor enterprise; alto coste (Bot Framework Activity, Entra, manifiesto, admin consent). Patrón Foundry/Studio | L–XL |

No construir Direct Line compatible salvo que haga falta interoperar con Web Chat de Azure. Preferible: **protocolo propio OpenAI-compatible** + adaptadores finos.

---

## 7. Qué no hacer aún

- Blueprints (ya postergados; clonado basta).  
- Catálogo completo tipo Studio (Slack, WhatsApp, contact center) sin demanda.  
- Landing zone Azure solo para canales: Teams puede vivir como adaptador saliente desde Gratia self-host; no exige Foundry.

---

## 8. Referencias

- Copilot Studio: channels guidance, publication overview, Teams + web embed docs (Microsoft Learn).  
- Foundry: publish Copilot/Teams, configure agent protocols/auth, Bot Service Direct Line / Web Chat.  
- Gratia: [`FLOWS.md`](FLOWS.md) (webhooks), [`PRODUCT_MAP.md`](PRODUCT_MAP.md), OpenAI `/v1/responses`.
