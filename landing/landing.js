/* GratiaMesh landing — vanilla JS
   i18n (EN default, ES toggle) · theme toggle · copy button · scroll reveals */
(function () {
  "use strict";

  function demoLoginUrl() {
    if (location.hostname === "guestbyte.github.io") {
      return "https://gratiamesh.com/admin/login";
    }
    return "/admin/login";
  }

  function applyDemoLinks() {
    document.querySelectorAll("[data-demo-href]").forEach(function (a) {
      a.setAttribute("href", demoLoginUrl());
    });
  }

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
      "nav.demo": "Live demo",
      "hero.cta_demo": "Try the live demo",
      "hero.badge": "Apache-2.0 · open source · self-hosted",
      "hero.h1": "Connect your knowledge.<br>Govern your AI.",
      "nav.uc": "Use cases",
      "nav.cap": "Capabilities",
      "hero.surfaces": "Use it from the Console <code>/admin</code> · end-user app <code>/app</code> · <code>gratiamesh-cli</code> · API <code>/v1/responses</code>",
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
      "cap1.title": "Cited knowledge &amp; hybrid RAG",
      "cap1.body": "Ingest Git, Drive/SharePoint, PDFs and the web. Vector (pgvector) + text search fused with RRF; every answer cites its source fragment.",
      "cap2.title": "Certified Gold semantic catalog",
      "cap2.body": "Glossary terms and metric data products with formula, grain and anchors, so agents use governed definitions instead of inventing KPIs.",
      "cap3.title": "Agents with AI Memory &amp; MCP sandboxes",
      "cap3.body": "Persistent cross-session AI Memory, tool allowlists and MCP tools executed in isolated sandboxes.",
      "cap4.title": "Multi-provider routing &amp; cost control",
      "cap4.body": "OpenAI, Anthropic, Gemini, OpenRouter or local Ollama — directly or through an optional Bifrost gateway. Per-team budgets, cost attribution and full audit logs.",
      "footer.changelog": "Changelog",
      "hero.sub": "GratiaMesh turns your team’s documents, data, and internal tools into AI agents you run on your own infrastructure. Agents search company knowledge, answer data questions with certified metrics, remember context across sessions, and run tools safely — backed by a single Go binary, PostgreSQL, an OpenAI-compatible API, and strict limits on access, cost, and auditability.",
      "hero.cta1": "Get started in 30 minutes",
      "chip.license": "Apache-2.0 license", "chip.pg": "PostgreSQL 18", "chip.api": "OpenAI-compatible API",
      "chip.local": "Local models supported", "chip.self": "Self-host · no cloud",
      "how.title": "How it works",
      "how.lead": "From your sources to a cited answer — the technology stays in the background, the control stays with you.",
      "step1.title": "Connect your sources",
      "step1.body": "Upload PDFs, sync Git, crawl the web, read RSS or connect SharePoint. Tika extracts, the chunker prepares.",
      "step2.title": "Weave the context",
      "step2.body": "Embeddings and a hybrid index build in your PostgreSQL. Reindex one document without touching the rest.",
      "step3.title": "Deliver answers with citations",
      "step3.body": "Streaming chat (SSE), OpenAI-compatible API and evaluable agents. The mesh is ready.",
      "qs.title": "Get started",
      "qs.body": "One command brings up the whole stack — api, worker, PostgreSQL with vectors and a TLS edge (the Bifrost LLM gateway is optional). Then log in and connect your first knowledge source.",
      "qs.note": "~30 min to your first RAG chat after the stack is up · Docker Compose + ~4 GB RAM · first build 2–4 min",
      "skill.title": "Operate with an agent",
      "skill.body": "Install the <code>gratia-operate</code> skill so Cursor, Claude Code, or another external agent can connect to your instance. It uses the <code>gratiamesh</code> CLI when present, otherwise REST. Fetch the skill from the instance you operate — it matches that version.",
      "skill.link": "Open SKILL.md",
      "skill.index": "Skill files",
      "principles.lead": "Governance isn't a settings page. It's the difference between an AI you can defend and one you can't.",
      "principles.title": "Governance by design",
      "pr1.title": "Sovereignty, zero lock-in", "pr1.body": "Your servers, your PostgreSQL, your choice of models — local or cloud.",
      "pr2.title": "Budgets &amp; quotas", "pr2.body": "Daily budgets and quotas per user, team or agent, with a kill-switch.",
      "pr3.title": "Approvals &amp; sandbox isolation", "pr3.body": "The LLM suggests, people decide: approvals for sensitive actions and tools isolated in sandboxes.",
      "pr4.title": "Full audit &amp; pre-prod eval", "pr4.body": "Exportable usage and access events, plus evaluation on your datasets before go-live.",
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
      "faq5.a": "Gateway, RAG, agents, the Gold catalog, AI Memory and evaluation work today (v0.21.0). See the <a href=\"https://github.com/Guestbyte/gratiamesh/blob/main/CHANGELOG.md\" target=\"_blank\" rel=\"noopener\">changelog</a> and the <a href=\"https://github.com/Guestbyte/gratiamesh/blob/main/PUBLIC_ROADMAP.md\" target=\"_blank\" rel=\"noopener\">public roadmap</a> for what's next.",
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
      "nav.cta": "Empieza",
      "nav.demo": "Demo en vivo",
      "hero.cta_demo": "Probar la demo en vivo",
      "hero.badge": "Apache-2.0 · código abierto · self-hosted",
      "hero.h1": "Conecta tu conocimiento.<br>Gobierna tu IA.",
      "nav.uc": "Casos de uso",
      "nav.cap": "Capacidades",
      "hero.surfaces": "Úsalo desde la Consola <code>/admin</code> · app de usuario <code>/app</code> · <code>gratiamesh-cli</code> · API <code>/v1/responses</code>",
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
      "cap1.title": "Conocimiento citado y RAG híbrido",
      "cap1.body": "Ingiere Git, Drive/SharePoint, PDFs y la web. Búsqueda vectorial (pgvector) + textual fusionada con RRF; cada respuesta cita su fragmento de origen.",
      "cap2.title": "Catálogo semántico Gold certificado",
      "cap2.body": "Términos de glosario y data products de métricas con fórmula, grano y anclas, para que los agentes usen definiciones gobernadas en lugar de inventar KPIs.",
      "cap3.title": "Agentes con AI Memory y sandboxes MCP",
      "cap3.body": "AI Memory persistente entre sesiones, allowlists de herramientas y herramientas MCP ejecutadas en sandboxes aislados.",
      "cap4.title": "Routing multi‑proveedor y control de coste",
      "cap4.body": "OpenAI, Anthropic, Gemini, OpenRouter u Ollama local — directo o mediante un gateway Bifrost opcional. Presupuestos por equipo, atribución de coste y auditoría completa.",
      "footer.changelog": "Changelog",
      "hero.sub": "GratiaMesh convierte los documentos, datos y herramientas internas de tu equipo en agentes de IA que ejecutas en tu propia infraestructura. Los agentes buscan en el conocimiento de la empresa, responden preguntas de datos con métricas certificadas, recuerdan el contexto entre sesiones y ejecutan herramientas de forma segura — sobre un único binario Go, PostgreSQL, una API compatible con OpenAI y límites estrictos de acceso, coste y auditoría.",
      "hero.cta1": "Empieza en 30 minutos",
      "chip.license": "Licencia Apache-2.0", "chip.pg": "PostgreSQL 18", "chip.api": "API compatible con OpenAI",
      "chip.local": "Modelos locales soportados", "chip.self": "Self-host · sin nube",
      "how.title": "Cómo funciona",
      "how.lead": "De tus fuentes a una respuesta con cita — la tecnología queda en segundo plano, el control contigo.",
      "step1.title": "Conecta tus fuentes",
      "step1.body": "Sube PDFs, sincroniza Git, rastrea webs, lee RSS o conecta SharePoint. Tika extrae, el chunker prepara.",
      "step2.title": "Teje el contexto",
      "step2.body": "Embeddings e índice híbrido se construyen en tu PostgreSQL. Reindexa un documento sin tocar el resto.",
      "step3.title": "Entrega respuestas con citas",
      "step3.body": "Chat en streaming (SSE), API compatible con OpenAI y agentes evaluables. La malla está lista.",
      "qs.title": "Empieza",
      "qs.body": "Un comando levanta todo el stack — api, worker, PostgreSQL con vectores y un borde TLS (el gateway LLM Bifrost es opcional). Luego inicia sesión y conecta tu primera fuente de conocimiento.",
      "qs.note": "~30 min hasta tu primer chat con RAG tras levantar el stack · Docker Compose + ~4 GB RAM · primer build 2–4 min",
      "skill.title": "Opera con un agente",
      "skill.body": "Instala la skill <code>gratia-operate</code> para que Cursor, Claude Code u otro agente externo se conecte a tu instancia. Usa el CLI <code>gratiamesh</code> si está en el PATH; si no, REST. Descarga la skill de la instancia que operas: coincide con esa versión.",
      "skill.link": "Abrir SKILL.md",
      "skill.index": "Ficheros de la skill",
      "principles.lead": "La gobernanza no es una página de ajustes. Es la diferencia entre una IA que puedes defender y una que no.",
      "principles.title": "Gobernanza desde el diseño",
      "pr1.title": "Soberanía, cero lock-in", "pr1.body": "Tus servidores, tu PostgreSQL, tus modelos — locales o en la nube.",
      "pr2.title": "Presupuestos y cuotas", "pr2.body": "Presupuestos y cuotas diarias por usuario, equipo o agente, con kill-switch.",
      "pr3.title": "Aprobaciones y aislamiento en sandbox", "pr3.body": "El LLM sugiere, las personas deciden: aprobaciones para acciones sensibles y herramientas aisladas en sandboxes.",
      "pr4.title": "Auditoría completa y evaluación previa", "pr4.body": "Eventos de uso y acceso exportables, y evaluación con tus datasets antes de producción.",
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
      "faq5.a": "Gateway, RAG, agentes, catálogo Gold, AI Memory y evaluación funcionan hoy (v0.21.0). Consulta el <a href=\"https://github.com/Guestbyte/gratiamesh/blob/main/CHANGELOG.md\" target=\"_blank\" rel=\"noopener\">changelog</a> y el <a href=\"https://github.com/Guestbyte/gratiamesh/blob/main/PUBLIC_ROADMAP.md\" target=\"_blank\" rel=\"noopener\">roadmap público</a> para lo próximo.",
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
  applyDemoLinks();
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
  var copyBtn = document.querySelector(".copy-btn");
  if (copyBtn) copyBtn.addEventListener("click", function () {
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
  });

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