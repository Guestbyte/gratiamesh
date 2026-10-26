# Quickstart educativo — GratiaMesh Core

Guía para **centros educativos, ONG y PYME** que despliegan GratiaMesh con soberanía de datos y custodia pedagógica.  
Tiempo orientativo: **&lt; 30 min** hasta primer chat con RAG (tras `make dev`).

Relacionado: [`ETHICAL_USE.md`](ETHICAL_USE.md) · [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) · [`presets/education/`](../presets/education/) · [`STATUS.md`](../STATUS.md)

---

## 1. Requisitos

- Docker + Compose
- Clave API de al menos un proveedor LLM (OpenAI, Anthropic, Google…) para Bifrost
- ~4 GB RAM libres para stack completo

---

## 2. Despliegue (4 contenedores)

```bash
# repo root
cp .env.example .env
# Editar OPENAI_API_KEY (u otro) en .env
make secrets-init
make dev
```

| URL | Uso |
|-----|-----|
| http://localhost:8080 | API + UI (login `root` / `root` — **cambiar en producción**) |
| http://localhost:4321 | UI con hot reload (opcional) |
| http://localhost:8080/docs | OpenAPI |

Ver [`README.md`](../README.md) para detalle de servicios.

### Perfil `edu-minimal` (recomendado)

Copia variables desde [`presets/education/edu-minimal-compose/env.education.example`](../presets/education/edu-minimal-compose/env.education.example) a tu `.env`:

- Rate limit conservador
- Documentación de cuota diaria sugerida para alumnos (cuando exista `users.daily_token_limit` — G0)
- Langfuse desactivado por defecto en aulas

---

## 3. Primera clase (90 min) — guion sugerido

| Min | Actividad |
|-----|-----------|
| 0–15 | Contexto: IA no es persona; límites y sesgos ([`literacy-pack-es`](../presets/education/literacy-pack-es/) Skills) |
| 15–30 | Admin: crear knowledge (upload PDF o sync **git** / **web** acotado) |
| 30–45 | Importar preset **tutor-with-citations** (manual vía API/UI según [`presets/education/README.md`](../presets/education/README.md)) |
| 45–70 | Alumnos: chat con agente tutor; revisar fragmentos citados |
| 70–90 | Debrief: qué fuentes usó el modelo; cuándo no fiarse |

---

## 4. Presets educativos

| Preset | Uso |
|--------|-----|
| [`tutor-with-citations`](../presets/education/tutor-with-citations/) | Tutor con citas obligatorias, cuota student 15k/día (rule YAML) |
| [`exam-mode`](../presets/education/exam-mode/) | Sin tools externas; solo knowledge del curso |
| [`literacy-pack-es`](../presets/education/literacy-pack-es/) | 5 Skills de alfabetización digital |
| [`ngo-transparency-pack`](../presets/education/ngo-transparency-pack/) | ONG: informes con trazabilidad de fuentes |

En G0 la importación es **manual** (CRUD API/UI); G2 añadirá Import/Export de manifest.

---

## 5. Roles y grupos (encaje RBAC)

Hasta G1 el producto sigue con `admin`/`user`. El plan de permisos mapea el aula así:

| Persona | Rol RBAC | Grupo típico | UI |
|---------|----------|--------------|-----|
| Coordinador / IT | `admin` | `coordinators` | `/admin` completo |
| Docente | `developer` (+ recorte) o rol **custom** | `teachers` | `/admin` knowledge + agents |
| Alumno | `operator` | `students` / `aula-*` | solo `/app` |

Detalle: [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) **§1** (grill: sin rol system `teacher` en P0). Cuotas por rol/grupo: §6.

---

## 6. Cuotas de tokens (alumnos)

Diseño: [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md).

| Fase | Cómo |
|------|------|
| **G0 (planificado)** | Campo `daily_token_limit` por usuario + bloqueo 403 |
| **G1** | Rule `token_quota` por rol `student` |
| **G2** | Cuota por grupo/aula |

Hasta entonces: limitar uso con rate limit global y supervisión docente.

**Diferencia:** `rate_limit_per_minute` = anti-abuso; **token_quota** = presupuesto diario pedagógico.

---

## 7. IA y menores

- No sustituir supervisión adulta en menores.
- Evitar tools de email, SMS o navegación autónoma en cuentas `student` (preset `exam-mode`).
- Política de edad y duración de sesión: rules `session_max_duration` (G2).
- Contenido sensible: lista de bloqueo en guardrail `content_blocklist` (G2).

---

## 8. Modo offline / modelos locales (orientación)

GratiaMesh enruta inferencia vía **Bifrost**. Para modelos locales:

1. Despliega Ollama/vLLM en tu red.
2. Registra el provider en Bifrost (`/v1/providers`).
3. Selecciona ese LLM en el agente.

Reduce dependencia de nube y coste; requiere hardware adecuado. Detalle: [`docs/LLM_PROVIDERS_PLAN.md`](LLM_PROVIDERS_PLAN.md).

---

## 9. Checklist admin antes de abrir el aula

- [ ] Contraseña `root` cambiada
- [ ] [`ETHICAL_USE.md`](ETHICAL_USE.md) leído y adaptado a la política del centro
- [ ] Knowledge del curso indexado (`ready` o `degraded` entendido)
- [ ] Agente tutor con system prompt de **modo tutor** (no dar solución final en examen)
- [ ] Cuotas o rate limits configurados
- [ ] Plan de qué hacer si el modelo alucina (docente corrige en público)

---

## 10. ONG y PYME (variantes)

| Perfil | Enfoque |
|--------|---------|
| **ONG** | Knowledge web/git; preset `ngo-transparency-pack`; datos en país |
| **PYME** | Un agente interno + S3/drive; cuotas FinOps; sin rol `student` |

---

## 11. Puente a Enterprise

Universidades públicas reguladas o centros con ENS: SSO (Keycloak), informes OWL/SHACL, multi-tenant — **GratiaMesh Enterprise**. Core basta para piloto pedagógico y primeros cursos.

Contacto comercial: contacto comercial vía canales del mantenedor (ver `docs/OPEN_SOURCE_STRATEGY.md`).
