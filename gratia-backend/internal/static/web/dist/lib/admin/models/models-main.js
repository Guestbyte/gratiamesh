/* g2ModelsMainPart — mixin for g2Models */
(function () {
  window.g2ModelsMainPart = function () {
    return {
    models: [],
    providers: [],
    gratiaProviders: [],
    gratiaProvidersLoading: false,
    gratiaProvidersError: '',
    gratiaProvidersSaving: false,
    gratiaProviderModalOpen: false,
    gratiaProviderEditing: false,
    gratiaProviderEditingId: '',
    gratiaProviderTestingId: '',
    gratiaProviderForm: { displayName: '', name: '', kind: '', apiKey: '', enabled: true },
    gratiaProviderKeyMask: '••••••••••••',
    gratiaProviderFormError: '',
    providersLoading: false,
    activeTab: 'models',
    catalogItems: [],
    catalogLoading: false,
    catalogError: '',
    catalogQ: '',
    catalogProvider: '',
    catalogCapability: '',
    catalogRegistered: '',
    catalogPageToken: '',
    catalogNextToken: '',
    bifrostMirrorRequired: true,
    bifrostProviders: [],
    bifrostKeys: [],
    providersListLoading: false,
    providersSaving: false,
    providersError: '',
    providerModalOpen: false,
    keyModalOpen: false,
    providerForm: { name: '' },
    providerFormError: '',
    keyForm: { provider: '', name: '', value: '', models: '*' },
    keyFormError: '',
    loading: true,
    saving: false,
    testing: false,
    q: '',
    typeFilter: '',
    providerFilter: '',
    statusFilter: '',
    selectedIds: [],
    page: 1,
    limit: 50,
    modalOpen: false,
    editing: false,
    duplicating: false,
    editingId: '',
    testResult: null,
    error: '',
    // Avatar state (edit-only field), same pattern as agents.js.
    avatarUrl: '',
    avatarDirty: false,
    avatarFile: null,
    avatarObjectUrl: '',
    avatarError: '',
    deleteTarget: null,
    refs: null,
    usageStats: {},
    usageRequests: [],
    form: { type: 'llm', name: '', provider: '', modelName: '', baseUrl: '', maxInput: '', maxOutput: '', temperature: '', reasoningEffort: '', region: '', capTools: false, capVision: false, capReasoning: false, enabled: true, hasTokenQuota: false, tqLimit: '', tqPeriod: 'day', tqPeriodDays: '30', tqTimezone: 'UTC' },
    get refsAgents() { return (this.refs && this.refs.agents) || []; },
    get refsKnowledge() { return (this.refs && this.refs.knowledge) || []; },
    get refsCountLabel() {
      const n = this.form.type === 'embeddings' ? this.refsKnowledge.length
        : (this.form.type === 'decisions' ? 0 : this.refsAgents.length);
      return n ? `(${n})` : '';
    },
    get usageTokensLabel() {
      const st = this.usageStats || {};
      const tin = Number(st.tokens_in || 0);
      const tout = Number(st.tokens_out || 0);
      const tt = Number(st.tokens_total || tin + tout);
      return tt > 0 ? `${tt.toLocaleString()} (${tin}+${tout})` : '0';
    },

    get providerOptions() {
      const fromGratia = (this.gratiaProviders || []).map((p) => p.name).filter(Boolean);
      const merged = [...new Set([...fromGratia, ...(this.providers || []), ...window.g2ModelsFallbackProviders])].sort();
      return merged;
    },
    providerHasSharedKey(name) {
      const provider = (name || '').trim();
      if (!provider) return false;
      return (this.gratiaProviders || []).some((p) => p.name === provider && p.has_api_key && p.enabled !== false);
    },
    get countEnabled() { return this.models.filter((m) => m.enabled).length; },
    countType(t) { return this.models.filter((m) => this.type(m) === t).length; },

    type(m) {
      const t = window.g2ModelsParseLlmExtra(m)?.gm?.type;
      if (t === 'embeddings') return 'embeddings';
      if (t === 'decisions' || t === 'decision') return 'decisions';
      return 'llm';
    },
    typeLabel(m) {
      const t = this.type(m);
      if (t === 'embeddings') return 'Embedding';
      if (t === 'decisions') return 'Decision';
      return 'LLM';
    },
    modelName(m) {
      const mn = m.modelName || m.model_name || '';
      return (mn && mn !== 'undefined') ? mn : (m.name || '');
    },
    baseURL(m) { return window.g2ModelsPgText(m.baseURL ?? m.base_url) ? window.g2ModelsPgText(m.baseURL ?? m.base_url) : '—'; },
    canDelete(m) {
      if (!m) return true;
      if (m.can_delete != null) return Boolean(m.can_delete);
      return Number(m.agent_count ?? 0) === 0 && Number(m.knowledge_count ?? 0) === 0;
    },

    get providerFilterOptions() {
      const set = this.models.map((m) => m.provider || '').filter(Boolean);
      const merged = [...new Set([...this.providerOptions, ...set])].sort();
      return merged;
    },

    get catalogProviderOptions() {
      const fromGratia = (this.gratiaProviders || []).map((p) => p.name).filter(Boolean);
      return [...new Set([...fromGratia, ...(this.providers || []), ...window.g2ModelsFallbackProviders])].sort();
    },

    get filteredModels() {
      const q = this.q.trim().toLowerCase();
      return this.models.filter((m) => {
        if (q && !`${m.name} ${m.provider} ${this.modelName(m)}`.toLowerCase().includes(q)) return false;
        if (this.typeFilter && this.type(m) !== this.typeFilter) return false;
        if (this.providerFilter && (m.provider || '') !== this.providerFilter) return false;
        if (this.statusFilter === 'enabled' && !m.enabled) return false;
        if (this.statusFilter === 'disabled' && m.enabled) return false;
        return true;
      });
    },

    get pagedModels() {
      const from = (this.page - 1) * this.limit;
      return this.filteredModels.slice(from, from + this.limit);
    },

    get allSelected() {
      return this.pagedModels.length > 0 && this.pagedModels.every((m) => this.selectedIds.includes(m.id));
    },

    get range() {
      if (!this.filteredModels.length) return '';
      const from = (this.page - 1) * this.limit + 1;
      const to = Math.min(this.page * this.limit, this.filteredModels.length);
      return `${from}–${to} of ${this.filteredModels.length}`;
    },

    toggleSelect(id) {
      this.selectedIds = this.selectedIds.includes(id)
        ? this.selectedIds.filter((x) => x !== id)
        : [...this.selectedIds, id];
    },
    toggleAll(checked) {
      this.selectedIds = checked ? this.pagedModels.map((m) => m.id) : [];
    },
    clearSelection() { this.selectedIds = []; },

    async bulkDelete() {
      const ids = this.selectedIds;
      if (!ids.length) return;
      const undoable = ids.filter((id) => this.canDelete(this.models.find((m) => m.id === id)));
      if (ids.length !== undoable.length) {
        this.error = 'Some selected models are in use and cannot be deleted.';
        return;
      }
      const ok = await window.gmConfirm({
        message: `Delete ${ids.length} model${ids.length > 1 ? 's' : ''}? This can't be undone.`,
        title: 'Delete models',
        confirmText: 'Delete',
        danger: true,
      });
      if (!ok) return;
      this.saving = true;
      try {
        await Promise.all(ids.map((id) => fetch('/api/v1/llm/' + id, { method: 'DELETE', credentials: 'include' })));
      } catch (_e) {
        /* best effort; reload reflects outcome */
      } finally {
        this.saving = false;
        this.selectedIds = [];
        await this.load();
      }
    },

    setTypeFilter(t) { this.typeFilter = t; this.selectedIds = []; this.page = 1; },
    setStatusFilter(s) { this.statusFilter = s; this.selectedIds = []; this.page = 1; },
    changePage(delta) { this.page = Math.max(1, this.page + delta); },

    async load() {
      this.loading = true;
      this.page = 1;
      try {
        const settingsRes = await fetch('/api/v1/app-settings', { credentials: 'include' });
        if (settingsRes.ok) {
          const settings = await settingsRes.json();
          this.bifrostMirrorRequired = settings.bifrost_mirror_required === true;
        }
        const res = await fetch('/api/v1/llm', { credentials: 'include' });
        this.models = res.ok ? await res.json() : [];
        if (typeof this.loadPoolHealths === 'function') this.loadPoolHealths();
      } catch (_e) {
        this.models = [];
      } finally {
        this.loading = false;
      }
      this.loadGratiaProviders();
      this.loadProviders();
      const editId = new URLSearchParams(window.location.search).get('edit');
      if (editId) {
        const model = (this.models || []).find((m) => String(m.id) === String(editId));
        if (model) this.openEdit(model);
        const url = new URL(window.location.href);
        url.searchParams.delete('edit');
        window.history.replaceState({}, '', url.pathname + url.search + url.hash);
      }
      if (typeof this.openTryFromQuery === 'function') this.openTryFromQuery();
    },

    async loadProviders() {
      this.providersLoading = true;
      try {
        const res = await fetch('/v1/providers', { credentials: 'include' });
        if (res.ok) {
          const data = await res.json();
          const list = Array.isArray(data) ? data : (data && (data.providers || data.items)) || [];
          const names = list.map((p) => p.provider || p.name || '').filter(Boolean);
          this.providers = [...new Set(names)].sort();
        }
      } catch (_e) {
        // fallback a la lista estática
      } finally {
        this.providersLoading = false;
      }
    },

    setTab(tab) {
      const next = ['models', 'discover', 'providers'].includes(tab) ? tab : 'models';
      this.activeTab = next;
      if (next === 'discover') this.loadCatalog(true);
      if (next === 'providers') this.loadGratiaProviders();
    },



    tqFrom(m) {
      const tq = m.tokenQuota || m.token_quota || null;
      if (!tq) return null;
      if (typeof tq === 'string') { try { return JSON.parse(tq); } catch { return null; } }
      return typeof tq === 'object' ? tq : null;
    },
    tqFields(m) {
      const tq = this.tqFrom(m);
      return {
        hasTokenQuota: !!tq,
        tqLimit: tq?.limit_tokens != null ? String(tq.limit_tokens) : '',
        tqPeriod: tq?.period || 'day',
        tqPeriodDays: tq?.period_days != null ? String(tq.period_days) : '30',
        tqTimezone: tq?.timezone || 'UTC',
      };
    },
    blankForm() {
      return { type: 'llm', name: '', provider: '', modelName: '', baseUrl: '', maxInput: '', maxOutput: '', temperature: '', reasoningEffort: '', region: '', capTools: false, capVision: false, capReasoning: false, enabled: true, hasTokenQuota: false, tqLimit: '', tqPeriod: 'day', tqPeriodDays: '30', tqTimezone: 'UTC' };
    },
    openCreate() {
      this.editing = false;
      this.duplicating = false;
      this.editingId = '';
      this.form = this.blankForm();
      this.resetAvatarState();
      this.error = '';
      this.testResult = null;
      this.refs = null;
      this.usageStats = {};
      this.usageRequests = [];
      this.loadProviders();
      this.loadGratiaProviders();
      this.modalOpen = true;
    },

    openEdit(m) {
      if (typeof this.isPool === 'function' && this.isPool(m)) {
        this.openPoolEdit(m);
        return;
      }
      this.editing = true;
      this.duplicating = false;
      this.editingId = m.id;
      this.resetAvatarState();
      this.avatarUrl = this.llmAvatarUrl(m);
      this.form = {
        type: this.type(m),
        name: m.name || '',
        provider: m.provider || '',
        modelName: this.modelName(m),
        baseUrl: window.g2ModelsPgText(m.baseURL ?? m.base_url),
        maxInput: window.g2ModelsPgInt(m.maxInputTokens ?? m.max_input_tokens) || '',
        maxOutput: window.g2ModelsPgInt(m.maxOutputTokens ?? m.max_output_tokens) || '',
        temperature: window.g2ModelsPgFloat(m.temperature) || '',
        reasoningEffort: window.g2ModelsPgText(m.reasoningEffort ?? m.reasoning_effort),
        region: (window.g2ModelsParseLlmExtra(m)?.gm?.region) || '',
        capTools: !!(window.g2ModelsParseLlmExtra(m)?.gm?.capabilities?.tools),
        capVision: !!(window.g2ModelsParseLlmExtra(m)?.gm?.capabilities?.vision),
        capReasoning: !!(window.g2ModelsParseLlmExtra(m)?.gm?.capabilities?.reasoning),
        enabled: window.g2ModelsPgBool(m.enabled) !== false,
        ...this.tqFields(m),
      };
      this.error = '';
      this.testResult = null;
      this.loadProviders();
      this.loadGratiaProviders();
      this.modalOpen = true;
      this.loadEditMeta(m.id, this.form.type);
    },

    openDuplicate(m) {
      this.editing = false;
      this.duplicating = true;
      this.editingId = '';
      this.resetAvatarState();
      this.form = {
        type: this.type(m),
        name: this.dupName(m.name || ''),
        provider: m.provider || '',
        modelName: this.modelName(m),
        baseUrl: window.g2ModelsPgText(m.baseURL ?? m.base_url),
        maxInput: window.g2ModelsPgInt(m.maxInputTokens ?? m.max_input_tokens) || '',
        maxOutput: window.g2ModelsPgInt(m.maxOutputTokens ?? m.max_output_tokens) || '',
        temperature: window.g2ModelsPgFloat(m.temperature) || '',
        reasoningEffort: window.g2ModelsPgText(m.reasoningEffort ?? m.reasoning_effort),
        enabled: window.g2ModelsPgBool(m.enabled) !== false,
        ...this.tqFields(m),
      };
      this.error = '';
      this.testResult = null;
      this.refs = null;
      this.usageStats = {};
      this.usageRequests = [];
      this.loadProviders();
      this.loadGratiaProviders();
      this.modalOpen = true;
    },

    async loadEditMeta(id) {
      this.refs = { agents: [], knowledge: [], canDelete: true };
      this.usageStats = {};
      this.usageRequests = [];
      try {
        const [rr, ur] = await Promise.all([
          fetch('/api/v1/llm/' + id + '/references', { credentials: 'include' }),
          fetch('/api/v1/llm/' + id + '/usage?limit=30', { credentials: 'include' }),
        ]);
        if (rr.ok) this.refs = await rr.json();
        if (ur.ok) {
          const data = await ur.json();
          this.usageStats = data.stats || {};
          this.usageRequests = data.requests || [];
        }
      } catch (_e) { /* keep empty panels */ }
    },
    fmtTs(ts) {
      if (!ts) return '—';
      const d = new Date(ts);
      return isNaN(d) ? '—' : d.toLocaleString();
    },
    usageRowTokens(r) {
      const tin = r.tokens_in ?? r.tokensIn ?? 0;
      const tout = r.tokens_out ?? r.tokensOut ?? 0;
      const total = r.tokens_total ?? tin + tout;
      return total > 0 ? `${Number(total).toLocaleString()} (${tin}+${tout})` : '—';
    },

    dupName(base) {
      const used = new Set(this.models.map((m) => m.name));
      if (!used.has(base)) return base + ' (copy)';
      let i = 2;
      while (used.has(`${base} (copy ${i})`)) i++;
      return `${base} (copy ${i})`;
    },

    buildPayload() {
      const p = this.form;
      const body = {
        name: p.name.trim(),
        type: p.type,
        provider: p.provider,
        model_name: p.modelName.trim(),
        enabled: !!p.enabled,
        max_input_tokens: Number(p.maxInput) || 0,
        max_output_tokens: Number(p.maxOutput) || 0,
        temperature: Number(p.temperature) || 0,
      };
      const re = (p.reasoningEffort || '').trim();
      if (re) body.reasoning_effort = re;
      else body.reasoning_effort = '';
      const baseUrl = p.baseUrl.trim();
      if (baseUrl) body.base_url = baseUrl;
      if (p.type === 'llm') {
        const caps = {};
        if (p.capTools) caps.tools = true;
        if (p.capVision) caps.vision = true;
        if (p.capReasoning) caps.reasoning = true;
        const gm = { type: 'llm' };
        if (Object.keys(caps).length) gm.capabilities = caps;
        if ((p.region || '').trim()) gm.region = p.region.trim().toLowerCase();
        body.extra = { gm };
      }
      if (p.hasTokenQuota) {
        const tq = {};
        const tl = parseInt(p.tqLimit, 10);
        if (!isNaN(tl) && tl > 0) {
          tq.limit_tokens = tl;
          if (p.tqPeriod === 'rolling_days') {
            tq.period = 'rolling_days';
            tq.period_days = parseInt(p.tqPeriodDays, 10) || 30;
          } else {
            tq.period = p.tqPeriod || 'day';
            tq.timezone = p.tqTimezone || 'UTC';
          }
        }
        if (Object.keys(tq).length) body.token_quota = tq;
      }
      return body;
    },

    async save() {
      if (!this.form.name.trim() || !this.form.provider || !this.form.modelName.trim()) {
        this.error = 'Name, provider and model name are required.';
        return;
      }
      if (!this.providerHasSharedKey(this.form.provider)) {
        this.error = this.t('models.providerCredentialRequired', 'This provider has no active credential; create it on the Providers tab first.');
        return;
      }
      this.saving = true;
      this.error = '';
      try {
        const url = this.editing ? '/api/v1/llm/' + this.editingId : '/api/v1/llm';
        const res = await fetch(url, {
          method: this.editing ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(this.buildPayload()),
        });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          this.error = data.error || 'Could not save the model.';
          return;
        }
        const saved = await res.json().catch(() => ({}));
        // Upload pending avatar after the model exists (edit or create).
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
        this.resetAvatarState();
        this.modalOpen = false;
        await this.load();
      } catch (_e) {
        this.error = 'An error occurred. Try again.';
      } finally {
        this.saving = false;
      }
    },

    async testConnection() {
      const provider = this.form.provider;
      const modelName = this.form.modelName.trim();
      if (!provider || !modelName) {
        this.testResult = { ok: false, msg: 'Provider and model name are required.' };
        return;
      }
      this.testing = true;
      this.testResult = null;
      try {
        const body = { provider, model_name: modelName, type: this.form.type };
        const baseUrl = this.form.baseUrl.trim();
        if (baseUrl) body.base_url = baseUrl;
        if (this.editing) body.llm_id = this.editingId;
        const res = await fetch('/api/v1/llm/test-connection', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(body),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          this.testResult = { ok: false, msg: data.error || 'Test connection failed.' };
          return;
        }
        const prov = (this.gratiaProviders || []).find((x) => x.name === provider);
        const viaDirect = prov && prov.upstream === 'direct';
        const viaLabel = viaDirect
          ? this.t('models.testConnectionViaDirect', 'direct upstream (OpenRouter)')
          : this.t('models.testConnectionViaBifrost', 'Bifrost');
        const decisionsRoute = this.t('models.testConnectionViaDecisions', 'OpenRouter Decisions API');
        this.testResult = {
          ok: !!data.success,
          msg: data.success
            ? (this.form.type === 'embeddings'
              ? this.t('models.testConnectionOkEmbed', 'Connection OK — embedding model responded via {route}.', { route: viaLabel })
              : this.form.type === 'decisions'
                ? this.t('models.testConnectionOkDecisions', 'Connection OK — decision model responded via {route}.', { route: decisionsRoute })
                : this.t('models.testConnectionOkChat', 'Connection OK — model responded via {route}.', { route: viaLabel }))
            : (data.error || 'Connection failed.'),
        };
      } catch (_e) {
        this.testResult = { ok: false, msg: 'Connection error while testing.' };
      } finally {
        this.testing = false;
      }
    },

    async toggle(m) {
      if (m.enabled && Number(m.pool_count || 0) > 0) {
        if (!window.confirm('This model is used by ' + m.pool_count + ' model pool(s). Disable it anyway?')) return;
      }
      try {
        const res = await fetch('/api/v1/llm/' + m.id + '/enabled', {
          method: 'PATCH',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ enabled: !m.enabled }),
        });
        if (res.ok) await this.load();
      } catch (_e) {}
    },

    openDelete(m) { this.deleteTarget = m; },

    async doDelete() {
      if (!this.deleteTarget) return;
      this.saving = true;
      try {
        const res = await fetch('/api/v1/llm/' + this.deleteTarget.id, { method: 'DELETE', credentials: 'include' });
        this.deleteTarget = null;
        await this.load();
      } catch (_e) {
        this.deleteTarget = null;
      } finally {
        this.saving = false;
      }
    },

    fmtDate(d) {
      if (!d) return '—';
      const dt = new Date(d);
      return isNaN(dt) ? '—' : dt.toLocaleDateString();
    },

    /* ---- Avatar (LLMs) ---- */
    llmAvatarUrl(m) {
      if (!m) return '';
      const url = m.avatarUrl || m.avatar_url || '';
      if (!url) return '';
      return url + (url.includes('?') ? '&' : '?') + 'v=' + encodeURIComponent(String(m.updatedAt || m.updated_at || ''));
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
      const res = await fetch('/api/v1/llm/' + agentId + '/avatar', {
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
        const res = await fetch('/api/v1/llm/' + this.editingId + '/avatar', {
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
    };
  };
})();
