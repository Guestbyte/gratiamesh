# Responsible use of GratiaMesh

**Plain-language, operational** guidance for administrators and educators. Complements the Apache-2.0 license and [`SECURITY.md`](../SECURITY.md).  
Based on principles of **stewardship of people affected by AI**, transparency, and data sovereignty — not legal advice.

Product strategy: [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §0.  
Name and founding intent (gratitude / learn-it-all): [`WHY_GRATIAMESH.md`](WHY_GRATIAMESH.md).

---

## 1. Project commitment

GratiaMesh is offered so organizations can **steward** people affected by AI:

- **Humans** retain moral and operational responsibility for important decisions.
- The platform favors **transparency**, **self-hosting**, and **multi-provider** setups (less concentration of power).
- **Applied ethics** are defined by each deployment through exportable policies ([`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md)), not only by the vendor.

**Guiding question:** Does this use make affected people’s lives more dignified and understandable, or only more efficient?

---

## 2. What GratiaMesh is and is not

| Is | Is not |
|----|--------|
| Gateway and mesh for LLM, RAG, and agents on your infrastructure | A substitute for human judgment in critical decisions |
| A tool with traces, quotas, and configurable policies | Consciousness, empathy, or an authentic personal relationship |
| Auditable open-source software | A guarantee of truth in model outputs |

Models may **simulate** empathy or certainty; they do **not know** the moral consequences of their outputs.

---

## 3. Prohibited or unacceptable uses

Do not deploy GratiaMesh for:

1. **Lethal or serious-harm decisions** delegated to automatic systems without qualified human oversight.
2. **Mass surveillance** or profiling of people without a legal basis, transparency, and recourse.
3. Deliberate **manipulation** (disinformation, deceptive deepfakes, exploitation of minors).
4. Systematic **discrimination** via unaudited rules or training data.
5. Any use that violates applicable law in your jurisdiction.

Report misuse of the **software** via [`SECURITY.md`](../SECURITY.md). Report generated **content** under your organization’s policies.

---

## 4. Deployment good practices

### 4.1 Accountability and transparency

- Appoint a **deployment owner** (admin / educator / coordinator).
- Enable **audit** and periodically review `usage_log` / traces (Langfuse is opt-in).
- Tell end users they are interacting with AI, not a person.

### 4.2 Caution and limits

- Configure **token quotas** for students and test environments ([`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md)).
- Use the agent **kill-switch** (`enabled=false`) during incidents.
- Assess readiness with the [Agent Reliability Score](AGENT_RELIABILITY_SCORE_METHODOLOGY.md) before production.

### 4.3 Education and minors

- AI does **not replace** the teacher; it supports with citations and course materials.
- Use education presets: [`presets/education/`](../presets/education/) and [`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md).
- Limit external tools (email, autonomous browsing) in exam environments.
- See the **AI and minors** guidance in the education quickstart.

### 4.4 Data and sovereignty

- Keep PostgreSQL and object storage on **your** network; do not send sensitive data to LLM providers without contractual review.
- Mark knowledge with `containsPII` metadata where appropriate (OWL Core roadmap).
- Do not enable telemetry except as a conscious opt-in.

### 4.5 Work and organization

- Communicate that automation should **free supervised time**, not remove roles without reskilling.
- Document process impact (suggested template in the education quickstart).

---

## 5. Ethical participation (open source)

- Guardrail policies must be **exportable, reviewable, and discussable** in your institution or fork.
- Contributions: [`CONTRIBUTING.md`](CONTRIBUTING.md) + DCO.
- “A more moral AI is useless if a few people decide that morality” — the rules are yours; the engine is shared.

---

## 6. Links

| Document | Content |
|----------|---------|
| [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) | Technical rules schema |
| [`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md) | Deploying in education settings |
| [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) | OSS + services model, ethics §0 |
| [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) | Prioritized public backlog |
