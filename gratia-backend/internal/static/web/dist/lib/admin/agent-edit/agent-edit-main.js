/* g2AgentEditMainPart — mixin for g2AgentEdit */
(function () {
  window.g2AgentEditMainPart = function () {
    return {
    /* ── Page state ─────────────────────────────────────────────────── */
    loading: true,
    notFound: false,
    saving: false,
    error: '',
    editing: false,
    editingId: '',
    editEvalWarning: null,
    agentEvalSuites: [],
    evalSuitesLoading: false,
    dataContractWarning: '',
    dirty: false,
    // Snapshot of the last saved form (JSON) for dirty comparison.
    savedFormSnapshot: '',
    agents: [],
    sponsorCandidates: [],
    previewUserId: '',
    previewAccess: null,
    previewAccessLoading: false,
    previewAccessError: '',
    llms: [],
    knowledge: [],
    sharedMemories: [],
    dataProducts: [],
    sqlDatasources: [],
    health: null,
    glossaryTerms: [],
    tools: [],
    toolGroups: [],
    toolPickerQuery: '',
    expandedToolGroups: {},

    /* ── Agent versioning state (entering-live snapshots) ───────────── */
    liveVersion: 0,
    hasPendingDraft: false,
    draftSavedAt: '',
    versions: [],
    versionsLoading: false,
    publishing: false,
    costEstimate: null,
    costEstimateLoading: false,
    costEstimateError: '',
    costEstimateSequence: 0,
    costEstimateTimer: null,

    /* ── Avatar state (same contract as the old modal field) ────────── */
    avatarUrl: '',
    avatarDirty: false,
    avatarFile: null,
    avatarObjectUrl: '',
    avatarError: '',
    editingAgentIndicator: '',

    form: { name: '', type: 'leaf', llmId: '', temperature: '', reasoningEffort: '', description: '', cost_center: '', systemPrompt: '', enabled: true, knowledgeIds: [], memoryBindings: [], dataProductIds: [], glossaryIds: [], toolIds: [], toolGroupIds: [], hasRunBudget: false, maxTokensPerRun: '', maxLlmCalls: '', maxToolRounds: '', doomLoopThreshold: '', spendCapMessage: '', hasContextPolicy: false, cpMaxToolResultChars: '', cpPruneToolRounds: '', cpSummarizeWhenGt: '', cpKeepRecent: '', cpMaxRagChars: '', cpSummarizeMode: 'extractive', cpToolRetrieval: 'off', cpToolTopK: '', cpToolCore: '', cpProgressMode: 'off', cpProgressStyle: 'chat_bubbles', cpProgressMinDelayMs: '800', cpProgressMaxUpdates: '4',
        sqlConnections: [], requireRag: false, requireLiteralQuotes: false, outputSchema: '', streamResponses: true, showExecutionSteps: true, hitlMutating: false, hitlTools: '', hitlTtlHours: '24', hitlApproverPolicy: 'sponsor', hitlApproverUserIds: '', hitlWebhookUrl: '', toolPolicyAllow: '', toolPolicyDeny: '', sandboxEnabled: false, sandboxTemplate: 'default', sandboxLifecycle: 'conversation', sandboxNetworkMode: 'none', sandboxApprovalMode: 'balanced', sandboxAttachments: true, sandboxMyDocuments: false, sandboxTimeoutSec: '120', sandboxIdleMin: '15', piiPolicy: 'allow', sponsorId: '', sponsorInferred: false, sponsorOrphaned: false, aclEmails: '', aclGroups: '', orchChildren: [], orchSteps: [], hasTokenQuota: false, tqLimit: '', tqPeriod: 'day', tqPeriodDays: '30', tqTimezone: 'UTC' },

    sandboxInternetAllowed: false,
    sandboxTemplates: [{ name: 'default', description: 'Estándar mínima (Bash, Python 3 + pip, Git)', allowed: true }],
    sandboxPrivateContextReasons() {
      const f = this.form || {};
      const out = [];
      if (Array.isArray(f.knowledgeIds) && f.knowledgeIds.length > 0) out.push('Knowledge/RAG');
      if (Array.isArray(f.dataProductIds) && f.dataProductIds.length > 0) out.push('Data Products');
      if (Array.isArray(f.glossaryIds) && f.glossaryIds.length > 0) out.push('Glosario');
      if (Array.isArray(f.sqlConnections) && f.sqlConnections.length > 0) out.push('conexiones SQL');
      if (Array.isArray(f.memoryBindings) && f.memoryBindings.length > 0) out.push('memorias compartidas');
      if ((Array.isArray(f.toolIds) && f.toolIds.length > 0) || (Array.isArray(f.toolGroupIds) && f.toolGroupIds.length > 0)) {
        const hasPrivTool = (f.toolIds || []).some((id) => {
          const t = (this.tools || []).find((x) => this.normUUID(x.id) === id);
          return !t || (t.tool_type !== 'web_search' && t.toolType !== 'web_search');
        });
        if (hasPrivTool || (Array.isArray(f.toolGroupIds) && f.toolGroupIds.length > 0)) out.push('herramientas MCP/plataforma');
      }
      return out;
    },
    sandboxHasPrivateContext() {
      return this.sandboxPrivateContextReasons().length > 0;
    },

    async loadSandboxPolicy() {
      try {
        const r = await fetch('/api/v1/admin/agent-sandboxes', { credentials: 'include' });
        if (r.ok) {
          const d = await r.json();
          this.sandboxInternetAllowed = !!(d && d.settings && d.settings.internet_enabled);
          if (d && Array.isArray(d.templates) && d.templates.length) {
            this.sandboxTemplates = d.templates.filter(function (tpl) { return tpl && tpl.allowed; });
          }
        }
      } catch (_) {}
    },

    /* ── Init: resolve mode from URL and load everything ────────────── */
    async init() {
      const params = new URLSearchParams(window.location.search);
      const id = params.get('id') || 'new';
      const from = params.get('from') || '';
      await this.loadPickers();
      await this.loadSponsors();
      await this.loadSandboxPolicy();
      if (id === 'new') {
        if (from) {
          await this.openDuplicateById(from);
        } else {
          this.openCreate();
        }
      } else {
        await this.openEditById(id);
      }
      if (this.editing && this.editingId) this.loadAgentEvalSuites();
      this.savedFormSnapshot = this.snapshot();
      this.dirty = false;
      this.loading = false;
      this.loadHealth();
      this.queueCostEstimate();
      if (params.get('try') === '1' && this.editing && this.editingId && typeof this.toggleTry === 'function') {
        queueMicrotask(() => {
          if (!this.tryOpen) this.toggleTry();
        });
      }
      window.addEventListener('beforeunload', (e) => {
        if (!this.dirty) return;
        e.preventDefault();
        e.returnValue = '';
      });
    },

    async openDuplicateById(sourceId) {
      await this.loadAgents();
      const src = this.agents.find((a) => String(a.id) === String(sourceId));
      if (!src) {
        this.notFound = true;
        return;
      }
      this.openDuplicate(src);
    },

    /* ── Data loading (same endpoints as the old modal) ─────────────── */
    async loadAgents() {
      try {
        const res = await fetch('/api/v1/agents', { credentials: 'include' });
        this.agents = (res.ok ? await res.json() : []) || [];
      } catch (_e) {
        this.agents = [];
      }
    },
    async loadPickers() {
      await Promise.all([this.loadLLMs(), this.loadKnowledge(), this.loadSharedMemories(), this.loadTools(), this.loadDataProducts(),
          this.loadSqlDatasources(), this.loadGlossary()]);
    },
    async loadLLMs() {
      try {
        const res = await fetch('/api/v1/llm?type=llm', { credentials: 'include' });
        this.llms = (res.ok ? await res.json() : []) || [];
      } catch (_e) {
        this.llms = [];
      }
    },
    async loadKnowledge() {
      try {
        const res = await fetch('/api/v1/knowledge', { credentials: 'include' });
        this.knowledge = (res.ok ? await res.json() : []) || [];
      } catch (_e) {
        this.knowledge = [];
      }
    },
    async loadSharedMemories() {
      try {
        const res = await fetch('/api/v1/agent-memories', { credentials: 'include' });
        const data = res.ok ? await res.json() : {};
        this.sharedMemories = data.items || [];
      } catch (_e) {
        this.sharedMemories = [];
      }
    },
    async loadMemoryBindings(agentId) {
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(agentId) + '/memory-bindings', { credentials: 'include' });
        if (!res.ok) {
          this.form.memoryBindings = [];
          return;
        }
        const data = await res.json();
        this.form.memoryBindings = (data.items || []).map((row) => ({
          memory_id: this.normUUID(row.memory_id || row.memoryId),
          access: row.access === 'write' ? 'write' : 'read',
        })).filter((b) => b.memory_id);
      } catch (_e) {
        this.form.memoryBindings = [];
      }
    },
    // Loads only production/published data products so the picker can only
    // bind governed (certified) assets — I5 / PLAN_DATA_CONTRACTS.md §5.2.
    async loadDataProducts() {
      try {
        const res = await fetch('/api/v1/knowledge/catalog/products', { credentials: 'include' });
        const data = (res.ok ? await res.json() : {}) || {};
        const all = data.data_products || data.items || [];
        this.dataProducts = all.filter((dp) => {
          const s = String(dp.status || '').toLowerCase();
          return s === 'production' || s === 'published';
        });
      } catch (_e) {
        this.dataProducts = [];
      }
    },
    async loadSqlDatasources() {
      try {
        const res = await fetch('/api/v1/datasources', { credentials: 'include' });
        const data = (res.ok ? await res.json() : []) || [];
        const all = Array.isArray(data) ? data : (data.items || []);
        this.sqlDatasources = all.filter((d) => {
          const k = String(d.kind || '').toLowerCase();
          return k === 'postgres' || k === 'postgresql';
        });
      } catch (_e) {
        this.sqlDatasources = [];
      }
    },
    dsAllowedSchemas(ds) {
      let cfg = ds?.config;
      if (typeof cfg === 'string') { try { cfg = JSON.parse(cfg); } catch (_e) { cfg = {}; } }
      return Array.isArray(cfg?.sql_access?.allowed_schemas) ? cfg.sql_access.allowed_schemas : [];
    },
    addSqlConnection() {
      if (!Array.isArray(this.form.sqlConnections)) this.form.sqlConnections = [];
      this.form.sqlConnections.push({
        datasource_id: '',
        schemasText: '',
        tablesText: '',
        statement_timeout_ms: '',
        max_rows: '',
        max_response_bytes: '',
        rate_per_min: '',
      });
    },
    removeSqlConnection(idx) {
      if (!Array.isArray(this.form.sqlConnections)) return;
      this.form.sqlConnections.splice(idx, 1);
    },
    onSqlConnPick(sc) {
      if (!sc || sc.schemasText) return;
      const ds = this.sqlDatasources.find((x) => x.id === sc.datasource_id);
      const allowed = this.dsAllowedSchemas(ds);
      if (allowed.length) sc.schemasText = allowed.join(', ');
    },
        // W2: halt state + dead/untyped tools + bound data-contract health in one strip.
    async loadHealth() {
      if (!this.editingId) { this.health = null; return; }
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(this.editingId) + '/binding-health', { credentials: 'include' });
        this.health = res.ok ? await res.json() : null;
      } catch (_e) {
        this.health = null;
      }
    },
    async setAgentEnabled(enabled) {
      if (!this.editingId) return;
      if (!enabled) {
        const ok = await window.gmConfirm({
          title: this.t('agentEdit.haltTitle', 'Halt agent'),
          message: this.t('agentEdit.haltConfirm', 'Stop this agent now? Runs and channels will be refused until it is resumed.'),
          confirmText: this.t('agentEdit.halt', 'Halt'),
          danger: true,
        });
        if (!ok) return;
      }
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(this.editingId) + '/enabled', {
          method: 'PATCH',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ enabled }),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          window.gmToast?.({ message: data.error || 'Could not change agent state', type: 'error' });
          return;
        }
        this.form.enabled = enabled;
        this.savedFormSnapshot = this.snapshot();
        this.checkDirty();
        await this.loadHealth();
      } catch (_e) { /* keep state */ }
    },
    async loadGlossary() {
      try {
        const res = await fetch('/api/v1/knowledge/catalog/glossary', { credentials: 'include' });
        const data = (res.ok ? await res.json() : {}) || {};
        this.glossaryTerms = data.glossary || data.items || [];
      } catch (_e) {
        this.glossaryTerms = [];
      }
    },
    async loadTools() {
      try {
        const [toolsRes, groupsRes] = await Promise.all([
          fetch('/api/v1/tools', { credentials: 'include' }),
          fetch('/api/v1/tool-groups', { credentials: 'include' }),
        ]);
        this.tools = (toolsRes.ok ? await toolsRes.json() : []) || [];
        this.toolGroups = (groupsRes.ok ? await groupsRes.json() : []) || [];
      } catch (_e) {
        this.tools = [];
        this.toolGroups = [];
      }
    },

    /* ── Form population ────────────────────────────────────────────── */
    emptyForm() {
      return { name: '', type: 'leaf', llmId: '', temperature: '', reasoningEffort: '', description: '', cost_center: '', systemPrompt: '', enabled: true, knowledgeIds: [], memoryBindings: [], dataProductIds: [], glossaryIds: [], toolIds: [], toolGroupIds: [], hasRunBudget: false, maxTokensPerRun: '', maxLlmCalls: '', maxToolRounds: '', doomLoopThreshold: '', spendCapMessage: '', hasContextPolicy: false, cpMaxToolResultChars: '', cpPruneToolRounds: '', cpSummarizeWhenGt: '', cpKeepRecent: '', cpMaxRagChars: '', cpSummarizeMode: 'extractive', cpToolRetrieval: 'off', cpToolTopK: '', cpToolCore: '', cpProgressMode: 'off', cpProgressStyle: 'chat_bubbles', cpProgressMinDelayMs: '800', cpProgressMaxUpdates: '4', requireRag: false, requireLiteralQuotes: false, outputSchema: '', streamResponses: true, showExecutionSteps: true, hitlMutating: false, hitlTools: '', hitlTtlHours: '24', hitlApproverPolicy: 'sponsor', hitlApproverUserIds: '', hitlWebhookUrl: '', toolPolicyAllow: '', toolPolicyDeny: '', sandboxEnabled: false, sandboxTemplate: 'default', sandboxNetworkMode: 'none', sandboxApprovalMode: 'balanced', sandboxAttachments: true, sandboxMyDocuments: false, sandboxTimeoutSec: '120', sandboxIdleMin: '15', piiPolicy: 'allow', sponsorId: '', sponsorInferred: false, sponsorOrphaned: false, aclEmails: '', aclGroups: '', orchChildren: [], orchSteps: [], hasTokenQuota: false, tqLimit: '', tqPeriod: 'day', tqPeriodDays: '30', tqTimezone: 'UTC' };
    },
    formatOutputSchema(raw) {
      if (raw == null || raw === '' || raw === 'null') return '';
      if (typeof raw === 'string') {
        try { return JSON.stringify(JSON.parse(raw), null, 2); } catch (_e) { return raw; }
      }
      try { return JSON.stringify(raw, null, 2); } catch (_e) { return ''; }
    },
    splitToolNames(raw) {
      return String(raw || '').split(/[,\n]+/).map((s) => s.trim()).filter(Boolean);
    },
    joinToolNames(list) {
      return Array.isArray(list) ? list.filter(Boolean).join(', ') : '';
    },
    openCreate() {
      this.editing = false;
      this.editingId = '';
      this.editEvalWarning = null;
      this.dataContractWarning = '';
      this.error = '';
      this.resetAvatarState();
      this.resetVersionState();
      this.editingAgentIndicator = '';
      this.form = this.emptyForm();
      this.toolPickerQuery = '';
      this.expandedToolGroups = {};
    },
    formFromAgent(a, dup) {
      const mode = this.type(a);
      const budget = a.runBudget || null;
      const tq = this.tqFrom(a);
      const cp = this.cpFrom(a);
      return {
        name: dup ? this.dupName(a.name || '') : (a.name || ''),
        type: mode,
        llmId: this.normUUID(a.llmId),
        temperature: a.temperature == null ? '' : String(a.temperature),
        reasoningEffort: this.fmtReasoning(a),
        description: a.description || '',
        cost_center: a.cost_center || '',
        sandboxEnabled: !!(a.sandbox_config && a.sandbox_config.enabled),
        sandboxTemplate: 'default',
        sandboxLifecycle: (a.sandbox_config && a.sandbox_config.lifecycle === 'persistent') ? 'persistent' : 'conversation',
        sandboxNetworkMode: (a.sandbox_config && a.sandbox_config.network && a.sandbox_config.network.mode === 'internet') ? 'internet' : 'none',
        sandboxApprovalMode: (a.sandbox_config && a.sandbox_config.approval_mode) || 'balanced',
        sandboxAttachments: a.sandbox_config && a.sandbox_config.sources ? !!a.sandbox_config.sources.attachments : true,
        sandboxMyDocuments: !!(a.sandbox_config && a.sandbox_config.sources && a.sandbox_config.sources.my_documents),
        sandboxTimeoutSec: String((a.sandbox_config && a.sandbox_config.limits && a.sandbox_config.limits.command_timeout_seconds) || 120),
        sandboxIdleMin: String((a.sandbox_config && a.sandbox_config.limits && a.sandbox_config.limits.idle_minutes) || 15),
        systemPrompt: a.systemPrompt || '',
        enabled: a.enabled !== false,
        knowledgeIds: Array.isArray(a.knowledgeIds) ? a.knowledgeIds.map((id) => this.normUUID(id)).filter(Boolean) : [],
        memoryBindings: [],
        dataProductIds: Array.isArray(a.dataProductIds) ? a.dataProductIds.map((id) => this.normUUID(id)).filter(Boolean) : [],
        glossaryIds: Array.isArray(a.glossaryIds) ? a.glossaryIds.map((id) => this.normUUID(id)).filter(Boolean) : [],
        toolIds: Array.isArray(a.toolIds) ? a.toolIds.map((id) => this.normUUID(id)).filter(Boolean) : [],
        toolGroupIds: Array.isArray(a.toolGroupIds) ? a.toolGroupIds.map((id) => this.normUUID(id)).filter(Boolean) : [],
        hasRunBudget: !!budget,
        maxTokensPerRun: typeof budget?.max_tokens_per_run === 'number' ? String(budget.max_tokens_per_run) : '',
        maxLlmCalls: typeof budget?.max_llm_calls === 'number' ? String(budget.max_llm_calls) : '',
        maxToolRounds: typeof budget?.max_tool_rounds === 'number' ? String(budget.max_tool_rounds) : '',
        doomLoopThreshold: typeof budget?.doom_loop_threshold === 'number' ? String(budget.doom_loop_threshold) : '',
        spendCapMessage: budget?.spend_cap_message || '',
        hasContextPolicy: !!cp,
        cpMaxToolResultChars: cp?.max_tool_result_chars != null ? String(cp.max_tool_result_chars) : '',
        cpPruneToolRounds: cp?.prune_tool_results_after_rounds != null ? String(cp.prune_tool_results_after_rounds) : '',
        cpSummarizeWhenGt: cp?.summarize_when_messages_gt != null ? String(cp.summarize_when_messages_gt) : '',
        cpKeepRecent: cp?.keep_recent_messages != null ? String(cp.keep_recent_messages) : '',
        cpMaxRagChars: cp?.max_rag_chars != null ? String(cp.max_rag_chars) : '',
        cpSummarizeMode: cp?.summarize_mode || 'extractive',
        cpToolRetrieval: cp?.tool_retrieval || 'off',
        cpToolTopK: cp?.tool_top_k != null ? String(cp.tool_top_k) : '',
        cpToolCore: Array.isArray(cp?.tool_core) ? cp.tool_core.join(', ') : '',
        cpProgressMode: cp?.progress_narration?.mode || 'off',
        cpProgressStyle: cp?.progress_narration?.style || 'chat_bubbles',
        cpProgressMinDelayMs: cp?.progress_narration?.min_delay_ms != null ? String(cp.progress_narration.min_delay_ms) : '800',
        cpProgressMaxUpdates: cp?.progress_narration?.max_updates != null ? String(cp.progress_narration.max_updates) : '4',
        sqlConnections: Array.isArray(cp?.sql_connections) ? cp.sql_connections.map((b) => ({
          datasource_id: b.datasource_id || '',
          schemasText: Array.isArray(b.schemas) ? b.schemas.join(', ') : '',
          tablesText: Array.isArray(b.tables) ? b.tables.join(', ') : '',
          statement_timeout_ms: b.statement_timeout_ms ? String(b.statement_timeout_ms) : '',
          max_rows: b.max_rows ? String(b.max_rows) : '',
          max_response_bytes: b.max_response_bytes ? String(b.max_response_bytes) : '',
          rate_per_min: b.rate_per_min ? String(b.rate_per_min) : '',
        })) : [],
        requireRag: !!a.requireRagCitation,
        requireLiteralQuotes: !!(a.requireLiteralQuotes),

        outputSchema: this.formatOutputSchema(a.outputSchema),
        streamResponses: a.streamResponses !== false,
        showExecutionSteps: a.showExecutionSteps !== false,
        hitlMutating: !!(a.toolHitl && (a.toolHitl.mutating || a.toolHitl.dangerous)),
        hitlTools: (a.toolHitl && Array.isArray(a.toolHitl.tools) ? a.toolHitl.tools.join(', ') : '') || '',
        hitlTtlHours: String((a.toolHitl && a.toolHitl.ttl_hours) || 24),
        hitlApproverPolicy: (a.toolHitl && a.toolHitl.approver_policy) || 'sponsor',
        hitlApproverUserIds: (a.toolHitl && Array.isArray(a.toolHitl.approver_user_ids) ? a.toolHitl.approver_user_ids.join(',') : '') || '',
        hitlWebhookUrl: (a.toolHitl && a.toolHitl.webhook_url) || '',
        toolPolicyAllow: this.joinToolNames((a.toolPolicy && a.toolPolicy.allow) || []),
        toolPolicyDeny: this.joinToolNames((a.toolPolicy && a.toolPolicy.deny) || []),
        piiPolicy: a.piiPolicy === 'deny' ? 'deny' : 'allow',
        sponsorId: a.sponsorId || '',
        sponsorInferred: !!a.sponsorInferred,
        sponsorOrphaned: !!a.sponsorOrphaned,
        aclEmails: '',
        aclGroups: '',
        orchChildren: mode === 'supervisor' ? this.orchIds(a, 'supervisor') : [],
        orchSteps: mode === 'chain' ? this.orchIds(a, 'chain') : [],
        hasTokenQuota: !!tq,
        tqLimit: tq?.limit_tokens != null ? String(tq.limit_tokens) : '',
        tqPeriod: tq?.period || 'day',
        tqPeriodDays: tq?.period_days != null ? String(tq.period_days) : '30',
        tqTimezone: tq?.timezone || 'UTC',
      };
    },
    async openEditById(id) {
      // Fetch the single agent so the URL is the source of truth
      // (deep links to a specific agent work without loading the list).
      let agent = this.agents.find((a) => String(a.id) === String(id));
      if (!agent) {
        await this.loadAgents();
        agent = this.agents.find((a) => String(a.id) === String(id));
      }
      if (!agent) {
        // Fall back to the detail endpoint (covers pagination/filters).
        try {
          const res = await fetch('/api/v1/agents/' + encodeURIComponent(id), { credentials: 'include' });
          if (res.ok) agent = await res.json();
        } catch (_e) { /* notFound below */ }
      }
      if (!agent) {
        this.notFound = true;
        return;
      }
      this.editing = true;
      this.editingId = agent.id;
      this.editEvalWarning = agent.evalWarning || null;
      this.dataContractWarning = agent.dataContractWarning || '';
      this.error = '';
      this.resetAvatarState();
      this.editingAgentIndicator = agent.indicator || agent.Indicator || '';
      this.avatarUrl = this.agentAvatarUrl(agent);
      this.form = this.formFromAgent(agent, false);
      await this.loadResourceACL('agent', agent.id);
      await this.loadMemoryBindings(agent.id);
      this.toolPickerQuery = '';
      this.expandedToolGroups = {};
      await this.refreshVersions();
      if (typeof this.loadChannels === 'function') await this.loadChannels();
    },
    openDuplicate(a) {
      this.editing = false;
      this.editingId = '';
      this.editEvalWarning = null;
      this.dataContractWarning = '';
      this.error = '';
      this.resetAvatarState();
      this.resetVersionState();
      this.editingAgentIndicator = '';
      this.form = this.formFromAgent(a, true);
      this.toolPickerQuery = '';
      this.expandedToolGroups = {};
    },
    dupName(base) {
      const used = new Set(this.agents.map((a) => a.name));
      if (!used.has(base)) return base + ' (copy)';
      let i = 2;
      while (used.has(`${base} (copy ${i})`)) i++;
      return `${base} (copy ${i})`;
    },

    async reloadAgentIntoForm() {
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(this.editingId), { credentials: 'include' });
        if (!res.ok) return;
        const agent = await res.json();
        this.editEvalWarning = agent.evalWarning || null;
        this.dataContractWarning = agent.dataContractWarning || '';
        this.form = this.formFromAgent(agent, false);
        this.savedFormSnapshot = this.snapshot();
        this.dirty = false;
        this.loadHealth();
      } catch (_e) { /* keep current form */ }
    },

    /* ── Helpers (verbatim from agents.js) ──────────────────────────── */
    t(key, fallback, params) {
      return window.t ? window.t(key, fallback, params) : (fallback || key);
    },
    normUUID(v) {
      if (!v) return '';
      if (typeof v === 'string') return v;
      if (typeof v === 'object' && v.UUID) return String(v.UUID);
      return '';
    },
    type(a) {
      const t = String(a.agentType || '').trim();
      if (!t || t === 'simple_chat' || t === 'rag' || t === 'chat' || t === 'agent') return 'leaf';
      return t;
    },
    fmtReasoning(a) {
      const r = a.reasoningEffort ?? a.reasoning_effort;
      if (r == null || r === '') return '';
      if (typeof r === 'object' && 'String' in r) {
        if (r.Valid === false) return '';
        return r.String || '';
      }
      return String(r);
    },
    orchIds(a, mode) {
      const c = a.orchestrationConfig || a.orchestration_config || null;
      if (!c) return [];
      const arr = mode === 'chain' ? (c.steps || c.Steps || []) : (c.children || c.Children || []);
      return (Array.isArray(arr) ? arr : []).map((id) => this.normUUID(id)).filter(Boolean);
    },
    tqFrom(a) {
      const tq = a.tokenQuota || a.token_quota || null;
      if (!tq) return null;
      if (typeof tq === 'string') { try { return JSON.parse(tq); } catch { return null; } }
      return typeof tq === 'object' ? tq : null;
    },
    cpFrom(a) {
      const raw = a.contextPolicy || a.context_policy;
      if (!raw || typeof raw !== 'object') return null;
      return raw;
    },
    formModeChanged() {
      if (this.form.type === 'leaf' || this.form.type === 'external') {
        if (!this.form.temperature) this.form.temperature = '';
      }
    },
    orchModeNeedsPicker() { return this.form.type === 'supervisor' || this.form.type === 'chain'; },
    orchOptions() { return this.agents.filter((a) => String(a.id) !== String(this.editingId)); },
    toggleOrch(id, mode) {
      const key = mode === 'chain' ? 'orchSteps' : 'orchChildren';
      const cur = this.form[key] || [];
      this.form[key] = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
    },


    /* ── Dirty tracking ─────────────────────────────────────────────── */
    snapshot() {
      // Data products / glossary warnings can change server-side; only the
      // editable form participates in the dirty comparison.
      const f = { ...this.form };
      return JSON.stringify(f);
    },
    checkDirty() {
      this.dirty = this.snapshot() !== this.savedFormSnapshot;
      this.queueCostEstimate();
    },
    queueCostEstimate() {
      if (this.costEstimateTimer) window.clearTimeout(this.costEstimateTimer);
      this.costEstimateTimer = window.setTimeout(() => this.refreshCostEstimate(), 250);
    },
    async refreshCostEstimate() {
      const sequence = ++this.costEstimateSequence;
      this.costEstimateError = '';
      if (!this.form.llmId) {
        this.costEstimate = null;
        this.costEstimateLoading = false;
        return;
      }
      const runBudget = {};
      const maxTokens = Number(this.form.maxTokensPerRun);
      if (this.form.hasRunBudget && Number.isFinite(maxTokens) && maxTokens > 0) runBudget.max_tokens_per_run = Math.round(maxTokens);
      const tokenQuota = {};
      const quotaLimit = Number(this.form.tqLimit);
      if (this.form.hasTokenQuota && Number.isFinite(quotaLimit) && quotaLimit > 0) tokenQuota.limit_tokens = Math.round(quotaLimit);
      this.costEstimateLoading = true;
      this.costEstimate = null;
      try {
        const res = await fetch('/api/v1/agents/estimate-cost', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({
            llm_id: this.form.llmId,
            system_prompt: this.form.systemPrompt || '',
            description: this.form.description || '',
            run_budget: runBudget,
            token_quota: tokenQuota,
          }),
        });
        if (!res.ok) throw new Error('Estimate unavailable (HTTP ' + res.status + ').');
        const result = await res.json();
        if (sequence === this.costEstimateSequence) this.costEstimate = result;
      } catch (err) {
        if (sequence === this.costEstimateSequence) {
          this.costEstimateError = (err && err.message) || 'Estimate unavailable.';
          this.costEstimate = { pricing_available: false, pricing_message: this.costEstimateError };
        }
      } finally {
        if (sequence === this.costEstimateSequence) this.costEstimateLoading = false;
      }
    },
    discardChanges() {
      if (!this.savedFormSnapshot) return;
      this.form = JSON.parse(this.savedFormSnapshot);
      this.checkDirty();
      this.error = '';
    },

    async loadSponsors() {
      try {
        const res = await fetch('/api/v1/agents/sponsor-candidates', { credentials: 'include' });
        if (!res.ok) return;
        const body = await res.json();
        this.sponsorCandidates = body.items || [];
      } catch (_e) { /* the select stays empty */ }
    },
    evalRunStatusClass(s) {
      if (s === 'completed') return 'g2-badge--success';
      if (s === 'failed') return 'g2-badge--danger';
      if (s === 'running') return 'g2-badge--brand';
      return 'g2-badge--neutral';
    },
    async loadAgentEvalSuites() {
      this.agentEvalSuites = [];
      this.evalSuitesLoading = true;
      const getJSON = async (url) => {
        const res = await fetch(url, { credentials: 'include' });
        return res.ok ? res.json() : null;
      };
      try {
        const [suites, datasets] = await Promise.all([
          getJSON('/api/v1/eval/suites?limit=500&offset=0'),
          getJSON('/api/v1/eval/datasets?limit=500&offset=0'),
        ]);
        const mine = ((suites && suites.items) || []).filter((s) => s.target_kind === 'agent' && String(s.target_agent_id) === String(this.editingId));
        const dsName = (id) => (((datasets && datasets.items) || []).find((d) => d.id === id) || {}).name || (id ? id.slice(0, 8) : '—');
        this.agentEvalSuites = await Promise.all(mine.map(async (suite) => {
          const runs = await getJSON('/api/v1/eval/runs?limit=1&offset=0&suite_id=' + encodeURIComponent(suite.id));
          const run = ((runs && runs.items) || [])[0] || null;
          let summary = run && run.summary;
          if (typeof summary === 'string') { try { summary = JSON.parse(summary); } catch (_e) { summary = null; } }
          const pr = summary && summary.pass_rate;
          return {
            suite,
            run,
            dataset: dsName(suite.dataset_id),
            passRate: pr == null ? '—' : (Number(pr) * 100).toFixed(1) + '%',
          };
        }));
      } catch (_e) {
        this.agentEvalSuites = [];
      } finally {
        this.evalSuitesLoading = false;
      }
    },
    async loadEffectiveAccess() {
      this.previewAccess = null;
      this.previewAccessError = '';
      if (!this.editingId || !this.previewUserId) return;
      this.previewAccessLoading = true;
      try {
        const url = '/api/v1/agents/' + encodeURIComponent(this.editingId)
          + '/effective-access?user_id=' + encodeURIComponent(this.previewUserId);
        const res = await fetch(url, { credentials: 'include' });
        const body = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(body.error || ('HTTP ' + res.status));
        this.previewAccess = body;
      } catch (e) {
        this.previewAccessError = String((e && e.message) || e);
      } finally {
        this.previewAccessLoading = false;
      }
    },
        async loadResourceACL(type, id) {
      if (!id) return;
      try {
        const res = await fetch('/api/v1/resource-acl?resource_type=' + encodeURIComponent(type) + '&resource_id=' + encodeURIComponent(id), { credentials: 'include' });
        if (!res.ok) return;
        const body = await res.json();
        this.form.aclEmails = (body.emails || []).join(', ');
        this.form.aclGroups = (body.groups || []).join(', ');
      } catch (_e) { /* keep blank */ }
    },
    async saveAccountability(id, replaceAcl) {
      if (this.form.sponsorId) {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(id) + '/sponsor', {
          method: 'POST',
          credentials: 'include',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ sponsor_id: this.form.sponsorId }),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          throw new Error(data.error || 'Could not set the accountable person.');
        }
      }
      const emails = (this.form.aclEmails || '').split(',').map((s) => s.trim()).filter(Boolean);
      const groups = (this.form.aclGroups || '').split(',').map((s) => s.trim()).filter(Boolean);
      if (!replaceAcl && emails.length === 0 && groups.length === 0) return;
      const res = await fetch('/api/v1/resource-acl', {
        method: 'PUT',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ resource_type: 'agent', resource_id: id, emails, groups }),
      });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new Error(data.error || 'Could not save who can use this agent.');
      }
    },

    /* ── Save / delete ──────────────────────────────────────────────── */
    buildPayload() {
      const f = this.form;
      const body = {
        name: f.name.trim(),
        agent_type: f.type,
        description: (f.description || '').trim(),
        cost_center: (f.cost_center || '').trim(),
          sandbox_config: {
            enabled: !!f.sandboxEnabled,
            template: f.sandboxTemplate || 'default',
            lifecycle: f.sandboxLifecycle === 'persistent' ? 'persistent' : 'conversation',
            network: { mode: (this.sandboxInternetAllowed && f.sandboxNetworkMode === 'internet') ? 'internet' : 'none' },
            approval_mode: f.sandboxApprovalMode || 'balanced',
            // Internet sessions never load private Gratia sources (lethal trifecta).
            sources: (this.sandboxInternetAllowed && f.sandboxNetworkMode === 'internet') ? {
              attachments: !!f.sandboxAttachments,
              my_documents: false,
              knowledge_ids: [],
              data_product_ids: [],
            } : {
              attachments: !!f.sandboxAttachments,
              my_documents: !!f.sandboxMyDocuments,
              knowledge_ids: (f.knowledgeIds || []).slice(),
              data_product_ids: (f.dataProductIds || []).slice(),
            },
            limits: {
              command_timeout_seconds: Math.max(10, Math.min(600, parseInt(f.sandboxTimeoutSec, 10) || 120)),
              idle_minutes: Math.max(1, Math.min(60, parseInt(f.sandboxIdleMin, 10) || 15)),
            },
          },
        system_prompt: f.systemPrompt || '',
        enabled: !!f.enabled,
        chat_memory_limit: 20,
      };
      if (f.llmId) body.llm_id = f.llmId;
      const t = parseFloat(f.temperature);
      if (!isNaN(t)) body.temperature = Math.min(2, Math.max(0, t));
      const re = (f.reasoningEffort || '').trim();
      if (re) body.reasoning_effort = re;
      if (Array.isArray(f.knowledgeIds) && f.knowledgeIds.length) body.knowledge_ids = f.knowledgeIds;
      // Always send data_product_ids when present so unchecking all clears the binding.
      if (Array.isArray(f.dataProductIds)) body.data_product_ids = f.dataProductIds;
      if (Array.isArray(f.glossaryIds)) body.glossary_ids = f.glossaryIds;
      body.tool_ids = Array.isArray(f.toolIds) ? f.toolIds : [];
      body.tool_group_ids = Array.isArray(f.toolGroupIds) ? f.toolGroupIds : [];
      if (typeof f.requireRag === 'boolean') {
        body.require_citation = f.requireRag;
        body.require_rag_citation = f.requireRag; // alias
      }
      if (typeof f.requireLiteralQuotes === 'boolean') {
        body.require_literal_quotes = !!(f.requireRag && f.requireLiteralQuotes);
      }
      {
        const os = String(f.outputSchema || '').trim();
        if (!os) body.output_schema = null;
        else {
          try { body.output_schema = JSON.parse(os); }
          catch (_e) { throw new Error('Final answer JSON Schema must be valid JSON'); }
        }
      }
      body.stream_responses = f.streamResponses !== false;
      body.show_execution_steps = f.showExecutionSteps !== false;
      body.tool_hitl_mutating = !!f.hitlMutating;
      const hitlTools = String(f.hitlTools || '').split(/[,;\s]+/).map((s) => s.trim()).filter(Boolean);
      const hitlNamed = String(f.hitlApproverUserIds || '').split(/[,;\s]+/).map((s) => s.trim()).filter(Boolean);
      body.tool_hitl = {
        mutating: !!f.hitlMutating,
        dangerous: !!f.hitlMutating,
        tools: hitlTools,
        ttl_hours: parseInt(f.hitlTtlHours, 10) || 24,
        approver_policy: f.hitlApproverPolicy || 'sponsor',
        approver_user_ids: hitlNamed,
        webhook_url: String(f.hitlWebhookUrl || '').trim(),
      };
      body.tool_policy_allow = this.splitToolNames(f.toolPolicyAllow);
      body.tool_policy_deny = this.splitToolNames(f.toolPolicyDeny);
      body.pii_policy = f.piiPolicy === 'deny' ? 'deny' : 'allow';
      if (f.hasRunBudget) {
        const rb = {};
        const mtr = parseFloat(f.maxTokensPerRun);
        if (!isNaN(mtr)) rb.max_tokens_per_run = Math.round(mtr);
        const mlc = parseFloat(f.maxLlmCalls);
        if (!isNaN(mlc)) rb.max_llm_calls = Math.round(mlc);
        const mtr2 = parseFloat(f.maxToolRounds);
        if (!isNaN(mtr2)) rb.max_tool_rounds = Math.round(mtr2);
        const dlt = parseFloat(f.doomLoopThreshold);
        if (!isNaN(dlt) && dlt >= 0) rb.doom_loop_threshold = Math.round(dlt);
        if (Object.keys(rb).length) body.run_budget = rb;
      }
      if (f.type === 'supervisor' || f.type === 'chain') {
        const ids = f.type === 'chain' ? (f.orchSteps || []) : (f.orchChildren || []);
        if (ids.length) body.orchestration_config = f.type === 'chain' ? { steps: ids } : { children: ids };
      }
      if (f.hasTokenQuota) {
        const tq = {};
        const tl = parseInt(f.tqLimit, 10);
        if (!isNaN(tl) && tl > 0) {
          tq.limit_tokens = tl;
          if (f.tqPeriod === 'rolling_days') {
            tq.period = 'rolling_days';
            tq.period_days = parseInt(f.tqPeriodDays, 10) || 30;
          } else {
            tq.period = f.tqPeriod || 'day';
            tq.timezone = f.tqTimezone || 'UTC';
          }
        }
        if (Object.keys(tq).length) body.token_quota = tq;
      }
      {
        const cp = {};
        if (f.hasContextPolicy) {
          const mt = parseInt(f.cpMaxToolResultChars, 10);
          if (!isNaN(mt) && mt >= 0) cp.max_tool_result_chars = mt;
          const pr = parseInt(f.cpPruneToolRounds, 10);
          if (!isNaN(pr) && pr >= 0) cp.prune_tool_results_after_rounds = pr;
          const sw = parseInt(f.cpSummarizeWhenGt, 10);
          if (!isNaN(sw) && sw > 0) cp.summarize_when_messages_gt = sw;
          const kr = parseInt(f.cpKeepRecent, 10);
          if (!isNaN(kr) && kr > 0) cp.keep_recent_messages = kr;
          const mr = parseInt(f.cpMaxRagChars, 10);
          if (!isNaN(mr) && mr > 0) cp.max_rag_chars = mr;
          if (f.cpSummarizeMode === 'llm') cp.summarize_mode = 'llm';
          if (f.cpToolRetrieval && f.cpToolRetrieval !== 'off') cp.tool_retrieval = f.cpToolRetrieval;
          const tk = parseInt(f.cpToolTopK, 10);
          if (!isNaN(tk) && tk > 0) cp.tool_top_k = tk;
          const core = (f.cpToolCore || '').split(',').map((s) => s.trim()).filter(Boolean);
          if (core.length) cp.tool_core = core;
        }
        if (f.cpProgressMode && f.cpProgressMode !== 'off') {
          const pn = {
            mode: f.cpProgressMode,
            style: f.cpProgressStyle === 'timeline' ? 'timeline' : 'chat_bubbles',
          };
          const md = parseInt(f.cpProgressMinDelayMs, 10);
          if (!isNaN(md) && md >= 0) pn.min_delay_ms = md;
          const mu = parseInt(f.cpProgressMaxUpdates, 10);
          if (!isNaN(mu) && mu >= 1) pn.max_updates = mu;
          cp.progress_narration = pn;
        }
        const sqlConns = (Array.isArray(f.sqlConnections) ? f.sqlConnections : [])
          .map((sc) => {
            const dsId = String(sc.datasource_id || '').trim();
            const schemas = String(sc.schemasText || '').split(',').map((x) => x.trim().toLowerCase()).filter(Boolean);
            if (!dsId || !schemas.length) return null;
            const entry = { datasource_id: dsId, schemas };
            const tables = String(sc.tablesText || '').split(',').map((x) => x.trim().toLowerCase()).filter(Boolean);
            if (tables.length) entry.tables = tables;
            const posInt = (v) => { const n = parseInt(String(v || '').trim(), 10); return Number.isFinite(n) && n > 0 ? n : undefined; };
            const st = posInt(sc.statement_timeout_ms); if (st) entry.statement_timeout_ms = st;
            const mr = posInt(sc.max_rows); if (mr) entry.max_rows = mr;
            const mb = posInt(sc.max_response_bytes); if (mb) entry.max_response_bytes = mb;
            const rp = posInt(sc.rate_per_min); if (rp) entry.rate_per_min = rp;
            return entry;
          })
          .filter(Boolean);
        if (sqlConns.length) cp.sql_connections = sqlConns;
        if (Object.keys(cp).length) body.context_policy = cp;
        else if (this.editing) body.context_policy = null;
      }
      return body;
    },
    async save() {
      if (!this.form.name.trim()) {
        this.error = 'Name is required.';
        return;
      }
      this.saving = true;
      this.error = '';
      try {
        const url = this.editing ? '/api/v1/agents/' + this.editingId : '/api/v1/agents';
        const res = await fetch(url, {
          method: this.editing ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(this.buildPayload()),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          if (res.status === 409 && (data.code === 'eval_hard_gate' || /eval hard gate/i.test(data.error || ''))) {
            const warn = data.eval_warning || {};
            const detail = [warn.message || data.error, this.evalWarningMeta(warn), this.t('agents.hardGateHint', 'Fix the linked suite (re-run until green) before editing this agent.')]
              .filter(Boolean).join('\n\n');
            const goRun = await window.gmConfirm({
              title: this.t('agents.hardGateTitle', 'Save blocked by eval hard gate'),
              message: detail,
              confirmText: warn.run_id
                ? this.t('agents.openEvalRun', 'Open eval run')
                : this.t('eval.evalSuites', 'Eval suites'),
              cancelText: this.t('common.close', 'Close'),
              danger: true,
            });
            if (goRun) {
              window.location.href = warn.run_id
                ? this.evalRunHref(warn)
                : '/admin/operate/eval?tab=suites';
            }
            this.editEvalWarning = warn.message ? warn : this.editEvalWarning;
            this.error = warn.message || data.error || this.t('agents.hardGateTitle', 'Save blocked by eval hard gate');
            return;
          }
          this.error = data.error || 'Could not save the agent.';
          return;
        }
        const saved = await res.json().catch(() => ({}));
        // Upload pending avatar after the agent exists (edit or create).
        if (this.avatarDirty && this.avatarFile) {
          const targetId = (this.editing && this.editingId) ? this.editingId : (saved && saved.id);
          if (targetId) {
            try {
              await this.uploadAvatar(targetId);
            } catch (e) {
              this.error = (e && e.message) || 'Avatar upload failed.';
              return;
            }
          }
        }
        if (saved && saved.dataContractWarning) {
          this.dataContractWarning = saved.dataContractWarning;
          await window.gmConfirm({
            title: this.t('agents.dataContractWarnTitle', 'Data contract warning'),
            message: saved.dataContractWarning,
            confirmText: 'OK',
            cancelText: this.t('common.close', 'Close'),
            infoOnly: true,
          });
        } else {
          this.dataContractWarning = '';
        }
        if (saved && saved.evalWarning && saved.evalWarning.message) {
          const warn = saved.evalWarning;
          const goRun = await window.gmConfirm({
            title: this.t('agents.softGateTitle', 'Eval soft warning'),
            message: [warn.message, this.evalWarningMeta(warn)].filter(Boolean).join('\n\n'),
            confirmText: warn.run_id
              ? this.t('agents.openEvalRun', 'Open eval run')
              : 'OK',
            cancelText: this.t('common.close', 'Close'),
            infoOnly: !warn.run_id,
          });
          if (goRun && warn.run_id) {
            window.location.href = this.evalRunHref(warn);
            return;
          }
        }
        // Success: sync URL to the canonical edit address and reset dirty.
        const isNew = !this.editing;
        if (isNew && saved && saved.id) {
          const url = new URL(window.location.href);
          url.searchParams.set('id', saved.id);
          url.searchParams.delete('from');
          window.history.replaceState({}, '', url.pathname + url.search + url.hash);
          this.editing = true;
          this.editingId = saved.id;
        }
        const agentIdForMemory = this.editingId || (saved && saved.id);
        if (agentIdForMemory) {
          try {
            await this.saveAccountability(agentIdForMemory, !isNew);
          } catch (accErr) {
            this.error = (accErr && accErr.message) || 'Agent saved, but the accountable person or access list did not.';
            return;
          }
        }
        if (agentIdForMemory) {
          try {
            await this.saveMemoryBindings(agentIdForMemory);
          } catch (memErr) {
            this.error = (memErr && memErr.message) || 'Agent saved but memory bindings failed.';
            return;
          }
        }
        this.editEvalWarning = (saved && saved.evalWarning && saved.evalWarning.message) ? saved.evalWarning : null;
        if (saved && saved.avatarUrl) this.avatarUrl = saved.avatarUrl;
        this.savedFormSnapshot = this.snapshot();
        this.dirty = false;
        // Direct save = legacy update path: refresh version state (the
        // current live version snapshot is rewritten server-side, plan §5).
        await this.refreshVersions();
        if (typeof this.loadChannels === 'function') await this.loadChannels();
        window.gmToast && window.gmToast({ message: this.t('common.saved', 'Saved'), type: 'success' });
      } catch (_e) {
        this.error = 'An error occurred. Try again.';
      } finally {
        this.saving = false;
      }
    },
    async doDelete() {
      if (!this.editingId) return;
      this.saving = true;
      try {
        const res = await fetch('/api/v1/agents/' + this.editingId, { method: 'DELETE', credentials: 'include' });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          this.error = data.error || 'Could not delete the agent.';
          return;
        }
        window.location.href = '/admin/build/agents';
      } catch (_e) {
        this.error = 'An error occurred. Try again.';
      } finally {
        this.saving = false;
      }
    },
    runInPlayground() {
      // legacy alias — open Try drawer instead of retired playground page
      if (typeof this.toggleTry === 'function') this.toggleTry();
    },
    async confirmDelete() {
      const ok = await window.gmConfirm({
        title: this.t('agents.deleteTitle', 'Delete agent'),
        message: this.t('agents.deleteConfirmBefore', 'Are you sure you want to delete')
          + ` ${this.form.name || ''}` + this.t('agents.deleteConfirmAfter', '? This can\'t be undone.'),
        confirmText: this.t('common.delete', 'Delete'),
        cancelText: this.t('common.cancel', 'Cancel'),
        danger: true,
      });
      if (ok) await this.doDelete();
    },
    async showHardGateBlocked(warn) {
      const detail = [warn.message, this.evalWarningMeta(warn), this.t('agents.publishGateHint', 'Publishing is blocked while the linked eval suite is failing. Re-run the suite until green, or accept with override in the eval run.')]
        .filter(Boolean).join('\n\n');
      const goRun = await window.gmConfirm({
        title: this.t('agents.publishGateTitle', 'Publish blocked by eval hard gate'),
        message: detail,
        confirmText: warn.run_id ? this.t('agents.openEvalRun', 'Open eval run') : this.t('eval.evalSuites', 'Eval suites'),
        cancelText: this.t('common.close', 'Close'),
        danger: true,
      });
      if (goRun) {
        window.location.href = warn.run_id ? this.evalRunHref(warn) : '/admin/operate/eval?tab=suites';
      }
    },
    openHelp() {
      window.gmConfirm({
        title: this.t('agents.helpFormTitle', 'Agent form'),
        message: [
          this.t('agents.helpFormIntro', 'Define identity, LLM binding, system prompt, tools, knowledge and memory settings.'),
          this.t('agents.helpFormTools', 'platform tools (MCP, API, SQL, RAG) exposed to the agent.'),
          this.t('agents.helpFormKnowledge', 'knowledge bases used for retrieval grounding.'),
          this.t('agents.helpFormMemory', 'session memory persistence (DB-backed) and context window handling.'),
        ].join('\n\n'),
        confirmText: 'OK',
        cancelText: this.t('common.close', 'Close'),
        infoOnly: true,
      });
    },

    /* ── Eval helpers (same as agents.js) ───────────────────────────── */
    evalRunHref(warn) {
      const id = warn?.run_id || warn?.runId || '';
      if (!id) return '/admin/operate/eval?tab=runs';
      return '/admin/operate/eval?tab=runs&run_id=' + encodeURIComponent(id);
    },
    evalWarningMeta(warn) {
      if (!warn) return '';
      const parts = [];
      if (typeof warn.pass_rate === 'number' && typeof warn.pass_rate_min === 'number' && warn.pass_rate_min > 0) {
        parts.push(this.t('agents.evalPassMeta', 'Pass rate {rate} (min {min})', {
          rate: Number(warn.pass_rate).toFixed(3),
          min: Number(warn.pass_rate_min).toFixed(3),
        }));
      }
      if (warn.regression) parts.push(this.t('eval.regression', 'Regression'));
      return parts.join(' · ');
    },

    /* ── Avatar (same contract as agents.js) ────────────────────────── */
    isAssistantAgent() {
      return String(this.editingAgentIndicator || '') === 'gratia-assistant';
    },
    agentAvatarUrl(a) {
      if (!a) return '';
      // Platform assistant always renders via its avatar endpoint: the
      // handler serves the Grati mascot even without a custom upload.
      if (String(a.indicator || a.Indicator || '') === 'gratia-assistant') {
        return '/api/v1/agents/' + a.id + '/avatar';
      }
      const url = a.avatarUrl || a.avatar_url || '';
      if (!url) return '';
      return url + (url.includes('?') ? '&' : '?') + 'v=' + encodeURIComponent(String(a.updatedAt || a.updated_at || ''));
    },
    get avatarPreviewUrl() {
      if (this.avatarObjectUrl) return this.avatarObjectUrl;
      return this.avatarUrl;
    },
    resetAvatarState() {
      if (this.avatarObjectUrl) { try { URL.revokeObjectURL(this.avatarObjectUrl); } catch (_e) {} }
      this.avatarUrl = '';
      this.avatarDirty = false;
      this.avatarFile = null;
      this.avatarObjectUrl = '';
      this.avatarError = '';
    },
    async onAvatarPicked(ev) {
      const file = ev.target && ev.target.files && ev.target.files[0];
      ev.target.value = '';
      if (!file) return;
      this.avatarError = '';
      const okTypes = ['image/png', 'image/jpeg', 'image/gif', 'image/webp'];
      if (!okTypes.includes(file.type)) {
        this.avatarError = this.t('agents.avatarTypeError', 'Unsupported format. Use PNG, JPEG, GIF or WebP.');
        return;
      }
      if (file.size > 2 * 1024 * 1024) {
        this.avatarError = this.t('agents.avatarSizeError', 'Image too large (max 2 MB).');
        return;
      }
      if (this.avatarObjectUrl) { try { URL.revokeObjectURL(this.avatarObjectUrl); } catch (_e) {} }
      this.avatarFile = file;
      this.avatarDirty = true;
      this.avatarObjectUrl = URL.createObjectURL(file);
    },
    async uploadAvatar(agentId) {
      if (!this.avatarDirty || !this.avatarFile) return;
      const fd = new FormData();
      fd.append('file', this.avatarFile);
      const res = await fetch('/api/v1/agents/' + agentId + '/avatar', {
        method: 'POST',
        credentials: 'include',
        body: fd,
      });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new Error(data.error || 'Avatar upload failed.');
      }
      if (this.avatarObjectUrl) { try { URL.revokeObjectURL(this.avatarObjectUrl); } catch (_e) {} }
      this.avatarObjectUrl = '';
      this.avatarFile = null;
      this.avatarDirty = false;
    },
    async removeAvatar() {
      if (!this.editingId) return;
      try {
        const res = await fetch('/api/v1/agents/' + this.editingId + '/avatar', {
          method: 'DELETE',
          credentials: 'include',
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          this.avatarError = data.error || 'Could not remove the avatar.';
          return;
        }
        this.resetAvatarState();
        const url = new URL(window.location.href);
        url.searchParams.set('v', String(Date.now()));
        window.history.replaceState({}, '', url.pathname + url.search);
        this.avatarUrl = '/api/v1/agents/' + this.editingId + '/avatar?v=' + Date.now();
      } catch (_e) {
        this.avatarError = 'Could not remove the avatar.';
      }
    },
    };
  };
})();
