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
        deleteTarget: null,
        error: '',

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
        // Deep-link compat: ?edit=<id> now routes to the dedicated editor page.
        const editId = new URLSearchParams(window.location.search).get('edit');
        if (editId) {
          window.location.replace('/admin/build/agents/edit?id=' + encodeURIComponent(editId));
          return;
        }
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

        /* ---- Navigation to the dedicated editor page ---- */
        gotoEdit(target) {
          if (target === 'new') {
            window.location.href = '/admin/build/agents/edit?id=new';
            return;
          }
          window.location.href = '/admin/build/agents/edit?id=' + encodeURIComponent(target.id);
        },
        gotoTry(a) {
          if (!a || !a.id) return;
          window.location.href = '/admin/build/agents/edit?id=' + encodeURIComponent(a.id) + '&try=1';
        },
        gotoDuplicate(a) {
          window.location.href = '/admin/build/agents/edit?id=new&from=' + encodeURIComponent(a.id);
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
          const ok = await window.gmConfirm({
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
        /* ---- Avatar (list rendering) ---- */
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
      }));
    });
