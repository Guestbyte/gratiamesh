/* GratiaMesh landing — vanilla JS
   i18n (EN default, ES toggle) · theme toggle · copy button · scroll reveals */
(function () {
  "use strict";

  function skillBase() {
    if (location.hostname === "guestbyte.github.io") {
      return "skills/";
    }
    return "/skills/";
  }

  function applySkillLinks() {
    var base = skillBase();
    document.querySelectorAll("[data-skill-href]").forEach(function (a) {
      a.setAttribute("href", base + "gratia-operate/SKILL.md");
    });
    document.querySelectorAll("[data-skill-index]").forEach(function (a) {
      a.setAttribute("href", base);
    });
  }

  var STRINGS = {
    en: { "nav.how": "How it works", "nav.quickstart": "Quickstart", "nav.skill": "Agent skill", "nav.faq": "FAQ",
      "nav.cta": "Get started",
      "hero.badge": "Apache-2.0 · open source · self-hosted",
      "hero.h1": "Connect your knowledge.<br>Govern your AI.",
      "nav.uc": "Use cases",
      "nav.cap": "Capabilities",
      "uc.title": "Where teams use GratiaMesh",
      "uc.lead": "Real workloads, on infrastructure you control.",
      "uc1.title": "Internal knowledge &amp; SOP assistant",
      "uc1.body": "Engineering, Legal, HR and Support get instant answers grounded in Git repos, Drive/SharePoint, PDFs and runbooks — with mandatory citations and no documents leaving your infrastructure.",
      "uc2.title": "Governed analytics &amp; KPI copilot",
      "uc2.body": "Finance, Ops and Data teams ask about revenue, SLAs or operational metrics backed by certified Gold definitions and glossaries — no conflicting numbers, no invented formulas.",
      "uc3.title": "Sovereign AI gateway for regulated environments",
      "uc3.body": "Public sector, healthcare and financial services run multi-provider agents inside their own VPC or on-prem, with per-team budgets, access policies and full audit trails in your PostgreSQL.",
      "uc4.title": "Sandboxed IT &amp; DevOps automation",
      "uc4.body": "Platform, IT and Security teams connect internal APIs and MCP tools in isolated sandboxes, so agents triage tickets or run routine checks within explicit permission boundaries.",
      "uc5.title": "Pre-production AI evaluation",
      "uc5.body": "Product and ML teams test prompt, model and knowledge changes against their own golden datasets — using the same agent definition in evaluation and in production.",
      "uc6.title": "Self-hosted assistants for education &amp; NGOs",
      "uc6.body": "Schools, universities and nonprofits deploy curriculum-grounded tutors or public-records assistants on modest hardware, with no per-seat SaaS lock-in.",
      "cap.title": "Capabilities",
      "cap.lead": "Grounded answers, certified numbers, guarded agents and controlled spend — on infrastructure that is yours.",
      "cap1.title": "Hybrid RAG &amp; multi-source sync",
      "cap1.body": "PDFs, Office docs, Git repos, web crawl, RSS, S3 and SharePoint. Apache Tika extraction, incremental reindexing and pgvector + full-text hybrid search with inline citations.",
      "cap2.title": "Certified semantic layer &amp; multi-KB data products",
      "cap2.body": "Governed glossary CRUD and metric data products with formula, grain, anchors and owner, enforced by CertifyGate. Create custom schema-first data products and let several knowledge bases fill the same product deterministically, with a dry-run preview before materializing.",
      "cap3.title": "Agents, AI Memory &amp; DuckDB analytics",
      "cap3.body": "Multi-agent workspaces, persistent cross-session AI Memory, local CSV/Parquet analytics with DuckDB, streaming chat (SSE), OpenAI-compatible API and <code>gratiamesh-cli</code>.",
      "cap4.title": "Sandboxed MCP tools &amp; async jobs",
      "cap4.body": "Connect internal APIs and MCP tools inside isolated execution sandboxes (<code>mcp-runner-py</code>) with scoped permissions, a background job queue, DLQ and webhooks.",
      "footer.changelog": "Changelog",
      "hero.gh": "View on GitHub ↗",
      "cap5.title": "Evaluation suites &amp; platform assistant",
      "cap5.body": "Benchmark prompts, models and retrieval against your own golden datasets before release — running the exact same agent definition in eval and production. The built-in <code>gratia-assistant</code> operates the platform through 195 admin tools.",
      "cap6.title": "Multi-provider LLM routing &amp; FinOps",
      "cap6.body": "Use local models (Ollama, vLLM) or cloud providers directly — or via optional Bifrost — with per-team budgets, rate limits, fallback routing and token/cost tracking.",
      "pr5.title": "Security hardening &amp; data-level RBAC V2",
      "pr5.body": "Argon2id passwords, HTTP-only <code>SameSite=Strict</code> cookies, API key rotation, fail-closed auth and a production guard against default credentials. Data-level RBAC V2 adds row-level security, column PII masking (<code>mask</code>, <code>redact</code>, <code>block</code>) with anti-inference, and per-document access control on knowledge.",
      "pr6.title": "Full audit trail &amp; pre-prod eval",
      "pr6.body": "Exportable usage, login and graph-mutation logs, paired with dataset-based evaluation before any agent goes live.",
      "faq6.q": "Which LLM models are supported? Can I run local models?",
      "faq6.a": "OpenAI, Anthropic, Azure, Gemini, OpenRouter, Ollama and vLLM — directly or through optional Bifrost. Mix local and cloud models per agent.",
      "faq7.q": "How does GratiaMesh prevent agents from inventing metrics or hallucinating?",
      "faq7.a": "Hybrid RAG with mandatory source citations, the Gold semantic catalog with certified formulas, grain and anchors, and golden-dataset evaluation before go-live.",
      "faq8.q": "What data sources and tools can I connect?",
      "faq8.a": "PDFs and Office docs via Tika, Git repos, web crawl, RSS, S3/SeaweedFS, SharePoint/M365, DuckDB queries over CSV/Parquet, plus internal or external MCP tools in isolated sandboxes.",
      "faq9.q": "How does it integrate with existing apps and developer workflows?",
      "faq9.a": "OpenAI-compatible API (<code>/v1/responses</code> and <code>/v1/chat/completions</code>), <code>gratiamesh-cli</code>, webhooks, and the <code>gratia-operate</code> skill for Cursor, Claude Code and Codex.",
      "faq10.q": "How is this different from a ChatGPT wrapper or an agent coding framework?",
      "faq10.a": "Chat wrappers lack governance, data connectors and evals; code frameworks leave you building auth, budgets, storage, audit logs and UI from scratch. GratiaMesh ships the whole governed runtime in one Go binary + PostgreSQL.",
      "hero.sub": "GratiaMesh turns your team’s documents, data, and internal tools into AI agents you run on your own infrastructure. Agents search company knowledge, answer data questions with certified metrics, remember context across sessions, and run tools safely — backed by a single Go binary, PostgreSQL, an OpenAI-compatible API, and strict limits on access, cost, and auditability.",
      "hero.cta1": "Get started",
      "chip.license": "Apache-2.0 license", "chip.pg": "PostgreSQL 18", "chip.api": "OpenAI-compatible API",
      "chip.local": "Local models supported", "chip.self": "Self-host · no cloud",
      "how.title": "How it works",
      "how.lead": "From your sources to a cited answer — the technology stays in the background, the control stays with you.",
      "step1.title": "Connect your sources",
      "step1.body": "Upload PDFs, sync Git, crawl the web, read RSS or connect SharePoint. Tika extracts, the chunker prepares.",
      "step2.title": "Weave the context",
      "step2.body": "Embeddings and a hybrid index build in your PostgreSQL. Reindex one document without touching the rest.",
      "step3.title": "Deliver answers with citations",
      "step3.body": "Streaming chat (SSE), OpenAI-compatible API, evaluable agents and a mobile-ready Admin Console. The mesh is ready.",
      "qs.title": "Get started",
      "qs.body": "No repo clone or build needed: download <code>docker-compose.yml</code>, generate a <code>.env</code> with your secrets, and run <code>docker compose --profile memory up -d</code>. Use LLM providers directly or add the optional Bifrost gateway.",
      "skill.title": "Let your coding agent run GratiaMesh",
      "skill.body": "Let Cursor, Claude Code, or Codex operate your GratiaMesh instance for you. Every running instance serves a single <code>SKILL.md</code> file with the exact CLI and REST instructions for its version — download it once into your agent's skills folder.",
      "skill.link": "Open SKILL.md",
      "skill.index": "Skill files",
      "principles.lead": "Governance isn't a settings page. It's the difference between an AI you can defend and one you can't.",
      "principles.title": "Governance by design",
      "pr1.title": "Sovereignty, zero lock-in", "pr1.body": "Your servers, your PostgreSQL 18 + pgvector, your object storage (SeaweedFS/S3) and your choice of local or cloud models.",
      "pr2.title": "Budgets, quotas &amp; kill-switch", "pr2.body": "Daily and monthly spend/token caps per user, team or agent, rate limiting and instant shutoff controls.",
      "pr3.title": "Approvals &amp; sandbox isolation", "pr3.body": "Human-in-the-loop approvals for sensitive actions, plus isolated MCP sandboxes so tool execution never touches the host.",
      "pr4.title": "Certified metric gates (CertifyGate)", "pr4.body": "Production metric products require formula, grain, anchors and a glossary link before certification, preventing silent KPI drift.",
      "faq.title": "Frequently asked questions",
      "faq.lead": "Answers to the objections we hear before someone deploys.",
      "faq1.q": "How much does it cost?",
      "faq1.a": "The software is Apache-2.0, free and complete. You can deploy it yourself; optional professional services (installation, support, training) exist.",
      "faq2.q": "Do I need the cloud?",
      "faq2.a": "No. Everything runs on your infrastructure; models can be local (Ollama, vLLM) or the cloud provider you choose, directly or via optional Bifrost.",
      "faq3.q": "What hardware do I need?",
      "faq3.a": "For the platform, Docker and ~4 GB RAM. Local models require their own hardware.",
      "faq4.q": "Why Go and PostgreSQL?",
      "faq4.a": "A ~25 MB binary, embedded UI, no Redis or external queues: fewer pieces to operate, easier to audit.",
      "faq5.q": "Is it production-ready?",
      "faq5.a": "Gateway, RAG, agents, the Gold catalog, AI Memory and evaluation work today (v0.31.0). See the <a href=\"https://github.com/Guestbyte/gratiamesh/blob/main/CHANGELOG.md\" target=\"_blank\" rel=\"noopener\">changelog</a> and the <a href=\"https://github.com/Guestbyte/gratiamesh/blob/main/PUBLIC_ROADMAP.md\" target=\"_blank\" rel=\"noopener\">public roadmap</a> for what's next.",
      "cta.h2": "Knowledge is a gift. Weave yours.",
      "cta.body": "Clone, deploy and share. GratiaMesh belongs to whoever makes it work.",
      "cta.btn1": "Start with the quickstart", "cta.btn2": "Contribute on GitHub ↗",
      "footer.tag": "The humble weaver of connected knowledge.",
      "footer.product": "Product", "footer.resources": "Resources", "footer.community": "Community",
      "footer.roadmap": "Public roadmap", "footer.edu": "Education quickstart", "footer.arch": "Architecture",
      "footer.contrib": "Contributing", "footer.license": "License (Apache-2.0)",
      "footer.made": "Woven with patience by Grati",
      "copy": "Copy", "copied": "Copied!"
    },
    es: { "nav.how": "Cómo funciona", "nav.quickstart": "Quickstart", "nav.skill": "Skill de agente", "nav.faq": "FAQ",
      "nav.cta": "Empezar",
      "hero.badge": "Apache-2.0 · código abierto · self-hosted",
      "hero.h1": "Conecta tu conocimiento.<br>Gobierna tu IA.",
      "nav.uc": "Casos de uso",
      "nav.cap": "Capacidades",
      "uc.title": "Dónde usan GratiaMesh los equipos",
      "uc.lead": "Casos reales, en infraestructura que controlas.",
      "uc1.title": "Asistente de conocimiento interno y SOP",
      "uc1.body": "Ingeniería, Legal, RR. HH. y Soporte obtienen respuestas basadas en repos Git, Drive/SharePoint, PDFs y runbooks — con citas obligatorias y sin que ningún documento salga de tu infraestructura.",
      "uc2.title": "Copiloto de analítica y KPIs gobernados",
      "uc2.body": "Finanzas, Operaciones y Datos preguntan por ingresos, SLAs o métricas operativas respaldadas por definiciones y glosarios Gold certificados — sin cifras contradictorias ni fórmulas inventadas.",
      "uc3.title": "Gateway de IA soberano para entornos regulados",
      "uc3.body": "Sector público, sanidad y servicios financieros ejecutan agentes multi‑proveedor en su propia VPC u on‑prem, con presupuestos por equipo, políticas de acceso y auditoría completa en tu PostgreSQL.",
      "uc4.title": "Automatización IT y DevOps en sandbox",
      "uc4.body": "Equipos de Plataforma, IT y Seguridad conectan APIs internas y herramientas MCP en sandboxes aislados, para que los agentes clasifiquen tickets o hagan comprobaciones rutinarias dentro de permisos explícitos.",
      "uc5.title": "Evaluación de IA antes de producción",
      "uc5.body": "Equipos de Producto y ML prueban cambios de prompt, modelo y conocimiento con sus propios golden datasets — usando la misma definición de agente en evaluación y en producción.",
      "uc6.title": "Asistentes self-hosted para educación y ONGs",
      "uc6.body": "Colegios, universidades y ONGs despliegan tutores basados en el temario o asistentes de registros públicos en hardware modesto, sin dependencia de SaaS por usuario.",
      "cap.title": "Capacidades",
      "cap.lead": "Respuestas fundamentadas, cifras certificadas, agentes protegidos y gasto bajo control — en infraestructura tuya.",
      "cap1.title": "RAG híbrido y sincronización multi‑fuente",
      "cap1.body": "PDFs, documentos Office, repos Git, crawl web, RSS, S3 y SharePoint. Extracción con Apache Tika, reindexado incremental y búsqueda híbrida pgvector + texto completo con citas en línea.",
      "cap2.title": "Capa semántica certificada y data products multi-KB",
      "cap2.body": "CRUD de glosario gobernado y data products de métricas con fórmula, grano, anclas y dueño, impuestos por CertifyGate. Crea data products personalizados schema-first y deja que varias bases de conocimiento rellenen el mismo producto de forma determinista, con vista previa dry-run antes de materializar.",
      "cap3.title": "Agentes, AI Memory y analítica con DuckDB",
      "cap3.body": "Workspaces multi‑agente, AI Memory persistente entre sesiones, analítica local de CSV/Parquet con DuckDB, chat en streaming (SSE), API compatible con OpenAI y <code>gratiamesh-cli</code>.",
      "cap4.title": "Herramientas MCP en sandbox y jobs asíncronos",
      "cap4.body": "Conecta APIs internas y herramientas MCP en sandboxes de ejecución aislados (<code>mcp-runner-py</code>) con permisos acotados, cola de jobs en segundo plano, DLQ y webhooks.",
      "footer.changelog": "Changelog",
      "hero.gh": "Ver en GitHub ↗",
      "cap5.title": "Suites de evaluación y asistente de plataforma",
      "cap5.body": "Compara prompts, modelos y recuperación con tus propios golden datasets antes de publicar — con la misma definición de agente en evaluación y en producción. El <code>gratia-assistant</code> integrado opera la plataforma con 195 herramientas de administración.",
      "cap6.title": "Routing LLM multi‑proveedor y FinOps",
      "cap6.body": "Usa modelos locales (Ollama, vLLM) o proveedores cloud directamente — o vía Bifrost opcional — con presupuestos por equipo, rate limits, fallback y seguimiento de tokens/coste.",
      "pr5.title": "Seguridad reforzada y RBAC V2 a nivel de datos",
      "pr5.body": "Contraseñas Argon2id, cookies HTTP-only <code>SameSite=Strict</code>, rotación de API keys, autenticación fail-closed y bloqueo en producción de credenciales por defecto. El RBAC V2 a nivel de datos añade seguridad por fila, enmascarado de PII por columna (<code>mask</code>, <code>redact</code>, <code>block</code>) con anti-inferencia y control de acceso por documento en knowledge.",
      "pr6.title": "Auditoría completa y evaluación previa",
      "pr6.body": "Logs exportables de uso, login y mutaciones del grafo, junto con evaluación basada en datasets antes de que un agente salga a producción.",
      "faq6.q": "¿Qué modelos LLM se soportan? ¿Puedo usar modelos locales?",
      "faq6.a": "OpenAI, Anthropic, Azure, Gemini, OpenRouter, Ollama y vLLM — directamente o mediante Bifrost opcional. Combina modelos locales y cloud por agente.",
      "faq7.q": "¿Cómo evita GratiaMesh que los agentes inventen métricas o alucinen?",
      "faq7.a": "RAG híbrido con citas obligatorias, el catálogo semántico Gold con fórmulas, grano y anclas certificados, y evaluación con golden datasets antes de producción.",
      "faq8.q": "¿Qué fuentes de datos y herramientas puedo conectar?",
      "faq8.a": "PDFs y Office vía Tika, repos Git, crawl web, RSS, S3/SeaweedFS, SharePoint/M365, consultas DuckDB sobre CSV/Parquet y herramientas MCP internas o externas en sandboxes aislados.",
      "faq9.q": "¿Cómo se integra con apps y flujos de desarrollo existentes?",
      "faq9.a": "API compatible con OpenAI (<code>/v1/responses</code> y <code>/v1/chat/completions</code>), <code>gratiamesh-cli</code>, webhooks y la skill <code>gratia-operate</code> para Cursor, Claude Code y Codex.",
      "faq10.q": "¿En qué se diferencia de un wrapper de ChatGPT o de un framework de agentes?",
      "faq10.a": "Los wrappers de chat no traen gobernanza, conectores ni evals; los frameworks te obligan a construir auth, presupuestos, almacenamiento, auditoría y UI desde cero. GratiaMesh incluye todo el runtime gobernado en un binario Go + PostgreSQL.",
      "hero.sub": "GratiaMesh convierte los documentos, datos y herramientas internas de tu equipo en agentes de IA que ejecutas en tu propia infraestructura. Los agentes buscan en el conocimiento de la empresa, responden preguntas de datos con métricas certificadas, recuerdan el contexto entre sesiones y ejecutan herramientas de forma segura — sobre un único binario Go, PostgreSQL, una API compatible con OpenAI y límites estrictos de acceso, coste y auditoría.",
      "hero.cta1": "Empezar",
      "chip.license": "Licencia Apache-2.0", "chip.pg": "PostgreSQL 18", "chip.api": "API compatible con OpenAI",
      "chip.local": "Modelos locales soportados", "chip.self": "Self-host · sin nube",
      "how.title": "Cómo funciona",
      "how.lead": "De tus fuentes a una respuesta con cita — la tecnología queda en segundo plano, el control contigo.",
      "step1.title": "Conecta tus fuentes",
      "step1.body": "Sube PDFs, sincroniza Git, rastrea webs, lee RSS o conecta SharePoint. Tika extrae, el chunker prepara.",
      "step2.title": "Teje el contexto",
      "step2.body": "Embeddings e índice híbrido se construyen en tu PostgreSQL. Reindexa un documento sin tocar el resto.",
      "step3.title": "Entrega respuestas con citas",
      "step3.body": "Chat en streaming (SSE), API compatible con OpenAI, agentes evaluables y una consola de administración adaptada a móvil. La malla está lista.",
      "qs.title": "Empieza",
      "qs.body": "Sin clonar el repo ni compilar: descarga <code>docker-compose.yml</code>, genera un <code>.env</code> con tus secretos y ejecuta <code>docker compose --profile memory up -d</code>. Usa proveedores LLM directamente o añade el gateway Bifrost opcional.",
      "skill.title": "Deja que tu agente de código opere GratiaMesh",
      "skill.body": "Deja que Cursor, Claude Code o Codex operen tu instancia de GratiaMesh por ti. Cada instancia en marcha sirve un único fichero <code>SKILL.md</code> con las instrucciones exactas de CLI y REST para su versión — descárgalo una vez en la carpeta de skills de tu agente.",
      "skill.link": "Abrir SKILL.md",
      "skill.index": "Ficheros de la skill",
      "principles.lead": "La gobernanza no es una página de ajustes. Es la diferencia entre una IA que puedes defender y una que no.",
      "principles.title": "Gobernanza desde el diseño",
      "pr1.title": "Soberanía, cero lock-in", "pr1.body": "Tus servidores, tu PostgreSQL 18 + pgvector, tu almacenamiento de objetos (SeaweedFS/S3) y tus modelos, locales o en la nube.",
      "pr2.title": "Presupuestos, cuotas y kill-switch", "pr2.body": "Límites diarios y mensuales de gasto/tokens por usuario, equipo o agente, rate limiting y apagado inmediato.",
      "pr3.title": "Aprobaciones y aislamiento en sandbox", "pr3.body": "Aprobaciones humanas para acciones sensibles y sandboxes MCP aislados para que la ejecución de herramientas nunca toque el host.",
      "pr4.title": "Puertas de métricas certificadas (CertifyGate)", "pr4.body": "Los productos de métricas en producción exigen fórmula, grano, anclas y enlace al glosario antes de certificarse, evitando la deriva silenciosa de KPIs.",
      "faq.title": "Preguntas frecuentes",
      "faq.lead": "Respuestas a las objeciones que escuchamos antes de que alguien despliegue.",
      "faq1.q": "¿Cuánto cuesta?",
      "faq1.a": "El software es Apache-2.0, gratuito y completo. Puedes desplegarlo tú; existen servicios profesionales opcionales (instalación, soporte, formación).",
      "faq2.q": "¿Necesito la nube?",
      "faq2.a": "No. Todo corre en tu infraestructura; los modelos pueden ser locales (Ollama, vLLM) o el proveedor cloud que elijas, directo o vía Bifrost opcional.",
      "faq3.q": "¿Qué hardware necesito?",
      "faq3.a": "Para la plataforma, Docker y ~4 GB de RAM. Los modelos locales requieren su propio hardware.",
      "faq4.q": "¿Por qué Go y PostgreSQL?",
      "faq4.a": "Un binario de ~25 MB, UI embebida, sin Redis ni colas externas: menos piezas que operar, más fácil de auditar.",
      "faq5.q": "¿Está listo para producción?",
      "faq5.a": "Gateway, RAG, agentes, catálogo Gold, AI Memory y evaluación funcionan hoy (v0.31.0). Consulta el <a href=\"https://github.com/Guestbyte/gratiamesh/blob/main/CHANGELOG.md\" target=\"_blank\" rel=\"noopener\">changelog</a> y el <a href=\"https://github.com/Guestbyte/gratiamesh/blob/main/PUBLIC_ROADMAP.md\" target=\"_blank\" rel=\"noopener\">roadmap público</a> para lo próximo.",
      "cta.h2": "El conocimiento es un don. Teje el tuyo.",
      "cta.body": "Clona, despliega y comparte. GratiaMesh es de quien lo hace funcionar.",
      "cta.btn1": "Empieza con el quickstart", "cta.btn2": "Contribuye en GitHub ↗",
      "footer.tag": "El tejedor humilde del conocimiento conectado.",
      "footer.product": "Producto", "footer.resources": "Recursos", "footer.community": "Comunidad",
      "footer.roadmap": "Roadmap público", "footer.edu": "Quickstart educativo", "footer.arch": "Arquitectura",
      "footer.contrib": "Contribuir", "footer.license": "Licencia (Apache-2.0)",
      "footer.made": "Tejido con paciencia por Grati",
      "copy": "Copiar", "copied": "¡Copiado!"
    }
  };

  /* ---------- i18n ---------- */
  function applyLang(lang) {
    document.documentElement.lang = lang;
    document.querySelectorAll("[data-i18n]").forEach(function (el) {
      var key = el.getAttribute("data-i18n");
      var val = STRINGS[lang] && STRINGS[lang][key];
      if (val != null) el.innerHTML = val;
    });
    var btn = document.getElementById("lang-toggle");
    if (btn) btn.textContent = lang === "en" ? "ES" : "EN";
  }

  function initialLang() {
    var q = new URLSearchParams(location.search).get("lang");
    if (q === "en" || q === "es") return q;
    var saved = localStorage.getItem("gm-landing-lang");
    if (saved === "en" || saved === "es") return saved;
    // Default English for OSS / public site (do not follow browser language).
    return "en";
  }

  var lang = initialLang();
  applyLang(lang);
  applySkillLinks();

  var langBtn = document.getElementById("lang-toggle");
  if (langBtn) langBtn.addEventListener("click", function () {
    lang = lang === "en" ? "es" : "en";
    localStorage.setItem("gm-landing-lang", lang);
    var url = new URL(location.href);
    url.searchParams.set("lang", lang);
    history.replaceState(null, "", url);
    applyLang(lang);
  });

  /* ---------- Theme ---------- */
  var themeBtn = document.getElementById("theme-toggle");
  if (themeBtn) themeBtn.addEventListener("click", function () {
    var cur = document.documentElement.getAttribute("data-theme") === "dark" ? "dark" : "light";
    var next = cur === "dark" ? "light" : "dark";
    if (next === "light") {
      document.documentElement.removeAttribute("data-theme");
    } else {
      document.documentElement.setAttribute("data-theme", "dark");
    }
    localStorage.setItem("gm-landing-theme", next);
  });

  /* ---------- Copy button ---------- */
  document.querySelectorAll(".copy-btn").forEach(function (copyBtn) { copyBtn.addEventListener("click", function () {
    var text = copyBtn.getAttribute("data-copy") || "";
    function done() {
      copyBtn.classList.add("copied");
      copyBtn.textContent = STRINGS[lang].copied;
      copyBtn.setAttribute("aria-live", "polite");
      setTimeout(function () {
        copyBtn.classList.remove("copied");
        copyBtn.textContent = STRINGS[lang].copy;
      }, 1600);
    }
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(done, done);
    } else { done(); }
  }); });

  /* ---------- Lightbox ---------- */
  var lb = document.getElementById("img-lightbox");
  if (lb) {
    var lbImg = lb.querySelector("img");
    var closeLb = function () { lb.hidden = true; lbImg.removeAttribute("src"); };
    document.querySelectorAll("#use-cases img[data-full]").forEach(function (img) {
      img.addEventListener("click", function () {
        lbImg.src = img.getAttribute("data-full");
        lbImg.alt = img.alt;
        lb.hidden = false;
      });
    });
    lb.addEventListener("click", function (e) { if (e.target !== lbImg) closeLb(); });
    document.addEventListener("keydown", function (e) { if (e.key === "Escape" && !lb.hidden) closeLb(); });
  }

  /* ---------- Scroll reveals ---------- */
  var reveals = document.querySelectorAll(".reveal");
  if ("IntersectionObserver" in window) {
    var io = new IntersectionObserver(function (entries) {
      entries.forEach(function (e) {
        if (e.isIntersecting) { e.target.classList.add("is-visible"); io.unobserve(e.target); }
      });
    }, { threshold: 0.12 });
    reveals.forEach(function (el) { io.observe(el); });
  } else {
    reveals.forEach(function (el) { el.classList.add("is-visible"); });
  }
})();