# Uso responsable de GratiaMesh

Documento **laico y operativo** para administradores y docentes. Complementa la licencia Apache-2.0 y [`SECURITY.md`](../SECURITY.md).  
Basado en principios de **custodia de la persona**, transparencia y soberanía de datos frente a la IA — sin constituir asesoramiento legal.

Estrategia de producto: [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §0.

---

## 1. Compromiso del proyecto

GratiaMesh se ofrece para que las organizaciones **custodien** a las personas afectadas por la IA:

- El **humano** mantiene la responsabilidad moral y operativa de las decisiones importantes.
- La plataforma favorece **transparencia**, **auto-alojamiento** y **multi-proveedor** (menos concentración de poder).
- La **ética aplicada** la define cada despliegue mediante políticas exportables ([`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md)), no solo el vendor.

**Pregunta guía:** ¿Este uso hace la vida de las personas afectadas más digna y comprensible, o solo más eficiente?

---

## 2. Lo que GratiaMesh es y no es

| Es | No es |
|----|-------|
| Gateway y mesh para LLM, RAG y agentes bajo tu infraestructura | Sustituto de juicio humano en decisiones críticas |
| Herramienta con trazas, cuotas y políticas configurables | Conciencia, empatía ni relación personal auténtica |
| Software open source auditable | Garantía de veracidad de las respuestas del modelo |

Los modelos pueden **simular** empatía o certeza; no **conocen** las consecuencias morales de sus salidas.

---

## 3. Usos prohibidos o inaceptables

Queda prohibido desplegar GratiaMesh para:

1. **Decisiones letales o de daño grave** delegadas a sistemas automáticos sin supervisión humana calificada.
2. **Vigilancia masiva** o perfilado de personas sin base legal, transparencia y vías de recurso.
3. **Manipulación** deliberada (desinformación, deepfakes para engaño, explotación de menores).
4. **Discriminación** sistemática mediante reglas o datos de entrenamiento no auditados.
5. Cualquier uso que viole la ley aplicable en tu jurisdicción.

Reporta usos indebidos del **software** vía [`SECURITY.md`](../SECURITY.md). Reporta **contenido** generado según las políticas de tu organización.

---

## 4. Buenas prácticas de despliegue

### 4.1 Responsabilidad y transparencia

- Designa un **responsable** del despliegue (admin/docente/coordinador).
- Activa **auditoría** y revisión periódica de `usage_log` / trazas (Langfuse opt-in).
- Informa a los usuarios finales de que interactúan con IA, no con una persona.

### 4.2 Prudencia y límites

- Configura **cuotas de tokens** para estudiantes y entornos de prueba ([`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md)).
- Usa **kill-switch** de agentes (`enabled=false`) ante incidentes.
- Evalúa madurez con [Agent Reliability Score](../../docs/AGENT_RELIABILITY_SCORE_METODOLOGIA_GRATIAMESH.md) antes de producción.

### 4.3 Educación y menores

- La IA **no sustituye** al docente; apoya con citas y materiales del curso.
- Despliega presets educativos: [`presets/education/`](../presets/education/) y [`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md).
- Limita tools externas (email, navegación autónoma) en entornos de examen.
- Consulta la guía **IA y menores** en el quickstart educativo.

### 4.4 Datos y soberanía

- Mantén PostgreSQL y objetos en **tu** red; no envíes datos sensibles a proveedores LLM sin revisión contractual.
- Marca knowledge con metadatos `containsPII` cuando corresponda (roadmap OWL Core).
- No actives telemetría salvo opt-in consciente.

### 4.5 Trabajo y organización

- Comunica que la automatización debe **liberar tiempo con supervisión**, no eliminar roles sin recualificación.
- Documenta impacto en procesos (plantilla sugerida en quickstart educativo).

---

## 5. Participación ética (open source)

- Las políticas de guardrail deben poder **exportarse, revisarse y discutirse** en tu institución o fork.
- Contribuciones al proyecto: [`CONTRIBUTING.md`](CONTRIBUTING.md) + DCO.
- “No sirve una IA más moral si esa moral la deciden unos pocos” — las reglas son tuyas; el motor es común.

---

## 6. Enlaces

| Documento | Contenido |
|-----------|-----------|
| [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) | Esquema técnico de rules |
| [`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md) | Despliegue en centros educativos |
| [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) | Core vs Enterprise, marco ético §0 |
| [`TODO.md`](../PUBLIC_ROADMAP.md) | Backlog priorizado por segmento |
