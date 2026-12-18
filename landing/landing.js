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
    en: {
      "nav.why": "Why", "nav.how": "How it works", "nav.quickstart": "Quickstart", "nav.skill": "Agent skill", "nav.faq": "FAQ",
      "nav.cta": "Get started",
      "nav.demo": "Live demo",
      "hero.cta_demo": "Try the live demo",
      "hero.badge": "Apache-2.0 · open source · self-hosted",
      "hero.h1": "Connect your knowledge.<br>Govern your AI.",
      "hero.sub": "GratiaMesh is the open-source platform that connects your documents with LLMs: hybrid RAG with citations, agents with guardrails, and cost control — on your own infrastructure, on a single PostgreSQL.",
      "hero.cta1": "Get started in 30 minutes",
      "chip.license": "Apache-2.0 license", "chip.pg": "PostgreSQL 18", "chip.api": "OpenAI-compatible API",
      "chip.local": "Local models supported", "chip.self": "Self-host · no cloud",
      "why.title": "Why GratiaMesh",
      "why.lead": "You don't adopt a platform to use a gateway. You adopt it to get grounded answers, controlled spend and guarded agents — on infrastructure that is yours.",
      "pillar1.title": "LLM gateway, no lock-in",
      "pillar1.body": "Route to OpenAI, Anthropic, Gemini, OpenRouter or local Ollama behind one OpenAI-compatible API. Switch providers without touching your code.",
      "pillar2.title": "Hybrid RAG with citations",
      "pillar2.body": "Vector (pgvector) + textual (pg_trgm) search fused with RRF. Every answer can cite the exact fragment it came from.",
      "pillar3.title": "Agents with guardrails",
      "pillar3.body": "Per-user and per-classroom quotas, tool allowlists, PostgreSQL memory, and ready-to-import education presets.",
      "pillar4.title": "Sovereignty & FinOps",
      "pillar4.body": "Data, vectors and queue in a single PostgreSQL 18 that is yours. Metrics, per-agent cost attribution and kill-switch included.",
      "how.title": "How it works",
      "how.lead": "From your sources to a cited answer — the technology stays in the background, the control stays with you.",
      "step1.title": "Connect your sources",
      "step1.body": "Upload PDFs, sync Git, crawl the web, read RSS or connect SharePoint. Tika extracts, the chunker prepares.",
      "step2.title": "Weave the context",
      "step2.body": "Embeddings and a hybrid index build in your PostgreSQL. Reindex one document without touching the rest.",
      "step3.title": "Deliver answers with citations",
      "step3.body": "Streaming chat (SSE), OpenAI-compatible API and evaluable agents. The mesh is ready.",
      "qs.title": "Get started",
      "qs.body": "One command brings up the whole stack — api, worker, PostgreSQL with vectors, the Bifrost LLM gateway and a TLS edge. Then log in and connect your first knowledge source.",
      "qs.note": "~30 min to your first RAG chat after the stack is up · Docker Compose + ~4 GB RAM · first build 2–4 min",
      "skill.title": "Operate with an agent",
      "skill.body": "Install the <code>gratia-operate</code> skill so Cursor, Claude Code, or another external agent can connect to your instance. It uses the <code>gratiamesh</code> CLI when present, otherwise REST. Fetch the skill from the instance you operate — it matches that version.",
      "skill.link": "Open SKILL.md",
      "skill.index": "Skill files",
      "who.title": "Who it's for",
      "who.lead": "Three kinds of teams use GratiaMesh. Each one keeps the control where it belongs.",
      "who1.title": "Education",
      "who1.body": "Tutors with mandatory citations, exam mode and per-student quotas. Ready presets: tutor-with-citations, exam-mode, literacy-pack-es.",
      "who2.title": "NGOs & third sector",
      "who2.body": "Reports with source traceability and data that never leaves your server. Preset ngo-transparency-pack.",
      "who3.title": "Teams & SMBs",
      "who3.body": "Your internal knowledge searchable by chat, without sending documents to any third-party cloud.",
      "principles.title": "Governance by design",
      "principles.lead": "Governance isn't a settings page. It's the difference between an AI you can defend and one you can't.",
      "pr1.title": "Data sovereignty", "pr1.body": "Everything runs where you decide: your servers, your data, your rules.",
      "pr2.title": "AI ≠ human judgment", "pr2.body": "The LLM suggests; people decide. Limits documented, HITL by design.",
      "pr3.title": "Configurable guardrails", "pr3.body": "Quotas, allowlists and blocklists per role, classroom or group.",
      "pr4.title": "No provider lock-in", "pr4.body": "Multi-provider gateway with local models. Your stack, your terms.",
      "pr5.title": "Exportable audit", "pr5.body": "Usage and access events you can export and defend to your board.",
      "pr6.title": "Pedagogical quotas", "pr6.body": "Daily budgets per student or classroom — a budget, not a firewall.",
      "faq.title": "Frequently asked questions",
      "faq.lead": "Answers to the objections we hear before someone deploys.",
      "faq1.q": "How much does it cost?",
      "faq1.a": "The software is Apache-2.0, free and complete. You can deploy it yourself; optional professional services (installation, support, training) exist.",
      "faq2.q": "Do I need the cloud?",
      "faq2.a": "No. Everything runs on your infrastructure; models can be local (Ollama, vLLM) or the cloud you choose.",
      "faq3.q": "What hardware do I need?",
      "faq3.a": "For the platform, Docker and ~4 GB RAM. Local models require their own hardware.",
      "faq4.q": "Why Go and PostgreSQL?",
      "faq4.a": "A ~25 MB binary, embedded UI, no Redis or external queues: fewer pieces to operate, easier to audit.",
      "faq5.q": "Is it production-ready?",
      "faq5.a": "The platform matures L1→L2: gateway, RAG, agents and evaluation work today (see STATUS.md); the public roadmap shows what's next.",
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
    es: {
      "nav.why": "Por qué", "nav.how": "Cómo funciona", "nav.quickstart": "Quickstart", "nav.skill": "Skill de agente", "nav.faq": "FAQ",
      "nav.cta": "Empieza",
      "nav.demo": "Demo en vivo",
      "hero.cta_demo": "Probar la demo en vivo",
      "hero.badge": "Apache-2.0 · código abierto · self-hosted",
      "hero.h1": "Conecta tu conocimiento.<br>Gobierna tu IA.",
      "hero.sub": "GratiaMesh es la plataforma open source que conecta tus documentos con LLMs: RAG híbrido con citas, agentes con guardrails y control de costes — en tu propia infraestructura, con un solo PostgreSQL.",
      "hero.cta1": "Empieza en 30 minutos",
      "chip.license": "Licencia Apache-2.0", "chip.pg": "PostgreSQL 18", "chip.api": "API compatible con OpenAI",
      "chip.local": "Modelos locales soportados", "chip.self": "Self-host · sin nube",
      "why.title": "Por qué GratiaMesh",
      "why.lead": "No adoptas una plataforma por usar un gateway. La adoptas para tener respuestas fundamentadas, gasto controlado y agentes con guardrails — en tu propia infraestructura.",
      "pillar1.title": "Gateway LLM, sin lock-in",
      "pillar1.body": "Enruta a OpenAI, Anthropic, Gemini, OpenRouter u Ollama local detrás de una API compatible con OpenAI. Cambia de proveedor sin tocar tu código.",
      "pillar2.title": "RAG híbrido, con citas",
      "pillar2.body": "Búsqueda vectorial (pgvector) + textual (pg_trgm) fusionadas con RRF. Cada respuesta puede citar el fragmento exacto del que salió.",
      "pillar3.title": "Agentes con guardrails",
      "pillar3.body": "Cuotas por usuario o aula, allowlists de herramientas, memoria en PostgreSQL y presets educativos listos para importar.",
      "pillar4.title": "Soberanía y FinOps",
      "pillar4.body": "Datos, vectores y cola en un único PostgreSQL 18 tuyo. Métricas, atribución de coste por agente y kill-switch incluidos.",
      "how.title": "Cómo funciona",
      "how.lead": "De tus fuentes a una respuesta con cita — la tecnología queda en segundo plano, el control contigo.",
      "step1.title": "Conecta tus fuentes",
      "step1.body": "Sube PDFs, sincroniza Git, rastrea webs, lee RSS o conecta SharePoint. Tika extrae, el chunker prepara.",
      "step2.title": "Teje el contexto",
      "step2.body": "Embeddings e índice híbrido se construyen en tu PostgreSQL. Reindexa un documento sin tocar el resto.",
      "step3.title": "Entrega respuestas con citas",
      "step3.body": "Chat en streaming (SSE), API compatible con OpenAI y agentes evaluables. La malla está lista.",
      "qs.title": "Empieza",
      "qs.body": "Un comando levanta todo el stack — api, worker, PostgreSQL con vectores, el gateway LLM Bifrost y un borde TLS. Luego inicia sesión y conecta tu primera fuente de conocimiento.",
      "qs.note": "~30 min hasta tu primer chat con RAG tras levantar el stack · Docker Compose + ~4 GB RAM · primer build 2–4 min",
      "skill.title": "Opera con un agente",
      "skill.body": "Instala la skill <code>gratia-operate</code> para que Cursor, Claude Code u otro agente externo se conecte a tu instancia. Usa el CLI <code>gratiamesh</code> si está en el PATH; si no, REST. Descarga la skill de la instancia que operas: coincide con esa versión.",
      "skill.link": "Abrir SKILL.md",
      "skill.index": "Ficheros de la skill",
      "who.title": "Para quién es",
      "who.lead": "Tres tipos de equipos usan GratiaMesh. Cada uno mantiene el control donde debe estar.",
      "who1.title": "Educación",
      "who1.body": "Tutores con citas obligatorias, modo examen y cuotas por alumno. Presets listos: tutor-with-citations, exam-mode, literacy-pack-es.",
      "who2.title": "ONG y tercer sector",
      "who2.body": "Informes con trazabilidad de fuentes y datos que nunca salen de tu servidor. Preset ngo-transparency-pack.",
      "who3.title": "Equipos y PYME",
      "who3.body": "Tu conocimiento interno buscable por chat, sin enviar documentos a ninguna nube ajena.",
      "principles.title": "Gobernanza por diseño",
      "principles.lead": "La gobernanza no es una página de ajustes. Es la diferencia entre una IA que puedes defender y una que no.",
      "pr1.title": "Soberanía de datos", "pr1.body": "Todo corre donde decidas: tus servidores, tus datos, tus reglas.",
      "pr2.title": "IA ≠ juicio humano", "pr2.body": "El LLM sugiere; las personas deciden. Límites documentados, HITL por diseño.",
      "pr3.title": "Guardrails configurables", "pr3.body": "Cuotas, allowlists y blocklists por rol, aula o grupo.",
      "pr4.title": "Sin lock-in de proveedor", "pr4.body": "Gateway multi-proveedor con modelos locales. Tu stack, tus términos.",
      "pr5.title": "Auditoría exportable", "pr5.body": "Eventos de uso y acceso que puedes exportar y defender ante tu organización.",
      "pr6.title": "Cuotas pedagógicas", "pr6.body": "Presupuestos diarios por alumno o aula — un presupuesto, no un cortafuegos.",
      "faq.title": "Preguntas frecuentes",
      "faq.lead": "Respuestas a las objeciones que escuchamos antes de que alguien despliegue.",
      "faq1.q": "¿Cuánto cuesta?",
      "faq1.a": "El software es Apache-2.0, gratuito y completo. Puedes desplegarlo tú; existen servicios profesionales opcionales (instalación, soporte, formación).",
      "faq2.q": "¿Necesito la nube?",
      "faq2.a": "No. Todo corre en tu infraestructura; los modelos pueden ser locales (Ollama, vLLM) o de la nube que elijas.",
      "faq3.q": "¿Qué hardware necesito?",
      "faq3.a": "Para la plataforma, Docker y ~4 GB de RAM. Los modelos locales requieren su propio hardware.",
      "faq4.q": "¿Por qué Go y PostgreSQL?",
      "faq4.a": "Un binario de ~25 MB, UI embebida, sin Redis ni colas externas: menos piezas que operar, más fácil de auditar.",
      "faq5.q": "¿Está listo para producción?",
      "faq5.a": "La plataforma madura L1→L2: gateway, RAG, agentes y evaluación funcionan hoy (ver STATUS.md); el roadmap público muestra lo que viene.",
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