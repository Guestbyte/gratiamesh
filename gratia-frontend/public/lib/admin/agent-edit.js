// agent-edit.js — Alpine component for the dedicated agent edit page
// (/admin/build/agents/edit?id=…). WordPress-style two-column form: main
// column (identity / behavior / knowledge / tools / advanced) + side rail
// (publish / model / quota / versions / danger). Reuses POST/PUT
// /api/v1/agents, the avatar endpoints and the versioning endpoints
// (docs/PLAN_AGENT_VERSIONING.md): draft save → publish (creates next
// version) → restore (creates next version from a previous one).
//
// Modes via URL:
//   ?id=<uuid>  → edit existing agent (single source of truth is the URL)
//   ?id=new     → create new agent
//   ?from=<id>  → duplicate existing agent into "new" (prefilled form)
document.addEventListener('alpine:init', () => {
  window.Alpine.data('g2AgentEdit', () => ({
    /* ── Page state ─────────────────────────────────────────────────── */
    loading: true,
    notFound: false,
    saving: false,
    error: '',
    editing: false,
    editingId: '',
    editEvalWarning: null,
    dataContractWarning: '',
    dirty: false,
    // Snapshot of the last saved form (JSON) for dirty comparison.
    savedFormSnapshot: '',
    agents: [],
    sponsorCandidates: [],
    llms: [],
    knowledge: [],
    sharedMemories: [],
    dataProducts: [],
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

    form: { name: '', type: 'leaf', llmId: '', temperature: '', reasoningEffort: '', description: '', systemPrompt: '', enabled: true, knowledgeIds: [], memoryBindings: [], dataProductIds: [], glossaryIds: [], toolIds: [], toolGroupIds: [], hasRunBudget: false, maxTokensPerRun: '', maxLlmCalls: '', maxToolRounds: '', spendCapMessage: '', hasContextPolicy: false, cpMaxToolResultChars: '', cpPruneToolRounds: '', cpSummarizeWhenGt: '', cpKeepRecent: '', cpMaxRagChars: '', cpSummarizeMode: 'extractive', cpToolRetrieval: 'off', cpToolTopK: '', cpToolCore: '', requireRag: false, hitlMutating: false, piiPolicy: 'allow', sponsorId: '', sponsorInferred: false, sponsorOrphaned: false, aclEmails: '', aclGroups: '', orchChildren: [], orchSteps: [], hasTokenQuota: false, tqLimit: '', tqPeriod: 'day', tqPeriodDays: '30', tqTimezone: 'UTC' },

    /* ── Init: resolve mode from URL and load everything ────────────── */
    async init() {
      const params = new URLSearchParams(window.location.search);
      const id = params.get('id') || 'new';
      const from = params.get('from') || '';
      await this.loadPickers();
      await this.loadSponsors();
      if (id === 'new') {
        if (from) {
          await this.openDuplicateById(from);
        } else {
          this.openCreate();
        }
      } else {
        await this.openEditById(id);
      }
      this.savedFormSnapshot = this.snapshot();
      this.dirty = false;
      this.loading = false;
      this.queueCostEstimate();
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
      await Promise.all([this.loadLLMs(), this.loadKnowledge(), this.loadSharedMemories(), this.loadTools(), this.loadDataProducts(), this.loadGlossary()]);
    },
    async loadLLMs() {
      try {
        const res = await fetch('/api/v1/llm', { credentials: 'include' });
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
      return { name: '', type: 'leaf', llmId: '', temperature: '', reasoningEffort: '', description: '', systemPrompt: '', enabled: true, knowledgeIds: [], memoryBindings: [], dataProductIds: [], glossaryIds: [], toolIds: [], toolGroupIds: [], hasRunBudget: false, maxTokensPerRun: '', maxLlmCalls: '', maxToolRounds: '', spendCapMessage: '', hasContextPolicy: false, cpMaxToolResultChars: '', cpPruneToolRounds: '', cpSummarizeWhenGt: '', cpKeepRecent: '', cpMaxRagChars: '', cpSummarizeMode: 'extractive', cpToolRetrieval: 'off', cpToolTopK: '', cpToolCore: '', requireRag: false, hitlMutating: false, piiPolicy: 'allow', sponsorId: '', sponsorInferred: false, sponsorOrphaned: false, aclEmails: '', aclGroups: '', orchChildren: [], orchSteps: [], hasTokenQuota: false, tqLimit: '', tqPeriod: 'day', tqPeriodDays: '30', tqTimezone: 'UTC' };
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
        requireRag: !!a.requireRagCitation,
        hitlMutating: !!(a.toolHitl && (a.toolHitl.mutating || a.toolHitl.dangerous)),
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
    resetVersionState() {
      this.liveVersion = 0;
      this.hasPendingDraft = false;
      this.draftSavedAt = '';
      this.versions = [];
    },

    /* ── Agent versioning (docs/PLAN_AGENT_VERSIONING.md) ───────────── */
    async refreshVersions() {
      if (!this.editingId) return;
      this.versionsLoading = true;
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(this.editingId) + '/versions', { credentials: 'include' });
        if (res.ok) {
          const data = await res.json();
          this.liveVersion = data.liveVersionNumber || 0;
          this.hasPendingDraft = !!data.hasPendingDraft;
          this.draftSavedAt = data.draftSavedAt || '';
          this.versions = Array.isArray(data.versions) ? data.versions : [];
        }
      } catch (_e) { /* keep previous state */ } finally {
        this.versionsLoading = false;
      }
    },
    async publishDraft() {
      if (!this.editingId || !this.hasPendingDraft) return;
      const ok = await window.gmConfirm({
        title: this.t('agents.publishTitle', 'Publish draft'),
        message: this.t('agents.publishConfirm', 'Publish the pending draft? The current live config stays in the version history as a recoverable version.'),
        confirmText: this.t('agents.publishNow', 'Publish'),
        cancelText: this.t('common.cancel', 'Cancel'),
      });
      if (!ok) return;
      this.publishing = true;
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(this.editingId) + '/publish', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({}),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          if (res.status === 409 && data.code === 'eval_hard_gate') {
            const warn = data.eval_warning || {};
            await this.showHardGateBlocked(warn);
            return;
          }
          this.error = data.error || 'Could not publish.';
          window.gmToast && window.gmToast({ message: this.error, type: 'error' });
          return;
        }
        await this.refreshVersions();
        await this.reloadAgentIntoForm();
        window.gmToast && window.gmToast({ message: this.t('agents.publishedToast', 'Draft published as a new version'), type: 'success' });
      } catch (_e) {
        this.error = 'An error occurred. Try again.';
        window.gmToast && window.gmToast({ message: this.error, type: 'error' });
      } finally {
        this.publishing = false;
      }
    },
    async discardDraft() {
      if (!this.editingId) return;
      const ok = await window.gmConfirm({
        title: this.t('agents.discardDraftTitle', 'Discard draft'),
        message: this.t('agents.discardDraftConfirm', 'The pending draft will be discarded. The live version is not affected.'),
        confirmText: this.t('agents.discardDraft', 'Discard draft'),
        cancelText: this.t('common.cancel', 'Cancel'),
        danger: true,
      });
      if (!ok) return;
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(this.editingId) + '/draft', { method: 'DELETE', credentials: 'include' });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          this.error = data.error || 'Could not discard the draft.';
          return;
        }
        await this.refreshVersions();
        await this.reloadAgentIntoForm();
        window.gmToast && window.gmToast({ message: this.t('agents.draftDiscardedToast', 'Draft discarded'), type: 'success' });
      } catch (_e) {
        this.error = 'An error occurred. Try again.';
      }
    },
    async restoreVersion(v) {
      if (!this.editingId || !v) return;
      const n = v.versionNumber;
      const ok = await window.gmConfirm({
        title: this.t('agents.restoreTitle', 'Restore version {n}').replace('{n}', String(n)),
        message: this.t('agents.restoreConfirm', 'Version {n} will be applied to the live agent as a new version (v{n2}). The current live config stays in the history.', { n: String(n), n2: String((this.liveVersion || 0) + 1) }),
        confirmText: this.t('agents.restoreNow', 'Restore'),
        cancelText: this.t('common.cancel', 'Cancel'),
      });
      if (!ok) return;
      this.publishing = true;
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(this.editingId) + '/versions/' + encodeURIComponent(n) + '/restore', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ notes: this.t('agents.restoredFromNotes', 'Restored from v{n}').replace('{n}', String(n)) }),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          if (res.status === 409 && data.code === 'eval_hard_gate') {
            await this.showHardGateBlocked(data.eval_warning || {});
            return;
          }
          if (res.status === 409 && data.code === 'already_live') {
            window.gmToast && window.gmToast({ message: this.t('agents.alreadyLiveToast', 'That version is already live'), type: 'info' });
            return;
          }
          this.error = data.error || 'Could not restore the version.';
          window.gmToast && window.gmToast({ message: this.error, type: 'error' });
          return;
        }
        await this.refreshVersions();
        await this.reloadAgentIntoForm();
        window.gmToast && window.gmToast({ message: this.t('agents.restoredToast', 'Version {n} restored').replace('{n}', String(n)), type: 'success' });
      } catch (_e) {
        this.error = 'An error occurred. Try again.';
      } finally {
        this.publishing = false;
      }
    },
    async showVersionDetail(v) {
      if (!this.editingId || !v) return;
      try {
        const res = await fetch('/api/v1/agents/' + encodeURIComponent(this.editingId) + '/versions/' + encodeURIComponent(v.versionNumber), { credentials: 'include' });
        if (!res.ok) return;
        const data = await res.json();
        const snap = data.configSnapshot || {};
        const lines = [];
        const add = (label, val) => lines.push(label + ': ' + (val == null || val === '' ? '—' : val));
        add(this.t('common.name', 'Name'), data.configSnapshot?.name);
        add(this.t('agents.systemPrompt', 'System prompt'), data.configSnapshot?.system_prompt ? String(data.configSnapshot.system_prompt).slice(0, 400) : '—');
        add(this.t('common.tokenQuota', 'Token quota (FinOps)'), data.configSnapshot?.token_quota ? JSON.stringify(data.configSnapshot.token_quota) : '—');
        add(this.t('agents.reasoningEffort', 'Reasoning effort'), data.configSnapshot?.reasoning_effort || '—');
        const detail = lines.join('\n');
        await window.gmConfirm({
          title: this.t('agents.versionDetailTitle', 'Version {n} snapshot').replace('{n}', String(v.versionNumber)),
          message: detail,
          confirmText: this.t('common.close', 'Close'),
          cancelText: this.t('agents.restore', 'Restore'),
          infoOnly: true,
        });
      } catch (_e) { /* silent */ }
    },
    versionLabel(v) {
      const when = v.createdAt ? new Date(v.createdAt) : null;
      const date = when && !isNaN(when.getTime())
        ? when.toLocaleString(window.i18nLocale === 'es' ? 'es' : 'en', { dateStyle: 'short', timeStyle: 'short' })
        : '';
      return 'v' + v.versionNumber + ' · ' + this.t('agents.versionSource_' + (v.source || 'publish'), v.source || '') + (date ? ' · ' + date : '');
    },
    versionEvalLabel(v) {
      if (!v.evalRuns) return '';
      const pct = v.avgPassRate != null ? Math.round(v.avgPassRate * 100) + '%' : '—';
      return v.evalRuns + ' · ' + pct;
    },
    isLiveVersion(v) {
      return v.versionNumber === this.liveVersion;
    },
    get draftBadgeLabel() {
      return this.hasPendingDraft
        ? this.t('agents.draftPending', 'Draft pending')
        : this.t('agents.inSync', 'Live');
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

    /* ── Tool pickers ───────────────────────────────────────────────── */
    toolsInGroup(groupId) {
      const gid = this.normUUID(groupId);
      return (this.tools || []).filter((t) => this.normUUID(t.groupId) === gid);
    },
    get sortedToolGroups() {
      const rank = (g) => {
        const s = String(g.slug || '');
        if (s === 'gratia-platform-read') return 0;
        if (s === 'gratia-platform-write') return 1;
        if (s === 'ungrouped') return 90;
        return g.isSystem ? 10 : 20;
      };
      return [...(this.toolGroups || [])].sort((a, b) => {
        const d = rank(a) - rank(b);
        if (d !== 0) return d;
        return String(a.name || '').localeCompare(String(b.name || ''));
      });
    },
    get formEffectiveToolCount() {
      const ids = new Set();
      for (const gid of this.form.toolGroupIds || []) {
        for (const t of this.toolsInGroup(gid)) ids.add(this.normUUID(t.id));
      }
      for (const tid of this.form.toolIds || []) ids.add(this.normUUID(tid));
      return ids.size;
    },
    pickerQuery() {
      return String(this.toolPickerQuery || '').trim().toLowerCase();
    },
    groupMatchesPicker(g) {
      const q = this.pickerQuery();
      if (!q) return true;
      const hay = `${g.name || ''} ${g.slug || ''}`.toLowerCase();
      if (hay.includes(q)) return true;
      return this.toolsInGroup(g.id).some((t) => String(t.name || '').toLowerCase().includes(q));
    },
    filteredToolsInGroup(groupId) {
      const q = this.pickerQuery();
      const tools = this.toolsInGroup(groupId);
      if (!q) return tools;
      const g = (this.toolGroups || []).find((x) => this.normUUID(x.id) === this.normUUID(groupId));
      if (g && `${g.name || ''} ${g.slug || ''}`.toLowerCase().includes(q)) return tools;
      return tools.filter((t) => String(t.name || '').toLowerCase().includes(q));
    },
    isGroupExpanded(groupId) {
      const gid = this.normUUID(groupId);
      if (this.pickerQuery()) return true;
      if (Object.prototype.hasOwnProperty.call(this.expandedToolGroups, gid)) {
        return !!this.expandedToolGroups[gid];
      }
      // Large groups start collapsed; small ones open.
      return this.toolsInGroup(gid).length <= 8;
    },
    toggleGroupExpanded(groupId) {
      const gid = this.normUUID(groupId);
      const next = !this.isGroupExpanded(gid);
      this.expandedToolGroups = { ...this.expandedToolGroups, [gid]: next };
    },
    toolInBoundGroup(tool) {
      return (this.form.toolGroupIds || []).includes(this.normUUID(tool.groupId));
    },
    toolSelected(tool) {
      const id = this.normUUID(tool.id);
      return this.toolInBoundGroup(tool) || (this.form.toolIds || []).includes(id);
    },
    toggleFormKnowledge(id) {
      const cur = this.form.knowledgeIds || [];
      this.form.knowledgeIds = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
    },
    isMemoryBound(memoryId) {
      const mid = this.normUUID(memoryId);
      return (this.form.memoryBindings || []).some((b) => b.memory_id === mid);
    },
    memoryAccess(memoryId) {
      const mid = this.normUUID(memoryId);
      const b = (this.form.memoryBindings || []).find((x) => x.memory_id === mid);
      return b ? b.access : 'read';
    },
    toggleFormMemory(memoryId, checked) {
      const mid = this.normUUID(memoryId);
      let next = [...(this.form.memoryBindings || [])];
      if (!checked) {
        next = next.filter((b) => b.memory_id !== mid);
      } else if (!next.some((b) => b.memory_id === mid)) {
        next.push({ memory_id: mid, access: 'read' });
      }
      this.form.memoryBindings = next;
      this.checkDirty();
    },
    setFormMemoryAccess(memoryId, access) {
      const mid = this.normUUID(memoryId);
      this.form.memoryBindings = (this.form.memoryBindings || []).map((b) => (
        b.memory_id === mid ? { ...b, access: access === 'write' ? 'write' : 'read' } : b
      ));
      this.checkDirty();
    },
    async saveMemoryBindings(agentId) {
      const bindings = (this.form.memoryBindings || []).map((b) => ({
        memory_id: b.memory_id,
        access: b.access === 'write' ? 'write' : 'read',
      }));
      const res = await fetch('/api/v1/agents/' + encodeURIComponent(agentId) + '/memory-bindings', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ bindings }),
      });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new Error(data.error || ('HTTP ' + res.status));
      }
    },
    toggleFormDataProduct(id) {
      const cur = this.form.dataProductIds || [];
      this.form.dataProductIds = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
    },
    toggleFormGlossary(id) {
      const cur = this.form.glossaryIds || [];
      this.form.glossaryIds = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
    },
    toggleFormTool(id) {
      const tool = (this.tools || []).find((t) => this.normUUID(t.id) === id);
      if (tool && this.toolInBoundGroup(tool)) return;
      const cur = this.form.toolIds || [];
      this.form.toolIds = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
    },
    toggleFormToolGroup(id) {
      const cur = this.form.toolGroupIds || [];
      const next = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
      this.form.toolGroupIds = next;
      // Drop direct picks that are now covered by a bound group.
      const covered = new Set();
      for (const gid of next) {
        for (const t of this.toolsInGroup(gid)) covered.add(this.normUUID(t.id));
      }
      this.form.toolIds = (this.form.toolIds || []).filter((tid) => !covered.has(tid));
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
      if (typeof f.requireRag === 'boolean') body.require_rag_citation = f.requireRag;
      body.tool_hitl_mutating = !!f.hitlMutating;
      body.pii_policy = f.piiPolicy === 'deny' ? 'deny' : 'allow';
      if (f.hasRunBudget) {
        const rb = {};
        const mtr = parseFloat(f.maxTokensPerRun);
        if (!isNaN(mtr)) rb.max_tokens_per_run = Math.round(mtr);
        const mlc = parseFloat(f.maxLlmCalls);
        if (!isNaN(mlc)) rb.max_llm_calls = Math.round(mlc);
        const mtr2 = parseFloat(f.maxToolRounds);
        if (!isNaN(mtr2)) rb.max_tool_rounds = Math.round(mtr2);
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
      if (f.hasContextPolicy) {
        const cp = {};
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
        if (Object.keys(cp).length) body.context_policy = cp;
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
                : '/admin/operate/eval-suites';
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
      window.location.href = '/admin/build/playground?agent=' + encodeURIComponent(this.editingId);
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
        window.location.href = warn.run_id ? this.evalRunHref(warn) : '/admin/operate/eval-suites';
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
      if (!id) return '/admin/operate/eval-runs';
      return '/admin/operate/eval-runs?run_id=' + encodeURIComponent(id);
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
  }));
});