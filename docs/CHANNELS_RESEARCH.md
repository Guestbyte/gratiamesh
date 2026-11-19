# Agent exposure channels (research)

> Status: **research** · 2026-11-17 · not an implementation plan.  
> References: Copilot Studio channels · Microsoft Foundry publish to Teams/Copilot · Gratia `/v1/*`, webhooks, `/app`.

## 1. What is a “channel” (functional)

A **channel** is *where* the end user talks to the agent, outside (or alongside) the Gratia Console. The agent is the same; what changes is the **adapter** (auth, UI, protocol).

Industry pattern (Studio / Foundry / Bot Framework):

```
User ↔ Client (Teams / iframe / app) ↔ Channel protocol ↔ Agent runtime
```

The admin does not rewrite the agent per channel: they **publish** the agent and **enable** channels.

---

## 2. How Copilot Studio does it

Source: [Publish to channels](https://learn.microsoft.com/en-us/microsoft-copilot-studio/guidance/channels), [Channels overview](https://learn.microsoft.com/en-us/microsoft-copilot-studio/agents-experience/publication-channels-overview), [Web / SDK](https://learn.microsoft.com/en-us/microsoft-copilot-studio/publication-integrate-web-or-native-app-m365-agents-sdk).

| Idea | Behavior |
|------|----------------|
| **Publish first** | You must publish the agent before connecting channels |
| **Channels page** | Destination list: Teams, Microsoft 365 Copilot, Web app (iframe), demo site, messaging, contact center, MCP/A2A (preview) |
| **Native vs custom client** | Teams ships UI; Web/custom needs **iframe** or **Direct Line** / Agents SDK |
| **Auth per channel** | “Authenticate with Microsoft” for Teams/M365; “No authentication” enables public iframe embed (risk: anyone with the link) |
| **Direct Line** | REST/WebSocket API for custom apps; maps external conversations to the agent |

Admin UX: *Channels → Add → configure branding/auth → share link / embed code / app store*.

---

## 3. How Microsoft Foundry does it

Source: [Publish to Copilot and Teams](https://learn.microsoft.com/en-us/azure/foundry/agents/how-to/publish-copilot), [Configure agent](https://learn.microsoft.com/en-us/azure/foundry/agents/how-to/configure-agent).

| Idea | Behavior |
|------|----------------|
| **Stable endpoint** | The agent has a stable endpoint; versions roll behind it (latest or pinned) |
| **Protocols** | e.g. **Activity** (Bot Framework) for Teams/M365 |
| **Publish dialog** | Metadata (name, desc, version) + scope (just me / org with admin approval) |
| **Teams without manual Bot resource** | Foundry registers the bot and manifest on publish |
| **Web chat** | Not the first button: usually endpoint + own client, or Bot Service **Direct Line** / classic Web Chat |

Difference vs Studio: Foundry emphasizes **endpoint + protocol + publish to M365**; Studio emphasizes a **channel catalog** with ready-made embed.

---

## 4. What Gratia has today (mapping)

| Gratia capability | Role as a “channel” |
|------------------|------------------|
| Chat `/app` | **First-party** end-user channel (already exists) |
| `POST /v1/responses` · `/v1/chat/completions` | **API** channel (integrators, apps, scripts) with JWT / `sl_*` |
| Inbound webhooks `agent_prompt` | **Event-driven** channel (external system → run) |
| Outbound webhooks | Not chat ingress; notifies other systems |
| Playground / Console | Admin / test, not external product |

**Gap:** no product object “Channel” nor Teams / iframe embed / Direct Line-like adapters with one-click UI.

---

## 5. Recommended product model for Gratia

**`channel` entity (per agent or per “publication”):**

| Conceptual field | Example |
|------------------|---------|
| Type | `api` · `web_embed` · `teams` · `webhook_inbound` · (later Slack…) |
| Agent | Published agent UUID |
| Auth | Scoped API key · JWT SSO · anonymous (demo only) · HMAC |
| Branding | title, color, avatar (reuses brand pack) |
| State | draft / live / disabled |
| Credentials | secret show-once, rotation |

Admin flow (like Studio):

1. Pick agent (already “good”).  
2. **Add channel**.  
3. Copy: embed URL / API base + key / Teams instructions.  
4. View usage (invocations / runs already exist).

---

## 6. MVP priority (ponytail)

| Order | Channel | Why | Complexity |
|-------|--------|---------|-------------|
| **1** | **API channel pack** | `/v1/*` pipe already exists; missing UX on agent page | **S** |
| **2** | **Web embed** | iframe + guest token + minimal shell | **L** (detail in plan) |
| **—** | Webhook | **Already product** under Operate → Webhooks; not a new plan | — |
| **3** | **Teams** | Activity + Entra + admin consent | L–XL |

Technical plan 1+2: [`PLAN_AGENT_CHANNELS.md`](PLAN_AGENT_CHANNELS.md).

Do not build Direct Line compatibility unless interoperating with Azure Web Chat is required. Prefer: **own OpenAI-compatible protocol** + thin adapters.

---

## 7. What not to do yet

- Duplicate the webhook engine under “channels” (already in Operate).  
- Blueprints (already deferred; cloning is enough).  
- Full Studio-style catalog (Slack, WhatsApp, contact center) without demand.  
- Azure landing zone only for channels: Teams can live as an outbound adapter from self-hosted Gratia; Foundry is not required.

---

## 8. References

- Copilot Studio: channels guidance, publication overview, Teams + web embed docs (Microsoft Learn).  
- Foundry: publish Copilot/Teams, configure agent protocols/auth, Bot Service Direct Line / Web Chat.  
- Gratia: [`FLOWS.md`](FLOWS.md) (webhooks), [`PRODUCT_MAP.md`](PRODUCT_MAP.md), OpenAI `/v1/responses`, [`PLAN_AGENT_CHANNELS.md`](PLAN_AGENT_CHANNELS.md).