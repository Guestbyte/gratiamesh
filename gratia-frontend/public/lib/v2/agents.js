    document.addEventListener('alpine:init', () => {
      window.Alpine.data('g2Agents', () => ({
        helpSec: null,
        helpCatalog: {
          page: {
            titleKey: 'agents.helpPageTitle', title: 'About Agents',
            intros: [{ key: 'agents.helpPageIntro', fallback: 'Configure AI agents: their LLM binding, system prompt, tools and knowledge grounding.' }],
            fields: [
              { labelKey: 'common.newAgent', label: 'New agent', textKey: 'agents.helpNew', fallback: 'creates an agent with an LLM binding, optional knowledge and tools.' },
              { labelKey: 'common.duplicateAgent', label: 'Duplicate', textKey: 'agents.helpDuplicate', fallback: 'copies config into a new agent — new LLM binding from a clean slate.' },
              { labelKey: 'agents.deleteTitle', label: 'Delete', textKey: 'agents.helpDelete', fallback: 'removes the agent and its runs; chat sessions that reference it are affected.' },
            ],
            noteKey: 'agents.helpNote', noteFallback: 'Agents appear across Build, Operate and end-user chat; keep descriptions useful for discovery.',
          },
          form: {
            titleKey: 'agents.helpFormTitle', title: 'Agent form',
            intros: [{ key: 'agents.helpFormIntro', fallback: 'Define identity, LLM binding, system prompt, tools, knowledge and memory settings.' }],
            fields: [
              { labelKey: 'common.tools', label: 'Tools', textKey: 'agents.helpFormTools', fallback: 'platform tools (MCP, API, SQL, RAG) exposed to the agent.' },
              { labelKey: 'common.knowledge', label: 'Knowledge', textKey: 'agents.helpFormKnowledge', fallback: 'knowledge bases used for retrieval grounding.' },
              { labelKey: 'agents.memory', label: 'Memory', textKey: 'agents.helpFormMemory', fallback: 'session memory persistence (DB-backed) and context window handling.' },
            ],
          },
          delete: {
            titleKey: 'agents.helpDeleteTitle', title: 'Delete agent',
            intros: [{ key: 'agents.helpDeleteIntro', fallback: 'Permanently removes the agent. Scheduled runs or webhooks referencing it will fail.' }],
          },
        },

        t(key, fallback, params) {
          return window.t ? window.t(key, fallback, params) : (fallback || key);
        },
        openHelp(sec) { this.helpSec = sec; },
        closeHelp() { this.helpSec = null; },
        helpMeta(sec) {
          const id = sec || this.helpSec;
          return (id && this.helpCatalog[id]) || null;
        },
        helpTitle(sec) {
          const m = this.helpMeta(sec);
          if (!m) return this.t('common.help', 'Help');
          return this.t(m.titleKey, m.title || 'Help');
        },
        agents: [],
        llms: [],
        knowledge: [],
        dataProducts: [],
        glossaryTerms: [],
        dataContractWarning: '',
        tools: [],
        toolGroups: [],
        toolPickerQuery: '',
        expandedToolGroups: {},
        loading: true,
        saving: false,
        q: '',
        typeFilter: '',
        statusFilter: '',
        hasBudgetFilter: '',
        knowledgeFilter: '',
        toolFilter: '',
        selectedIds: [],
        modalOpen: false,
        editing: false,
        duplicating: false,
        editingId: '',
        editEvalWarning: null,
        deleteTarget: null,
        error: '',
        // Avatar state (edit-only field): current remote URL (with cache
        // buster), locally picked file (not yet uploaded) and its object URL.
        avatarUrl: '',
        avatarDirty: false,
        avatarFile: null,
        avatarObjectUrl: '',
        avatarError: '',
        form: { name: '', type: 'leaf', llmId: '', temperature: '', reasoningEffort: '', description: '', systemPrompt: '', enabled: true, knowledgeIds: [], dataProductIds: [], glossaryIds: [], toolIds: [], toolGroupIds: [], hasRunBudget: false, maxTokensPerRun: '', maxLlmCalls: '', maxToolRounds: '', requireRag: false, orchChildren: [], orchSteps: [], hasTokenQuota: false, tqLimit: '', tqPeriod: 'day', tqPeriodDays: '30', tqTimezone: 'UTC' },

        get countEnabled() { return this.agents.filter((a) => a.enabled).length; },
        countType(t) { return this.agents.filter((a) => this.type(a) === t).length; },
        countHasBudget() { return this.agents.filter((a) => a.runBudget).length; },
        normUUID(v) {
          if (!v) return '';
          if (typeof v === 'string') return v;
          if (typeof v === 'object' && v.UUID) return String(v.UUID);
          return '';
        },
        knowledgeCount(a) { return Array.isArray(a.knowledgeIds) ? a.knowledgeIds.length : (a.knowledge_ids || []).length; },
        toolCount(a) {
          const eff = Array.isArray(a.effectiveToolIds) ? a.effectiveToolIds : (Array.isArray(a.toolIds) ? a.toolIds : []);
          return eff.length;
        },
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
        knowName(id) {
          const k = this.knowledge.find((x) => this.normUUID(x.id) === this.normUUID(id));
          return k ? (k.name || k.title || 'id') : 'id';
        },
        toolName(id) {
          const t = this.tools.find((x) => this.normUUID(x.id) === this.normUUID(id));
          return t ? (t.name || 'id') : 'id';
        },
        get knowledgeFilterOptions() {
          const ids = new Set();
          const out = [];
          for (const a of this.agents) {
            const arr = Array.isArray(a.knowledgeIds) ? a.knowledgeIds : (a.knowledge_ids || []);
            for (const id of arr) {
              const key = this.normUUID(id);
              if (key && !ids.has(key)) { ids.add(key); out.push({ id: key, name: this.knowName(key) }); }
            }
          }
          return out;
        },
        get toolFilterOptions() {
          const ids = new Set();
          const out = [];
          for (const a of this.agents) {
            const arr = Array.isArray(a.effectiveToolIds) ? a.effectiveToolIds : (Array.isArray(a.toolIds) ? a.toolIds : []);
            for (const id of arr) {
              const key = this.normUUID(id);
              if (key && !ids.has(key)) { ids.add(key); out.push({ id: key, name: this.toolName(key) }); }
            }
          }
          return out;
        },
        get allSelected() {
          const rows = this.filteredAgents;
          return rows.length > 0 && rows.every((a) => this.selectedIds.includes(a.id));
        },
        toggleSelect(id) {
          if (this.selectedIds.includes(id)) this.selectedIds = this.selectedIds.filter((x) => x !== id);
          else this.selectedIds = [...this.selectedIds, id];
        },
        toggleAll(checked) {
          this.selectedIds = checked ? this.filteredAgents.map((a) => a.id) : [];
        },
        type(a) {
          const t = String(a.agentType || '').trim();
          if (!t || t === 'simple_chat' || t === 'rag' || t === 'chat' || t === 'agent') return 'leaf';
          return t;
        },
        typeLabel(a) { return this.type(a); },
        typeBadge(a) {
          const t = this.type(a);
          return t === 'supervisor' ? 'g2-badge--warn' : (t === 'external' ? 'g2-badge--neutral' : 'g2-badge--brand');
        },
        llmName(id) {
          const key = this.normUUID(id);
          if (!key) return '—';
          const l = this.llms.find((x) => this.normUUID(x.id) === key);
          return l ? l.name : '—';
        },
        knowledgeCount(a) { return Array.isArray(a.knowledgeIds) ? a.knowledgeIds.length : (a.knowledge_ids || []).length; },
        fmtTemp(a) {
          const t = a.temperature;
          if (t == null) return 'LLM';
          const n = typeof t === 'object' && 'Float64' in t ? t.Float64 : Number(t);
          return Number.isFinite(n) ? n.toFixed(2) : 'LLM';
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
        truncate(s, n) {
          if (!s) return '—';
          const str = String(s);
          return str.length > n ? str.slice(0, n) + '…' : str;
        },
        evalRunHref(warn) {
          const id = warn?.run_id || warn?.runId || '';
          if (!id) return '/v2/operate/eval-runs';
          return '/v2/operate/eval-runs?run_id=' + encodeURIComponent(id);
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

        get filteredAgents() {
          const query = this.q.trim().toLowerCase();
          return this.agents.filter((a) => {
            if (query && !`${a.name} ${this.type(a)} ${a.description || ''}`.toLowerCase().includes(query)) return false;
            if (this.typeFilter && this.type(a) !== this.typeFilter) return false;
            if (this.statusFilter === 'enabled' && !a.enabled) return false;
            if (this.statusFilter === 'disabled' && a.enabled) return false;
            if (this.hasBudgetFilter === 'yes' && !a.runBudget) return false;
            if (this.hasBudgetFilter === 'no' && a.runBudget) return false;
            if (this.knowledgeFilter && !(Array.isArray(a.knowledgeIds) ? a.knowledgeIds : (a.knowledge_ids || [])).some((id) => this.normUUID(id) === this.knowledgeFilter)) return false;
            if (this.toolFilter && !(Array.isArray(a.effectiveToolIds) ? a.effectiveToolIds : (Array.isArray(a.toolIds) ? a.toolIds : [])).some((id) => this.normUUID(id) === this.toolFilter)) return false;
            return true;
          });
        },

        formModeChanged() {
          if (this.form.type === 'leaf' || this.form.type === 'external') {
            if (!this.form.temperature) this.form.temperature = '';
          }
        },

        async load() {
          this.loading = true;
          try {
            const res = await fetch('/api/v1/agents', { credentials: 'include' });
            this.agents = (res.ok ? await res.json() : []) || [];
          } catch (_e) {
            this.agents = [];
          }
          await Promise.all([this.loadLLMs(), this.loadKnowledge(), this.loadTools(), this.loadDataProducts(), this.loadGlossary()]);
          this.loading = false;
          const editId = new URLSearchParams(window.location.search).get('edit');
          if (editId) {
            const agent = this.agents.find((a) => String(a.id) === String(editId));
            if (agent) this.openEdit(agent);
            const url = new URL(window.location.href);
            url.searchParams.delete('edit');
            window.history.replaceState({}, '', url.pathname + url.search + url.hash);
          }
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

        openCreate() {
          this.editing = false;
          this.duplicating = false;
          this.editingId = '';
          this.editEvalWarning = null;
          this.dataContractWarning = '';
          this.error = '';
          this.resetAvatarState();
          this.form = { name: '', type: 'leaf', llmId: '', temperature: '', reasoningEffort: '', description: '', systemPrompt: '', enabled: true, knowledgeIds: [], dataProductIds: [], glossaryIds: [], toolIds: [], toolGroupIds: [], hasRunBudget: false, maxTokensPerRun: '', maxLlmCalls: '', maxToolRounds: '', hasContextPolicy: false, cpMaxToolResultChars: '', cpPruneToolRounds: '', cpSummarizeWhenGt: '', cpKeepRecent: '', cpMaxRagChars: '', cpSummarizeMode: 'extractive', cpToolRetrieval: 'off', cpToolTopK: '', cpToolCore: '', requireRag: false, orchChildren: [], orchSteps: [], hasTokenQuota: false, tqLimit: '', tqPeriod: 'day', tqPeriodDays: '30', tqTimezone: 'UTC' };
          this.toolPickerQuery = '';
          this.expandedToolGroups = {};
          this.modalOpen = true;
        },
        openEdit(a) {
          this.editing = true;
          this.duplicating = false;
          this.editingId = a.id;
          this.editEvalWarning = a.evalWarning || null;
          this.dataContractWarning = a.dataContractWarning || '';
          this.error = '';
          this.resetAvatarState();
          this.editingAgentIndicator = a.indicator || a.Indicator || '';
          this.avatarUrl = this.agentAvatarUrl(a);
          const mode = this.type(a);
          const budget = a.runBudget || null;
          const tq = this.tqFrom(a);
          const cp = this.cpFrom(a);
          this.form = {
            name: a.name || '',
            type: mode,
            llmId: this.normUUID(a.llmId),
            temperature: this.fmtTemp(a) === '—' || this.fmtTemp(a) === 'LLM' || a.temperature == null ? '' : String(a.temperature),
            reasoningEffort: this.fmtReasoning(a),
            description: a.description || '',
            systemPrompt: a.systemPrompt || '',
            enabled: a.enabled !== false,
            knowledgeIds: Array.isArray(a.knowledgeIds) ? a.knowledgeIds.map((id) => this.normUUID(id)).filter(Boolean) : [],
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
            orchChildren: mode === 'supervisor' ? this.orchIds(a, 'supervisor') : [],
            orchSteps: mode === 'chain' ? this.orchIds(a, 'chain') : [],
            hasTokenQuota: !!tq,
            tqLimit: tq?.limit_tokens != null ? String(tq.limit_tokens) : '',
            tqPeriod: tq?.period || 'day',
            tqPeriodDays: tq?.period_days != null ? String(tq.period_days) : '30',
            tqTimezone: tq?.timezone || 'UTC',
          };
          this.toolPickerQuery = '';
          this.expandedToolGroups = {};
          this.modalOpen = true;
        },
        openDuplicate(a) {
          this.editing = false;
          this.duplicating = true;
          this.editingId = '';
          this.editEvalWarning = null;
          this.dataContractWarning = '';
          this.error = '';
          this.resetAvatarState();
          this.editingAgentIndicator = '';
          const mode = this.type(a);
          const budget = a.runBudget || null;
          const tq = this.tqFrom(a);
          const cp = this.cpFrom(a);
          this.form = {
            name: this.dupName(a.name || ''),
            type: mode,
            llmId: this.normUUID(a.llmId),
            temperature: a.temperature == null ? '' : String(a.temperature),
            reasoningEffort: this.fmtReasoning(a),
            description: a.description || '',
            systemPrompt: a.systemPrompt || '',
            enabled: a.enabled !== false,
            knowledgeIds: Array.isArray(a.knowledgeIds) ? a.knowledgeIds.map((id) => this.normUUID(id)).filter(Boolean) : [],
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
            orchChildren: mode === 'supervisor' ? this.orchIds(a, 'supervisor') : [],
            orchSteps: mode === 'chain' ? this.orchIds(a, 'chain') : [],
            hasTokenQuota: !!tq,
            tqLimit: tq?.limit_tokens != null ? String(tq.limit_tokens) : '',
            tqPeriod: tq?.period || 'day',
            tqPeriodDays: tq?.period_days != null ? String(tq.period_days) : '30',
            tqTimezone: tq?.timezone || 'UTC',
          };
          this.toolPickerQuery = '';
          this.expandedToolGroups = {};
          this.modalOpen = true;
        },
        dupName(base) {
          const used = new Set(this.agents.map((a) => a.name));
          if (!used.has(base)) return base + ' (copy)';
          let i = 2;
          while (used.has(`${base} (copy ${i})`)) i++;
          return `${base} (copy ${i})`;
        },

        cpFrom(a) {
          const raw = a.contextPolicy || a.context_policy;
          if (!raw || typeof raw !== 'object') return null;
          return raw;
        },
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
                const goRun = await window.sofiaConfirm({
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
                    : '/v2/operate/eval-suites';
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
              await window.sofiaConfirm({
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
              const goRun = await window.sofiaConfirm({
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
            this.resetAvatarState();
            this.modalOpen = false;
            await this.load();
          } catch (_e) {
            this.error = 'An error occurred. Try again.';
          } finally {
            this.saving = false;
          }
        },

        openDelete(a) { this.deleteTarget = a; },
        async doDelete() {
          if (!this.deleteTarget) return;
          this.saving = true;
          try {
            await fetch('/api/v1/agents/' + this.deleteTarget.id, { method: 'DELETE', credentials: 'include' });
            this.deleteTarget = null;
            await this.load();
          } catch (_e) {
            this.deleteTarget = null;
          } finally {
            this.saving = false;
          }
        },
        async bulkDelete() {
          if (!this.selectedIds.length) return;
          const ok = await window.sofiaConfirm({
            title: 'Delete agents',
            message: `Delete ${this.selectedIds.length} agents? This can't be undone.`,
            confirmText: 'Delete',
            danger: true,
          });
          if (!ok) return;
          this.saving = true;
          try {
            await Promise.all(this.selectedIds.map((id) => fetch('/api/v1/agents/' + id, { method: 'DELETE', credentials: 'include' })));
            this.selectedIds = [];
            await this.load();
          } catch (_e) {
            this.error = 'Some agents could not be deleted.';
          } finally {
            this.saving = false;
          }
        },
        toggleFormKnowledge(id) {
          const cur = this.form.knowledgeIds || [];
          this.form.knowledgeIds = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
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
        orchModeNeedsPicker() { return this.form.type === 'supervisor' || this.form.type === 'chain'; },
        orchOptions() { return this.agents.filter((a) => String(a.id) !== String(this.editingId)); },
        toggleOrch(id, mode) {
          const key = mode === 'chain' ? 'orchSteps' : 'orchChildren';
          const cur = this.form[key] || [];
          this.form[key] = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
        },

        run(a) {
          window.location.href = '/v2/build/playground?agent=' + encodeURIComponent(a.id);
        },

        /* ---- Avatar (agents) ---- */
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
            await this.load();
          } catch (_e) {
            this.avatarError = 'Could not remove the avatar.';
          }
        },
      }));
    });
