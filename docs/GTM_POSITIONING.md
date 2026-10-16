# GTM — Posicionamiento: contexto gobernado + evaluación de agentes

> Audiencia: landing, pitch, OSS, ventas de servicios. Alineado con [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §0.5 (*experience first*).

## 1. Tesis en una frase

**GratiaMesh es la plataforma donde ejecutas agentes con contexto gobernado — y donde demuestras, con tus propios datos, que esos agentes están listos para producción.**

No son dos productos: es **runtime + laboratorio** en el mismo PostgreSQL, la misma UI Operate y los mismos agentes.

---

## 2. Los dos pilares (cómo nombrarlos sin confundir)

| Pilar | Qué prometes (experiencia) | Qué NO eres |
|-------|---------------------------|-------------|
| **Contexto gobernado** | Respuestas ancladas a *tu* conocimiento, con límites de gasto, trazas y políticas — en infraestructura tuya | No eres “otro chat” ni un wrapper de OpenAI |
| **Evaluación con tus datos** | Subes o importas casos (dataset), defines jueces y suites, ejecutas runs y comparas contra un baseline antes de publicar o tras cada cambio | No eres solo un framework de benchmarks genérico desacoplado del runtime |

**Puente verbal (español):** *“Gobernar en producción. Probar con tus datos antes de confiar.”*  
**Puente verbal (inglés):** *“Govern in production. Prove with your data before you ship.”*

---

## 3. Discurso por momento del comprador

### 3.1 Hero (10 segundos)

Mantener H1 experience-first ([`PLAN_LANDING_PAGE.md`](PLAN_LANDING_PAGE.md)): *“Connect your knowledge. Govern your AI.”*

**Subtítulo sugerido (añade eval sin robar el H1):**

- **ES:** *Plataforma open source de contexto gobernado, con evaluación de agentes integrada sobre tus datasets.*
- **EN:** *Open-source governed context platform, with built-in agent evaluation on your datasets.*

### 3.2 Plataforma / CISO / responsable de datos

- **Dolor:** “No sabemos qué hace el agente en producción ni cuánto cuesta.”
- **Promesa:** trazas por run, cuotas, kill-switch, auditoría, datos en tu PG.
- **Eval como prueba:** “Antes de abrir a usuarios, la suite corre sobre casos que *vosotros* definís; el soft/hard gate enlaza con la versión del agente.”

### 3.3 Equipo de producto / ML / agentes

- **Dolor:** “Cambiamos el prompt o el modelo y rompemos sin darnos cuenta.”
- **Promesa:** datasets versionados, judges (exact, contains, similarity, LLM adherence), compare vs último run bueno, schedule.
- **Contexto gobernado como diferenciador:** no evaluáis un script suelto; evaluáis el **mismo agente** que luego sirve RAG + tools en la plataforma.

### 3.4 Educación / ONG / PYME (OSS)

- **Dolor:** “Queremos IA útil sin ceder los datos a una nube opaca.”
- **Promesa:** self-host, presets, tutor con citas.
- **Eval:** “Probar el tutor con preguntas del currículo antes de dárselo al alumnado.”

---

## 4. Mapa “una historia, dos capas”

```text
         ┌─────────────────────────────────────┐
         │   ADOPCIÓN (lo que vendes primero)   │
         │   Un comando → wizard → primer valor │
         └─────────────────┬───────────────────┘
                           │
         ┌─────────────────▼───────────────────┐
         │  CAPA A — Contexto gobernado (runtime) │
         │  Knowledge · RAG · agents · guardrails │
         └─────────────────┬───────────────────┘
                           │ mismos agentes, misma DB
         ┌─────────────────▼───────────────────┐
         │  CAPA B — Eval (laboratorio)         │
         │  datasets · suites · runs · gates    │
         └─────────────────────────────────────┘
```

**Regla GTM:** en la primera conversación nunca listes Bifrost/pgvector primero. Orden: (1) qué puedo hacer en 30 min, (2) gobernanza en una frase, (3) eval con mis datos, (4) arquitectura como garantía.

---

## 5. Objeciones frecuentes

| Objeción | Respuesta corta |
|----------|-----------------|
| “¿Es un Langfuse / observability?” | Observabilidad ayuda; GratiaMesh **ejecuta** el agente con contexto y **evalúa** releases con tus casos. |
| “¿Es un framework de eval tipo promptfoo?” | Podés usar judges similares, pero el eval corre contra **agentes y RAG reales** de la plataforma, no un mock. |
| “¿Es un vector DB?” | El vector vive en **tu** PostgreSQL; el producto es gobierno + agentes + eval, no vendemos storage. |

---

## 6. Relación con roadmap público

| Prioridad acordada | GTM |
|--------------------|-----|
| **P0/P1** — Un comando + wizard + bare-first | Mensaje: *“Try GratiaMesh in one command.”* README y landing apuntan aquí, no a k3s. |
| **P2** — Readiness (coste previsto, tool-call contracts, eval continuo) | Mensaje secundario para equipos ya en piloto: *“Production-grade guardrails.”* No adelantar en hero hasta P0/P1 cerrados. |

Plan de adopción técnico: [`PLAN_ADOPTION_ONE_COMMAND.md`](PLAN_ADOPTION_ONE_COMMAND.md).

---

## 7. Métricas de mensaje (qualitative)

- Un visitante puede repetir en una frase: **qué es** y **cómo prueba un agente con sus datos**.
- El quickstart lleva en &lt;30 min a **login + (chat con cita O primer eval run)**.
- Servicios profesionales se venden como *“te ayudamos a operar y evaluar en tu contexto”*, no como desbloqueo de features.
