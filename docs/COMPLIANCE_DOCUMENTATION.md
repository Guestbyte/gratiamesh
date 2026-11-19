# Documentation required for a GratiaMesh production instance

> Master list of documents a GratiaMesh instance should have to meet **international standards** (SOC2, ISO27001, GDPR) and **Spanish standards** (ENS, LOPDGDD, LSSI). Aligned with P0 §11.8 and P1 (research #6).

**Status:** research (Jun 2026) · **Priority:** high · **Effort:** 1–2 months (short term) + 6–12 months (medium term)

---

## 1. Why this matters

If GratiaMesh goes to an enterprise client (banking, government, health, utilities), the **compliance officer** will request, before approving installation, a set of documents. Without them, there is no contract.

Dify has them as SaaS (SOC2 Type II on Cloud plans, GDPR-compliant). As OSS, you **do not certify the product**, but you **facilitate certification of the integrator** who deploys it. The difference is:

- **Dify certifies its SaaS**: a client using Dify Cloud inherits that certification.
- **GratiaMesh certifies the ability to be certified**: an integrator deploying GratiaMesh on their infrastructure can pass audit because the docs exist.

---

## 2. Applicable regulations (summary)

| Regulation | Applies to | What it requires |
|-----------|----------|-----------|
| **GDPR** (EU Regulation 2016/679) | Any org processing EU citizens' data | DPA, legal basis, data subject rights, breach notification, privacy by design |
| **LOPDGDD** (Spanish LO 3/2018) | Organizations in Spain | GDPR + right to erasure + LSSI |
| **LSSI** (Law 34/2002) | Information society services in Spain | Cookies, identification, e-commerce |
| **ENS** (RD 311/2022, Spain) | Spanish public sector and suppliers | ALTA/MEDIA/BASICA categories; CCN-STIC controls |
| **ISO 27001** | International (BSI, AENOR) | ISMS, Annex A controls, stage 1+2 audit |
| **SOC 2** (AICPA) | SaaS / cloud providers | 5 Trust Services Criteria (Security, Availability, Processing Integrity, Confidentiality, Privacy) |
| **PCI-DSS** | If processing payments | — (GratiaMesh does not process payments; N/A) |
| **HIPAA** | If processing US health data | — (not the typical GratiaMesh case; EU clients with health data may ask for equivalents) |
| **NIS2** (EU 2022/2555) | Essential and important entities | Risk management, incident notification, governance |
| **DORA** (EU 2022/2554) | Financial sector | Digital operational resilience, third-party risk |

**For GratiaMesh OSS:** GDPR + LOPDGDD + LSSI always. ENS if targeting Spanish public sector. ISO 27001 + SOC 2 if you want certification. NIS2/DORA if customers are essential operators or financial sector.

---

## 3. Mandatory documents (all deployments)

### 3.1 Operational documents (in repo, versioned)

| Document | Location | Content | Effort |
|-----------|-----------|-----------|--------|
| **`README.md`** | root | Quickstart, features, requirements, contact | done |
| **`LICENSE`** | root | Apache-2.0 | done |
| **`CHANGELOG.md`** | root | Change history (Conventional Commits) | partial |
| **`CODE_OF_CONDUCT.md`** | root | Contributor Covenant | missing |
| **`CONTRIBUTING.md`** | `docs/` | How to contribute (PR template, dev setup) | partial |
| **`SECURITY.md`** | root | Security policy: how to report vulnerabilities, supported versions | missing |
| **`GOVERNANCE.md`** | `docs/` | OSS governance model (BDFL, lazy consensus, etc.) | missing |
| **`CODEOWNERS`** | root | Maintainers per area | missing |
| **`.well-known/security.txt`** | root | Security contact (RFC 9116) | missing |
| **`.well-known/change-log`** | root | Security change RSS (draft RFC) | missing |

### 3.2 Technical documentation (in `docs/`)

| Document | Location | Content | Effort |
|-----------|-----------|-----------|--------|
| **`ARCHITECTURE.md`** | `docs/` | Design decisions, diagrams | exists |
| **`DEPLOY.md`** | `docs/` | Production deployment | exists |
| **`OPERATIONS.md`** | `docs/` | Runbooks, monitoring, troubleshooting | exists |
| **`CONTRIBUTING.md`** | `docs/` | Dev setup, testing, code style | exists |
| **`OPEN_SOURCE_STRATEGY.md`** | `docs/` | Business model, segmentation | exists |
| **`SECURITY.md`** | `docs/` | Threat model, implemented controls | missing — **CRITICAL** |
| **`AUTH.md`** | `docs/` | How auth, OIDC, RBAC, MFA work | partial |
| **`DATA_PROCESSING.md`** | `docs/` | What data is processed, where, retention | missing — **GDPR art. 30** |
| **`SUBPROCESSORS.md`** | `docs/` | Subprocessor list (Bifrost, Tika, SeaweedFS) | missing — **GDPR art. 28** |
| **`PRIVACY.md`** | `docs/` | Privacy policy if offering SaaS | missing |
| **`COOKIE_POLICY.md`** | `docs/` | Cookies used (auth, analytics) | missing — **LSSI** |
| **`DPA.md`** | `docs/` | Data Processing Agreement template | missing — **GDPR** |
| **`INCIDENT_RESPONSE.md`** | `docs/` | Incident response plan (72h breach notification) | missing — **GDPR art. 33** |
| **`THREAT_MODEL.md`** | root/docs | STRIDE-style threat model | partial — **ISO 27001 A.5.7** |
| **`PENETRATION_TEST_REPORT.md`** | `docs/` | Latest pentest results (annual) | missing — **ISO 27001 A.8.29** |
| **`RISK_ASSESSMENT.md`** | `docs/` | Risk analysis | missing — **ISO 27001 cl. 6.1, A.5.2** |
| **`SBOM.md`** | `docs/` | Software Bill of Materials (CycloneDX) | missing — **NIS2, EO 14028** |
| **`VULNERABILITY_DISCLOSURE.md`** | `docs/` | Disclosure policy, published CVEs | missing — **ISO 27001 A.5.31** |
| **`BACKUP_POLICY.md`** | `docs/` | Backup policy, retention, RTO/RPO | missing — **ISO 27001 A.5.30, A.8.13** |
| **`BUSINESS_CONTINUITY.md`** | `docs/` | Continuity plan (DR) | missing — **ISO 27001 A.5.30** |
| **`ACCESS_CONTROL.md`** | `docs/` | RBAC model, segmentation, least privilege | missing — **ISO 27001 A.5.15** |
| **`CRYPTO_POLICY.md`** | `docs/` | Encryption policy (TLS, at-rest, KMS) | missing — **ISO 27001 A.8.24** |
| **`CHANGE_MANAGEMENT.md`** | `docs/` | How changes are managed (PR review, CI/CD) | missing — **ISO 27001 A.8.32** |
| **`LOGGING_POLICY.md`** | `docs/` | What is logged, retention, log access | missing — **ISO 27001 A.8.15** |
| **`TRAINING.md`** | `docs/` | How to train new contributors on security | missing — **ISO 27001 A.6.3** |

---

## 4. ENS-specific documents (RD 311/2022, Spanish public sector)

ENS has 3 categories (ALTA, MEDIA, BAJA). GratiaMesh is typically used at MEDIA or ALTA for public sector.

### 4.1 Operational framework (ENS Annex II)

| Measure | MEDIA category | ALTA category |
|--------|----------------|----------------|
| Asset inventory | yes | yes |
| Roles and responsibilities | yes | yes |
| Security policy | yes | yes |
| Risk management | yes | yes |
| Compliance plan | yes | yes |
| Audit | every 2 years | every year |
| Training | every 2 years | every year |

### 4.2 Technical measures (ENS Annex III)

| Measure | MEDIA | ALTA |
|--------|-------|------|
| Identification and authentication | yes | yes + mandatory MFA |
| Access control | yes | yes + least privilege + quarterly review |
| Separation of duties | partial | yes |
| Activity logging | yes | yes + centralized + correlation |
| Backups | yes | yes + quarterly restore tests |
| Communications protection | TLS 1.2+ | TLS 1.3 only |
| Information protection | encryption at rest | encryption + HSM |
| Incident management | yes | yes + 24/7 response |
| Service continuity | RTO < 24h | RTO < 4h, RPO < 1h |
| Monitoring | yes | yes + external SOC |

### 4.3 ENS-specific documents you must have

| Document | Description |
|-----------|-------------|
| **Statement of Applicability (SoA)** | Which Annex II/III measures apply and how they are met |
| **Corporate security policy** | Document signed by management |
| **Acceptable use policy** | For internal and external users |
| **Incident management procedure** | How incidents are notified, escalated, resolved |
| **Audit procedure** | How compliance is measured |
| **Formal risk analysis** | Methodology + results |
| **Contingency plan** | Documented RTO/RPO |
| **Approval record** | By management / security officer |

---

## 5. GDPR documents (arts. 5, 24, 25, 28, 30, 32, 33)

| Document | GDPR article | Effort |
|-----------|---------------|----------|
| **Record of processing activities** | art. 30 | 1 week |
| **Impact assessment (DPIA)** | art. 35 (if applicable) | 2–3 weeks |
| **Customer DPA** (template) | art. 28 | 1 week |
| **Public privacy policy** | arts. 13–14 | 1 week |
| **Cookie policy** | art. 5(3) + LSSI | 1 week |
| **Breach notification procedure** (72h to supervisory authority) | art. 33 | 1 week |
| **Data subject rights mechanism** | arts. 15–22 | 2 weeks (endpoint + UI) |
| **International transfer assessment** | arts. 44–49 | 1 week |

---

## 6. ISO 27001 documents (Annex A — 93 controls in 4 themes)

### 6.1 A.5 — Organizational controls (37 controls)

Examples:
- A.5.1 Information security policies
- A.5.7 Threat intelligence
- A.5.10 Acceptable use of information
- A.5.15 Access control
- A.5.19 Supplier relationships
- A.5.23 Security for cloud services
- A.5.31 Legal and regulatory compliance preparation

### 6.2 A.6 — People controls (8 controls)

- A.6.1 Screening
- A.6.3 Awareness and training
- A.6.5 Responsibilities after change or termination of employment
- A.6.6 Confidentiality agreements
- A.6.8 Information security event reporting

### 6.3 A.7 — Physical controls

- A.7.1 Physical security perimeters
- A.7.4 Physical security monitoring
- (Mostly N/A for OSS; applies to the customer's data center)

### 6.4 A.8 — Technological controls (34 controls)

- A.8.1 User endpoint devices
- A.8.5 Secure authentication
- A.8.9 Configuration management
- A.8.13 Information backup
- A.8.15 Logging
- A.8.16 Monitoring activities
- A.8.21 Security of network services
- A.8.24 Use of cryptography
- A.8.28 Secure coding
- A.8.29 Security testing in development and acceptance

---

## 7. SOC 2 documents (5 Trust Services Criteria)

| Criterion | What it requires | Typical documents |
|----------|----------|-------------------|
| **CC1 — Control Environment** | Code of conduct, governance, accountability | Code of conduct, board charter, ethics policy |
| **CC2 — Communication and Information** | Internal/external communication, reporting | Incident comms, change notifications |
| **CC3 — Risk Assessment** | Risk identification and analysis | Risk register, threat model |
| **CC4 — Monitoring Activities** | Continuous control monitoring | Monitoring dashboard, control tests |
| **CC5 — Control Activities** | Operational controls | Policies + procedures (all §3–6 of this doc) |
| **CC6 — Logical and Physical Access** | Access controls | Access Control policy + RBAC docs |
| **CC7 — System Operations** | System operation | OPERATIONS.md, runbooks, change management |
| **CC8 — Change Management** | Change management | CHANGELOG, release process, CI/CD pipeline |
| **CC9 — Risk Mitigation** | Risk mitigation | Business continuity, incident response |
| **A — Availability** | Uptime, DR | BCP/DR plan, RTO/RPO |
| **C — Confidentiality** | Sensitive data protection | Crypto policy, data classification |
| **PI — Processing Integrity** | Correct inputs/outputs | Testing, validation, monitoring |
| **P — Privacy** | End-to-end privacy | DPIA, privacy policy, data subject rights |

---

## 8. Operational plan (short term 1–2 months)

### 8.1 Weeks 1–2: Critical documents

| Doc | Effort | Why critical |
|-----|--------|-----------------|
| `SECURITY.md` (root) | 1 week | How to report vulnerabilities; supported version table |
| `THREAT_MODEL.md` | 1–2 weeks | STRIDE for 5–10 main assets |
| `CODE_OF_CONDUCT.md` | 1 day | Contributor Covenant, prerequisite for SaaS governance |
| `.well-known/security.txt` | 1 day | RFC 9116, scanned by security tools |
| `DATA_PROCESSING.md` | 1 week | GDPR art. 30 |

### 8.2 Weeks 3–4: Policy + audit

| Doc | Effort | Why |
|-----|--------|---------|
| `INCIDENT_RESPONSE.md` | 1 week | GDPR art. 33 (72h notification) |
| `CRYPTO_POLICY.md` | 1 week | ISO 27001 A.8.24 |
| `ACCESS_CONTROL.md` | 1 week (with PLAN_RBAC_AND_KEYCLOAK.md) | ISO 27001 A.5.15 |
| `LOGGING_POLICY.md` | 1 week | ISO 27001 A.8.15 |
| `BACKUP_POLICY.md` | 1 week | ISO 27001 A.5.30 |
| `SBOM.md` | 1 week (with `make sbom`) | NIS2 |

### 8.3 Weeks 5–8: Maturity + compliance

| Doc | Effort | Why |
|-----|--------|---------|
| `RISK_ASSESSMENT.md` | 2 weeks | ISO 27001 cl. 6.1, ENS |
| `CHANGE_MANAGEMENT.md` | 1 week | ISO 27001 A.8.32 |
| `DPA.md` template | 1 week | GDPR art. 28 |
| `PRIVACY.md` + `COOKIE_POLICY.md` | 1 week | GDPR + LSSI |
| `TRAINING.md` | 1 week | ISO 27001 A.6.3 |
| `VULNERABILITY_DISCLOSURE.md` | 1 week | ISO 27001 A.5.31 |
| `BUSINESS_CONTINUITY.md` | 1 week | ISO 27001 A.5.30, ENS |

### 8.4 Months 9–12 (medium term): audits + certification

| Activity | Effort | Cost |
|-----------|--------|-------|
| External penetration test | 4–6 weeks | $20k–$50k |
| ISO 27001 stage 1 audit | 1–2 months | $30k–$80k |
| ISO 27001 stage 2 + cert | 3–6 months | (included) |
| SOC 2 Type II audit | 3–12 months | $50k–$150k |
| ENS categorization + audit | 3–6 months | $20k–$60k |

---

## 9. Helpful tools

| Tool | Purpose | License | Cost |
|-------------|----------|---------|-------|
| **[Comp AI](https://www.trycomp.ai/)** | Automate SOC2/ISO27001 evidence | Apache-2.0 | Free + enterprise |
| **[Vanta](https://www.vanta.com/)** | Same, SaaS | proprietary | $$$ |
| **[Drata](https://drata.com/)** | Same | proprietary | $$$ |
| **[OSCAL](https://pages.nist.gov/OSCAL/)** | Standard format for documentation | Public domain | Free |
| **[CycloneDX](https://cyclonedx.org/)** | SBOM format | Apache-2.0 | Free |
| **[Sigstore](https://www.sigstore.dev/)** | Cryptographic release signing | Apache-2.0 | Free |
| **[Trivy](https://trivy.dev/)** | Vulnerability scanning | Apache-2.0 | Free (already in Makefile) |

---

## 10. Priority matrix

| Document | Effort | Impact | When |
|-----------|----------|---------|--------|
| SECURITY.md | 1 wk | critical | week 1 |
| THREAT_MODEL.md | 1–2 wk | critical | week 1–2 |
| INCIDENT_RESPONSE.md | 1 wk | critical (GDPR 72h) | week 3 |
| CRYPTO_POLICY.md | 1 wk | high | week 3 |
| DATA_PROCESSING.md | 1 wk | high (GDPR) | week 2 |
| ACCESS_CONTROL.md | 1 wk | high (with RBAC plan) | week 4 |
| BACKUP_POLICY.md | 1 wk | high | week 4 |
| LOGGING_POLICY.md | 1 wk | high | week 4 |
| SBOM.md + make sbom | 1 wk | high (NIS2) | week 4 |
| CHANGE_MANAGEMENT.md | 1 wk | medium | week 5–6 |
| RISK_ASSESSMENT.md | 2 wk | high (ISO 27001) | week 5–6 |
| CODE_OF_CONDUCT.md | 1 day | medium | week 1 |
| .well-known/security.txt | 1 day | medium | week 1 |
| TRAINING.md | 1 wk | medium (ISO) | week 7–8 |
| VULNERABILITY_DISCLOSURE.md | 1 wk | medium (ISO) | week 7–8 |
| BUSINESS_CONTINUITY.md | 1 wk | high (ISO) | week 7–8 |
| DPA.md | 1 wk | high (GDPR) | week 5–6 |
| PRIVACY.md + COOKIE_POLICY.md | 1 wk | high (GDPR+LSSI) | week 5–6 |

---

## 11. Cross references

- P0 §11.8 — SOC2/ISO27001 cost analysis.
- [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) — required for `ACCESS_CONTROL.md`.
- [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) — business model + segmentation.
- PUBLIC_ROADMAP / research #6 — updated entry.
- External:
  - [GDPR consolidated text](https://gdpr-info.eu/)
  - [ENS RD 311/2022](https://www.boe.es/buscar/act.php?id=BOE-A-2022-7191)
  - [LOPDGDD LO 3/2018](https://www.boe.es/buscar/act.php?id=BOE-A-2018-16673)
  - [ISO 27001:2022](https://www.iso.org/standard/27001)
  - [SOC 2 AICPA](https://www.aicpa-cima.com/topic/audit-assurance/audit-and-assurance-greater-than-soc-2)
  - [CCN-STIC guides](https://www.ccn-cert.cni.es/publico/seriesCCN-STIC/series/940-ccn-stic-800)