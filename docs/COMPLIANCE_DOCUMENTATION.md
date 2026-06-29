# Documentación necesaria para una instancia de GratiaMesh en producción

> Lista maestra de documentos que una instancia de GratiaMesh debe tener para cumplir con **normativa internacional** (SOC2, ISO27001, GDPR) y **normativa española** (ENS, LOPDGDD, LSSI). Alineado con `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.8 y `TODO.md` (investigación #6).

**Estado:** investigación (jun 2026) · **Prioridad:** 🟢 Alta · **Esfuerzo:** 1-2 meses (corto plazo) + 6-12 meses (medio plazo)

---

## 1. Por qué esto importa

Si GratiaMesh va a un cliente enterprise (banca, gov, salud, utilities), el **compliance officer** va a pedir, antes de aprobar la instalación, un conjunto de documentos. Sin ellos, no hay contrato.

Dify los tiene como SaaS (SOC2 Type II en planes Cloud, GDPR-compliant). Tú, como OSS, **no certificas el producto**, pero **facilitas la certificación del integrador** que lo despliega. La diferencia es:

- **Dify certifica su SaaS**: el cliente que usa Dify Cloud hereda la cert.
- **GratiaMesh certifica la capacidad de ser certificado**: el integrador que despliega GratiaMesh en su infra puede pasar su auditoría porque los docs existen.

---

## 2. Normativas aplicables (resumen)

| Normativa | Aplica a | Qué exige |
|-----------|----------|-----------|
| **GDPR** (Reglamento UE 2016/679) | Cualquier empresa con datos de ciudadanos UE | DPA, base legal, derechos ARCO, breach notification, privacy by design |
| **LOPDGDD** (LO 3/2018, España) | Empresas en España | GDPR + derecho al olvido + LSSI |
| **LSSI** (Ley 34/2002) | Servicios de la sociedad de la información en España | Cookies, identificación, comercio electrónico |
| **ENS** (RD 311/2022, España) | Sector público español y proveedores | Categorías ALTA/MEDIA/BASICA; controles CCN-STIC |
| **ISO 27001** | Internacional (BSI, AENOR) | ISMS, controles Anexo A, auditoría stage 1+2 |
| **SOC 2** (AICPA) | SaaS / cloud providers | 5 Trust Services Criteria (Security, Availability, Processing Integrity, Confidentiality, Privacy) |
| **PCI-DSS** | Si procesa pagos | — (GratiaMesh no procesa pagos, no aplica) |
| **HIPAA** | Si procesa datos de salud en USA | — (GratiaMesh no es el caso típico, pero clientes EU con datos de salud pueden pedir equivalentes) |
| **NIS2** (UE 2022/2555) | Operadores esenciales e importantes | Gestión de riesgos, notificación de incidentes, governance |
| **DORA** (UE 2022/2554) | Sector financiero | Resiliencia operativa digital, third-party risk |

**Para GratiaMesh OSS**: GDPR + LOPDGDD + LSSI siempre. ENS si vas a sector público español. ISO 27001 + SOC 2 si quieres certificar. NIS2/DORA si tus clientes son operadores esenciales o sector financiero.

---

## 3. Documentos obligatorios (todos los deployments)

### 3.1 Documentos operativos (en repo, versionados)

| Documento | Ubicación | Contenido | Effort |
|-----------|-----------|-----------|--------|
| **`README.md`** | root | Quickstart, features, requisitos, contacto | ✅ ya existe |
| **`LICENSE`** | root | Apache-2.0 | ✅ ya existe |
| **`CHANGELOG.md`** | root | Historial de cambios (Conventional Commits) | 🟡 parcial |
| **`CODE_OF_CONDUCT.md`** | root | Contributor Covenant | ❌ falta |
| **`CONTRIBUTING.md`** | `docs/` | Cómo contribuir (PR template, dev setup) | 🟡 parcial |
| **`SECURITY.md`** | root | Política de seguridad: cómo reportar vulnerabilidades, versiones soportadas | ❌ falta |
| **`GOVERNANCE.md`** | `docs/` | Modelo de gobierno OSS (BDFL, lazy consensus, etc.) | ❌ falta |
| **`CODEOWNERS`** | root | Mantenedores por área | ❌ falta |
| **`.well-known/security.txt`** | root | Contacto de seguridad (RFC 9116) | ❌ falta |
| **`.well-known/change-log`** | root | RSS de cambios de seguridad (draft RFC) | ❌ falta |

### 3.2 Documentación técnica (en `docs/`)

| Documento | Ubicación | Contenido | Effort |
|-----------|-----------|-----------|--------|
| **`ARCHITECTURE.md`** | `docs/` | Decisiones de diseño, diagramas | ✅ existe |
| **`DEPLOY.md`** | `docs/` | Cómo desplegar en producción | ✅ existe |
| **`OPERATIONS.md`** | `docs/` | Runbooks, monitoring, troubleshooting | ✅ existe |
| **`CONTRIBUTING.md`** | `docs/` | Setup de dev, testing, code style | ✅ existe |
| **`OPEN_SOURCE_STRATEGY.md`** | `docs/` | Modelo de negocio, segmentación | ✅ existe |
| **`SECURITY.md`** | `docs/` | Threat model, controles implementados | ❌ falta — **CRÍTICO** |
| **`AUTH.md`** | `docs/` | Cómo funciona auth, OIDC, RBAC, MFA | 🟡 parcial |
| **`DATA_PROCESSING.md`** | `docs/` | Qué datos se procesan, dónde, retention | ❌ falta — **GDPR art. 30** |
| **`SUBPROCESSORS.md`** | `docs/` | Lista de subprocesadores (Bifrost, Tika, SeaweedFS) | ❌ falta — **GDPR art. 28** |
| **`PRIVACY.md`** | `docs/` | Privacy policy si ofrece SaaS | ❌ falta |
| **`COOKIE_POLICY.md`** | `docs/` | Cookies usadas (auth, analytics) | ❌ falta — **LSSI** |
| **`DPA.md`** | `docs/` | Data Processing Agreement template | ❌ falta — **GDPR** |
| **`INCIDENT_RESPONSE.md`** | `docs/` | Plan de respuesta a incidentes (breach notification 72h) | ❌ falta — **GDPR art. 33** |
| **`THREAT_MODEL.md`** | `docs/` | STRIDE-style threat model | ❌ falta — **ISO 27001 A.5.7** |
| **`PENETRATION_TEST_REPORT.md`** | `docs/` | Resultado del último pentest (anual) | ❌ falta — **ISO 27001 A.8.29** |
| **`RISK_ASSESSMENT.md`** | `docs/` | Análisis de riesgos | ❌ falta — **ISO 27001 cl. 6.1, A.5.2** |
| **`SBOM.md`** | `docs/` | Software Bill of Materials (formato CycloneDX) | ❌ falta — **NIS2, EO 14028** |
| **`VULNERABILITY_DISCLOSURE.md`** | `docs/` | Política de disclosure, CVEs publicados | ❌ falta — **ISO 27001 A.5.31** |
| **`BACKUP_POLICY.md`** | `docs/` | Política de backups, retention, RTO/RPO | ❌ falta — **ISO 27001 A.5.30, A.8.13** |
| **`BUSINESS_CONTINUITY.md`** | `docs/` | Plan de continuidad (DR) | ❌ falta — **ISO 27001 A.5.30** |
| **`ACCESS_CONTROL.md`** | `docs/` | Modelo RBAC, segmentación, least privilege | ❌ falta — **ISO 27001 A.5.15** |
| **`CRYPTO_POLICY.md`** | `docs/` | Política de cifrado (TLS, at-rest, KMS) | ❌ falta — **ISO 27001 A.8.24** |
| **`CHANGE_MANAGEMENT.md`** | `docs/` | Cómo se gestionan cambios (PR review, CI/CD) | ❌ falta — **ISO 27001 A.8.32** |
| **`LOGGING_POLICY.md`** | `docs/` | Qué se loguea, retention, acceso a logs | ❌ falta — **ISO 27001 A.8.15** |
| **`TRAINING.md`** | `docs/` | Cómo entrenar a nuevos contribuidores en seguridad | ❌ falta — **ISO 27001 A.6.3** |

---

## 4. Documentos específicos ENS (RD 311/2022, sector público España)

ENS tiene 3 categorías (ALTA, MEDIA, BAJA). GratiaMesh típicamente se usaría en MEDIA o ALTA para sector público.

### 4.1 Marco operativo (ENS Anexo II)

| Medida | Categoría MEDIA | Categoría ALTA |
|--------|----------------|----------------|
| Inventario de activos | ✅ | ✅ |
| Roles y responsabilidades | ✅ | ✅ |
| Política de seguridad | ✅ | ✅ |
| Gestión de riesgos | ✅ | ✅ |
| Plan de adecuación | ✅ | ✅ |
| Auditoría | cada 2 años | cada año |
| Formación | cada 2 años | cada año |

### 4.2 Medidas técnicas (ENS Anexo III)

| Medida | MEDIA | ALTA |
|--------|-------|------|
| Identificación y autenticación | ✅ | ✅ + MFA obligatorio |
| Control de acceso | ✅ | ✅ + least privilege + revisión trimestral |
| Separación de funciones | 🟡 | ✅ |
| Registro de actividad (logs) | ✅ | ✅ + centralizado + correlación |
| Copias de seguridad | ✅ | ✅ + pruebas de restore trimestrales |
| Protección de comunicaciones | ✅ TLS 1.2+ | ✅ TLS 1.3 only |
| Protección de la información | cifrado at rest | cifrado + HSM |
| Gestión de incidentes | ✅ | ✅ + respuesta 24/7 |
| Continuidad del servicio | RTO < 24h | RTO < 4h, RPO < 1h |
| Monitorización | ✅ | ✅ + SOC externo |

### 4.3 Documentos específicos ENS que debes tener

| Documento | Descripción |
|-----------|-------------|
| **Declaración de Aplicabilidad (DdA)** | Qué medidas del Anexo II/III aplican y cómo se cumplen |
| **Política de seguridad corporativa** | Documento firmado por dirección |
| **Normas de uso** | Para usuarios internos y externos |
| **Procedimiento de gestión de incidentes** | Cómo se notifica, escala, resuelve |
| **Procedimiento de auditoría** | Cómo se mide el cumplimiento |
| **Análisis de riesgos formal** | Metodología + resultados |
| **Plan de contingencia** | RTO/RPO documentados |
| **Acta de aprobación** | Por la dirección / responsable de seguridad |

---

## 5. Documentos GDPR (art. 5, 24, 25, 28, 30, 32, 33)

| Documento | Artículo GDPR | Esfuerzo |
|-----------|---------------|----------|
| **Registro de actividades de tratamiento** | art. 30 | 1 semana |
| **Análisis de impacto (DPIA)** | art. 35 (si aplica) | 2-3 semanas |
| **DPA con clientes** (template) | art. 28 | 1 semana |
| **Política de privacidad pública** | art. 13-14 | 1 semana |
| **Política de cookies** | art. 5(3) + LSSI | 1 semana |
| **Procedimiento de breach notification** (72h AEPD) | art. 33 | 1 semana |
| **Mecanismo de derechos ARCO** | art. 15-22 | 2 semanas (endpoint + UI) |
| **Evaluación de transferencias internacionales** | art. 44-49 | 1 semana |

---

## 6. Documentos ISO 27001 (Anexo A — 93 controles en 4 temas)

### 6.1 A.5 — Controles organizacionales (37 controles)

Ejemplos:
- A.5.1 Políticas de seguridad de la información
- A.5.7 Inteligencia de amenazas
- A.5.10 Aceptación de uso de la información
- A.5.15 Control de acceso
- A.5.19 Relaciones con proveedores
- A.5.23 Seguridad en el uso de servicios cloud
- A.5.31 Preparación para el cumplimiento legal

### 6.2 A.6 — Controles de personas (8 controles)

- A.6.1 Selección de personal
- A.6.3 Concienciación y educación
- A.6.5 Responsabilidad tras el cambio o terminación de empleo
- A.6.6 Acuerdos de confidencialidad
- A.6.8 Notificación de eventos de seguridad de la información

### 6.3 A.7 — Controles físicos

- A.7.1 Perímetro de seguridad física
- A.7.4 Monitorización de seguridad física
- (Mayormente N/A para OSS; aplica al data center del cliente)

### 6.4 A.8 — Controles tecnológicos (34 controles)

- A.8.1 Dispositivos de usuario final
- A.8.5 Autenticación segura
- A.8.9 Gestión de configuración
- A.8.13 Copias de seguridad
- A.8.15 Registro de eventos (logging)
- A.8.16 Actividades de monitorización
- A.8.21 Seguridad de servicios de red
- A.8.24 Uso de criptografía
- A.8.28 Codificación segura
- A.8.29 Pruebas de seguridad en desarrollo y aceptación

---

## 7. Documentos SOC 2 (5 Trust Services Criteria)

| Criterio | Qué exige | Documentos típicos |
|----------|----------|-------------------|
| **CC1 — Control Environment** | Código de conducta, governance, accountability | Code of conduct, board charter, ethics policy |
| **CC2 — Communication and Information** | Comunicación interna/externa, reporting | Incident comms, change notifications |
| **CC3 — Risk Assessment** | Identificación y análisis de riesgos | Risk register, threat model |
| **CC4 — Monitoring Activities** | Monitorización continua de controles | Monitoring dashboard, control tests |
| **CC5 — Control Activities** | Controles de operación | Policies + procedures (todos los §3-4-5-6 de este doc) |
| **CC6 — Logical and Physical Access** | Controles de acceso | Access Control policy + RBAC docs |
| **CC7 — System Operations** | Operación del sistema | OPERATIONS.md, runbooks, change management |
| **CC8 — Change Management** | Gestión de cambios | CHANGELOG, release process, CI/CD pipeline |
| **CC9 — Risk Mitigation** | Mitigación de riesgos | Business continuity, incident response |
| **A — Availability** | Uptime, DR | BCP/DR plan, RTO/RPO |
| **C — Confidentiality** | Protección de datos sensibles | Crypto policy, data classification |
| **PI — Processing Integrity** | Inputs/outputs correctos | Testing, validation, monitoring |
| **P — Privacy** | Privacidad end-to-end | DPIA, privacy policy, ARCO |

---

## 8. Plan operativo (corto plazo 1-2 meses)

### 8.1 Semana 1-2: Documentos críticos

| Doc | Effort | Por qué crítico |
|-----|--------|-----------------|
| `SECURITY.md` (raíz) | 1 semana | Cómo reportar vulnerabilidades; tabla de versiones soportadas |
| `THREAT_MODEL.md` | 1-2 semanas | STRIDE de los 5-10 assets principales |
| `CODE_OF_CONDUCT.md` | 1 día | Contributor Covenant, pre-requisito para SaaS governance |
| `.well-known/security.txt` | 1 día | RFC 9116, escaneado por scanners |
| `DATA_PROCESSING.md` | 1 semana | GDPR art. 30 |

### 8.2 Semana 3-4: Política + auditoría

| Doc | Effort | Por qué |
|-----|--------|---------|
| `INCIDENT_RESPONSE.md` | 1 semana | GDPR art. 33 (72h notification) |
| `CRYPTO_POLICY.md` | 1 semana | ISO 27001 A.8.24 |
| `ACCESS_CONTROL.md` | 1 semana (con PLAN_RBAC_AND_KEYCLOAK.md) | ISO 27001 A.5.15 |
| `LOGGING_POLICY.md` | 1 semana | ISO 27001 A.8.15 |
| `BACKUP_POLICY.md` | 1 semana | ISO 27001 A.5.30 |
| `SBOM.md` | 1 semana (con `make sbom`) | NIS2 |

### 8.3 Semana 5-8: Maturity + compliance

| Doc | Effort | Por qué |
|-----|--------|---------|
| `RISK_ASSESSMENT.md` | 2 semanas | ISO 27001 cl. 6.1, ENS |
| `CHANGE_MANAGEMENT.md` | 1 semana | ISO 27001 A.8.32 |
| `DPA.md` template | 1 semana | GDPR art. 28 |
| `PRIVACY.md` + `COOKIE_POLICY.md` | 1 semana | GDPR + LSSI |
| `TRAINING.md` | 1 semana | ISO 27001 A.6.3 |
| `VULNERABILITY_DISCLOSURE.md` | 1 semana | ISO 27001 A.5.31 |
| `BUSINESS_CONTINUITY.md` | 1 semana | ISO 27001 A.5.30, ENS |

### 8.4 Mes 9-12 (medio plazo): auditorías + certificación

| Actividad | Effort | Coste |
|-----------|--------|-------|
| Penetration test externo | 4-6 semanas | $20k-$50k |
| Auditoría ISO 27001 stage 1 | 1-2 meses | $30k-$80k |
| Auditoría ISO 27001 stage 2 + cert | 3-6 meses | (incluido) |
| SOC 2 Type II audit | 3-12 meses | $50k-$150k |
| ENS categorización + auditoría | 3-6 meses | $20k-$60k |

---

## 9. Herramientas que ayudan

| Herramienta | Para qué | Licencia | Coste |
|-------------|----------|---------|-------|
| **[Comp AI](https://www.trycomp.ai/)** | Automatizar evidencia SOC2/ISO27001 | Apache-2.0 | Free + enterprise |
| **[Vanta](https://www.vanta.com/)** | Mismo, SaaS | proprietary | $$$ |
| **[Drata](https://drata.com/)** | Mismo | proprietary | $$$ |
| **[OSCAL](https://pages.nist.gov/OSCAL/)** | Formato estándar para documentation | Public domain | Free |
| **[CycloneDX](https://cyclonedx.org/)** | Formato SBOM | Apache-2.0 | Free |
| **[Sigstore](https://www.sigstore.dev/)** | Firma criptográfica de releases | Apache-2.0 | Free |
| **[Trivy](https://trivy.dev/)** | Vulnerability scanning | Apache-2.0 | Free (ya lo tienes en Makefile) |

---

## 10. Matriz de prioridades

| Documento | Esfuerzo | Impacto | Cuándo |
|-----------|----------|---------|--------|
| SECURITY.md | 1 sem | 🔴 crítico | semana 1 |
| THREAT_MODEL.md | 1-2 sem | 🔴 crítico | semana 1-2 |
| INCIDENT_RESPONSE.md | 1 sem | 🔴 crítico (GDPR 72h) | semana 3 |
| CRYPTO_POLICY.md | 1 sem | 🟡 alto | semana 3 |
| DATA_PROCESSING.md | 1 sem | 🟡 alto (GDPR) | semana 2 |
| ACCESS_CONTROL.md | 1 sem | 🟡 alto (con RBAC plan) | semana 4 |
| BACKUP_POLICY.md | 1 sem | 🟡 alto | semana 4 |
| LOGGING_POLICY.md | 1 sem | 🟡 alto | semana 4 |
| SBOM.md + make sbom | 1 sem | 🟡 alto (NIS2) | semana 4 |
| CHANGE_MANAGEMENT.md | 1 sem | 🟢 medio | semana 5-6 |
| RISK_ASSESSMENT.md | 2 sem | 🟡 alto (ISO 27001) | semana 5-6 |
| CODE_OF_CONDUCT.md | 1 día | 🟢 medio | semana 1 |
| .well-known/security.txt | 1 día | 🟢 medio | semana 1 |
| TRAINING.md | 1 sem | 🟢 medio (ISO) | semana 7-8 |
| VULNERABILITY_DISCLOSURE.md | 1 sem | 🟢 medio (ISO) | semana 7-8 |
| BUSINESS_CONTINUITY.md | 1 sem | 🟡 alto (ISO) | semana 7-8 |
| DPA.md | 1 sem | 🟡 alto (GDPR) | semana 5-6 |
| PRIVACY.md + COOKIE_POLICY.md | 1 sem | 🟡 alto (GDPR+LSSI) | semana 5-6 |

---

## 11. Referencias cruzadas

- `DIFY_VS_GRATIAMESH_ANALYSIS.md` §11.8 — análisis del coste de SOC2/ISO27001.
- `PLAN_RBAC_AND_KEYCLOAK.md` — necesario para `ACCESS_CONTROL.md`.
- `OPEN_SOURCE_STRATEGY.md` — modelo de negocio + segmentación.
- `TODO.md` (investigación #6) — entrada actualizada.
- Externas:
  - [GDPR texto consolidado](https://gdpr-info.eu/)
  - [ENS RD 311/2022](https://www.boe.es/buscar/act.php?id=BOE-A-2022-7191)
  - [LOPDGDD LO 3/2018](https://www.boe.es/buscar/act.php?id=BOE-A-2018-16673)
  - [ISO 27001:2022](https://www.iso.org/standard/27001)
  - [SOC 2 AICPA](https://www.aicpa-cima.com/topic/audit-assurance/audit-and-assurance-greater-than-soc-2)
  - [CCN-STIC guides](https://www.ccn-cert.cni.es/publico/seriesCCN-STIC/series/940-ccn-stic-800)
