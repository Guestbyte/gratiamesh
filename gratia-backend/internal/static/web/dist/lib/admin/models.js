document.addEventListener('alpine:init', () => {
  const FALLBACK_PROVIDERS = ['openai', 'anthropic', 'gemini', 'azure', 'groq', 'ollama', 'openrouter', 'custom'];

  function parseLlmExtra(m) {
    const raw = m && (m.extra ?? m.Extra);
    if (!raw) return {};
    if (typeof raw === 'object' && !Array.isArray(raw)) return raw;
    if (typeof raw !== 'string') return {};
    try {
      if (raw.startsWith('{') || raw.startsWith('[')) return JSON.parse(raw);
      return JSON.parse(atob(raw));
    } catch (_e) { return {}; }
  }

  function pgText(v) {
    if (v && typeof v === 'object' && 'String' in v) return v.String || '';
    return v || '';
  }
  function pgInt(v) {
    if (v && typeof v === 'object' && 'Int32' in v) return v.Int32 || 0;
    return v || 0;
  }
  function pgFloat(v) {
    if (v && typeof v === 'object' && 'Float64' in v) return v.Float64 !== undefined ? v.Float64 : 0;
    return v || 0;
  }
  function pgBool(v) {
    if (v && typeof v === 'object' && 'Bool' in v) return v.Bool;
    return Boolean(v);
  }

  window.Alpine.data('g2Models', () => ({
    helpSec: null,
    helpCatalog: {
      page: {
        titleKey: 'models.helpPageTitle', title: 'About Models',
        intros: [{ key: 'models.helpPageIntro', fallback: 'LLM and embedding models routed through Bifrost, with providers, keys and discovery.' }],
        fields: [
          { labelKey: 'models.tabModels', label: 'Models', textKey: 'models.helpModels', fallback: 'configured chat/embedding models with provider, quotas and usage.' },
          { labelKey: 'models.tabProviders', label: 'Providers', textKey: 'models.helpProviders', fallback: 'Bifrost providers and shared credentials (e.g. openrouter + API key).' },
          { labelKey: 'models.tabDiscover', label: 'Discover', textKey: 'models.helpDiscover', fallback: 'search the model catalog and register models from providers.' },
        ],
        noteKey: 'models.helpNote', noteFallback: 'Embedding models are used by knowledge indexing; chat models by agents and the playground.',
      },
      provider: {
        titleKey: 'models.helpProviderTitle', title: 'Create Provider',
        intros: [{ key: 'models.helpProviderIntro', fallback: 'Register a provider in Bifrost. Providers are the upstreams models are routed through.' }],
      },
      key: {
        titleKey: 'models.helpKeyTitle', title: 'Create Key',
        intros: [{ key: 'models.helpKeyIntro', fallback: 'Create an API key scoped to a provider. Used for Bifrost outbound calls.' }],
      },
      form: {
        titleKey: 'models.helpFormTitle', title: 'Model form',
        intros: [{ key: 'models.helpFormIntro', fallback: 'Configure a chat or embedding model: provider, model name, context limits, temperature and quotas.' }],
        fields: [
          { labelKey: 'models.type', label: 'Type', textKey: 'models.helpFormType', fallback: 'llm (chat) or embeddings (indexing).' },
          { labelKey: 'models.baseUrl', label: 'Base URL', textKey: 'models.helpFormBaseUrl', fallback: 'custom OpenAI-compatible endpoint (optional).' },
          { labelKey: 'models.quota', label: 'Token quota', textKey: 'models.helpFormQuota', fallback: 'optional daily/monthly cap for FinOps.' },
        ],
      },
      credential: {
        titleKey: 'models.helpCredentialTitle', title: 'Provider credential',
        intros: [{ key: 'models.helpCredentialIntro', fallback: 'Shared credentials (no provider object needed) that LLM models can reuse for routing.' }],
      },
      delete: {
        titleKey: 'models.helpDeleteTitle', title: 'Delete model',
        intros: [{ key: 'models.helpDeleteIntro', fallback: 'Removes the model. Models still used by agents or knowledge cannot be deleted until reassigned.' }],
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
    form: { type: 'llm', name: '', provider: '', modelName: '', baseUrl: '', maxInput: '', maxOutput: '', temperature: '', reasoningEffort: '', enabled: true, hasTokenQuota: false, tqLimit: '', tqPeriod: 'day', tqPeriodDays: '30', tqTimezone: 'UTC' },
    get refsAgents() { return (this.refs && this.refs.agents) || []; },
    get refsKnowledge() { return (this.refs && this.refs.knowledge) || []; },
    get refsCountLabel() {
      const n = this.form.type === 'embeddings' ? this.refsKnowledge.length : this.refsAgents.length;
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
      const merged = [...new Set([...fromGratia, ...(this.providers || []), ...FALLBACK_PROVIDERS])].sort();
      return merged;
    },
    providerHasSharedKey(name) {
      const provider = (name || '').trim();
      if (!provider) return false;
      return (this.gratiaProviders || []).some((p) => p.name === provider && p.has_api_key && p.enabled !== false);
    },
    get countEnabled() { return this.models.filter((m) => m.enabled).length; },
    countType(t) { return this.models.filter((m) => this.type(m) === t).length; },

    type(m) { return parseLlmExtra(m)?.gm?.type === 'embeddings' ? 'embeddings' : 'llm'; },
    typeLabel(m) { return this.type(m) === 'embeddings' ? 'Embedding' : 'LLM'; },
    modelName(m) {
      const mn = m.modelName || m.model_name || '';
      return (mn && mn !== 'undefined') ? mn : (m.name || '');
    },
    baseURL(m) { return pgText(m.baseURL ?? m.base_url) ? pgText(m.baseURL ?? m.base_url) : '—'; },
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
      return [...new Set([...fromGratia, ...(this.providers || []), ...FALLBACK_PROVIDERS])].sort();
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
        const res = await fetch('/api/v1/llm', { credentials: 'include' });
        this.models = res.ok ? await res.json() : [];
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

    async loadGratiaProviders() {
      this.gratiaProvidersLoading = true;
      this.gratiaProvidersError = '';
      try {
        const res = await fetch('/api/v1/llm/providers', { credentials: 'include', cache: 'no-store' });
        const data = res.ok ? await res.json() : [];
        if (!res.ok) {
          const err = typeof data === 'object' && data.error ? data.error : this.t('models.providersLoadFailed', 'Could not load providers.');
          this.gratiaProvidersError = err;
          this.gratiaProviders = [];
          return;
        }
        this.gratiaProviders = Array.isArray(data) ? data : [];
      } catch (_e) {
        this.gratiaProviders = [];
        this.gratiaProvidersError = this.t('models.providersLoadFailed', 'Could not load providers.');
      } finally {
        this.gratiaProvidersLoading = false;
      }
    },

    openGratiaProviderCreate() {
      this.gratiaProviderEditing = false;
      this.gratiaProviderEditingId = '';
      this.gratiaProviderForm = { displayName: '', name: '', kind: '', apiKey: '', enabled: true };
      this.gratiaProviderFormError = '';
      this.gratiaProviderModalOpen = true;
    },

    openGratiaProviderEdit(p) {
      this.gratiaProviderEditing = true;
      this.gratiaProviderEditingId = p.id;
      const hasKey = !!p.has_api_key;
      this.gratiaProviderForm = {
        displayName: p.display_name || p.name || '',
        name: p.name || '',
        kind: p.kind || '',
        apiKey: hasKey ? this.gratiaProviderKeyMask : '',
        enabled: p.enabled !== false,
      };
      this.gratiaProviderFormError = '';
      this.gratiaProviderModalOpen = true;
    },

    providerLabel(p) {
      return (p && (p.display_name || p.name)) || '';
    },
    providerLabelForId(id) {
      const p = (this.gratiaProviders || []).find((x) => x.name === id);
      return p ? this.providerLabel(p) : (id || '');
    },

    async saveGratiaProvider() {
      const name = (this.gratiaProviderForm.name || '').trim();
      const displayName = (this.gratiaProviderForm.displayName || '').trim();
      if (!name) {
        this.gratiaProviderFormError = this.t('models.providerIdRequired', 'Provider id is required. Bifrost and models route on it (openrouter).');
        return;
      }
      if (!this.gratiaProviderEditing && !(this.gratiaProviderForm.apiKey || '').trim()) {
        this.gratiaProviderFormError = this.t('models.providerApiKeyRequired', 'API key is required for a new provider credential.');
        return;
      }
      const body = {
        name,
        display_name: displayName,
        kind: (this.gratiaProviderForm.kind || '').trim() || undefined,
        enabled: !!this.gratiaProviderForm.enabled,
      };
      const apiKey = (this.gratiaProviderForm.apiKey || '').trim();
      if (apiKey && apiKey !== this.gratiaProviderKeyMask) body.api_key = apiKey;
      this.gratiaProvidersSaving = true;
      this.gratiaProviderFormError = '';
      try {
        const url = this.gratiaProviderEditing
          ? '/api/v1/llm/providers/' + encodeURIComponent(this.gratiaProviderEditingId)
          : '/api/v1/llm/providers';
        const res = await fetch(url, {
          method: this.gratiaProviderEditing ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(body),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          this.gratiaProviderFormError = data.error || this.t('models.providerSaveFailed', 'Could not save provider credential.');
          return;
        }
        this.gratiaProviderModalOpen = false;
        await this.loadGratiaProviders();
        if (window.gmToast) {
          window.gmToast({
            message: this.gratiaProviderEditing
              ? this.t('models.providerUpdated', 'Provider credential updated.')
              : this.t('models.providerCreated', 'Provider credential created.'),
            type: 'success',
          });
        }
      } catch (_e) {
        this.gratiaProviderFormError = this.t('models.providerSaveFailed', 'Could not save provider credential.');
      } finally {
        this.gratiaProvidersSaving = false;
      }
    },

    async testGratiaProvider(p) {
      if (!p || !p.id || this.gratiaProviderTestingId) return;
      this.gratiaProviderTestingId = p.id;
      try {
        const res = await fetch('/api/v1/llm/providers/' + encodeURIComponent(p.id) + '/test', {
          method: 'POST',
          credentials: 'include',
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          if (window.gmToast) {
            window.gmToast({
              message: data.error || this.t('models.providerTestFailed', 'Connection test failed.'),
              type: 'error',
            });
          }
          return;
        }
        if (window.gmToast) {
          const ok = !!data.success;
          window.gmToast({
            message: ok
              ? this.t('models.providerTestOk', 'Connection OK — credential is valid.')
              : this.t('models.providerTestInvalid', 'Connection failed: {detail}', { detail: data.error || 'unknown error' }),
            type: ok ? 'success' : 'warn',
          });
        }
      } catch (_e) {
        if (window.gmToast) {
          window.gmToast({ message: this.t('models.providerTestFailed', 'Connection test failed.'), type: 'error' });
        }
      } finally {
        this.gratiaProviderTestingId = '';
      }
    },

    async deleteGratiaProvider(p) {
      if (!p || !p.id) return;
      const ok = await window.gmConfirm({
        title: this.t('models.providersDelete', 'Delete provider'),
        message: this.t('models.gratiaProviderDeleteConfirm', 'Delete shared credential for {name}? LLMs using it must have their own key or another provider.', { name: p.name }),
        confirmText: this.t('common.delete', 'Delete'),
        danger: true,
      });
      if (!ok) return;
      this.gratiaProvidersSaving = true;
      try {
        const res = await fetch('/api/v1/llm/providers/' + encodeURIComponent(p.id), {
          method: 'DELETE',
          credentials: 'include',
        });
        if (!res.ok && res.status !== 204) {
          const data = await res.json().catch(() => ({}));
          this.gratiaProvidersError = data.error || this.t('models.providersDeleteFailed', 'Could not delete provider.');
          return;
        }
        await this.loadGratiaProviders();
      } catch (_e) {
        this.gratiaProvidersError = this.t('models.providersDeleteFailed', 'Could not delete provider.');
      } finally {
        this.gratiaProvidersSaving = false;
      }
    },

    catalogParams(reset) {
      const params = new URLSearchParams();
      params.set('page_size', '30');
      if (this.catalogProvider) params.set('provider', this.catalogProvider);
      if (this.catalogQ.trim()) params.set('q', this.catalogQ.trim());
      if (this.catalogCapability) params.set('capability', this.catalogCapability);
      if (this.catalogRegistered === 'yes') params.set('registered', 'true');
      if (this.catalogRegistered === 'no') params.set('registered', 'false');
      if (!reset && this.catalogPageToken) params.set('page_token', this.catalogPageToken);
      return params;
    },

    async loadCatalog(reset) {
      if (reset) {
        this.catalogPageToken = '';
        this.catalogItems = [];
      }
      this.catalogLoading = true;
      this.catalogError = '';
      try {
        const res = await fetch('/api/v1/llm/catalog?' + this.catalogParams(reset).toString(), { credentials: 'include' });
        const data = res.ok ? await res.json() : {};
        if (!res.ok) {
          this.catalogError = data.error || this.t('models.catalogLoadFailed', 'Could not load upstream catalog.');
          return;
        }
        const rows = data.data || [];
        this.catalogItems = reset ? rows : [...this.catalogItems, ...rows];
        this.catalogNextToken = data.next_page_token || '';
        if (data.provider && !this.catalogProvider) this.catalogProvider = data.provider;
      } catch (_e) {
        this.catalogError = this.t('models.catalogLoadFailed', 'Could not load upstream catalog.');
      } finally {
        this.catalogLoading = false;
      }
    },

    loadMoreCatalog() {
      if (!this.catalogNextToken || this.catalogLoading) return;
      this.catalogPageToken = this.catalogNextToken;
      return this.loadCatalog(false);
    },

    catalogTags(entry) {
      const tags = [...(entry.categories || [])];
      if (entry.recommendation) tags.unshift(entry.recommendation);
      return tags;
    },

    registerFromCatalog(entry) {
      const slug = (entry.provider_model_id || '').split('/').pop() || entry.provider_model_id || 'model';
      const safeName = slug.replace(/[^a-zA-Z0-9._-]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 48) || 'model';
      this.editing = false;
      this.duplicating = false;
      this.editingId = '';
      this.form = {
        type: (entry.capabilities && entry.capabilities.embeddings) ? 'embeddings' : 'llm',
        name: safeName,
        provider: entry.provider || '',
        modelName: entry.provider_model_id || '',
        baseUrl: '',
        maxInput: entry.context_length ? String(entry.context_length) : '',
        maxOutput: '',
        temperature: '',
        reasoningEffort: entry.suggested_reasoning_effort || '',
        enabled: true,
        hasTokenQuota: false,
        tqLimit: '',
        tqPeriod: 'day',
        tqPeriodDays: '30',
        tqTimezone: 'UTC',
      };
      this.error = '';
      this.testResult = null;
      this.refs = null;
      this.loadProviders();
      this.loadGratiaProviders();
      this.activeTab = 'models';
      this.modalOpen = true;
      if (window.gmToast && !this.providerHasSharedKey(entry.provider)) {
        window.gmToast({ message: this.t('models.missingProviderCredentialHint', 'This provider has no credential yet — add its API key on the Providers tab before saving.'), type: 'warn' });
      }
    },

    openEditFromCatalog(entry) {
      const id = entry && entry.registered_llm_id;
      if (!id) return;
      const m = (this.models || []).find((x) => String(x.id) === String(id));
      if (m) {
        this.activeTab = 'models';
        this.openEdit(m);
      }
    },

    providerName(p) {
      return (p && (p.provider || p.name)) || '';
    },
    keysFor(p) {
      const name = this.providerName(p);
      return (this.bifrostKeys || []).filter((k) => k.provider === name);
    },
    providerMeta(p) {
      const modelsN = (p.models || []).length;
      const keysN = this.keysFor(p).length;
      return this.t('models.providersMeta', '{models} models · {keys} keys', { models: modelsN, keys: keysN });
    },
    async loadBifrostProviders() {
      this.providersListLoading = true;
      this.providersError = '';
      try {
        const [pRes, kRes] = await Promise.all([
          fetch('/v1/providers', { credentials: 'include' }),
          fetch('/v1/providers/keys', { credentials: 'include' }),
        ]);
        const pdata = pRes.ok ? await pRes.json() : [];
        const kdata = kRes.ok ? await kRes.json() : [];
        this.bifrostProviders = Array.isArray(pdata) ? pdata : (pdata && (pdata.providers || pdata.items)) || [];
        this.bifrostKeys = Array.isArray(kdata) ? kdata : (kdata && (kdata.keys || kdata.items)) || [];
        if (!pRes.ok) {
          this.providersError = this.t('models.providersLoadFailed', 'Could not load providers.');
        }
      } catch (_e) {
        this.bifrostProviders = [];
        this.bifrostKeys = [];
        this.providersError = this.t('models.providersLoadFailed', 'Could not load providers.');
      } finally {
        this.providersListLoading = false;
      }
    },
    openProviderModal() {
      this.providerForm = { name: '' };
      this.providerFormError = '';
      this.providerModalOpen = true;
    },
    openKeyModal() {
      this.keyForm = { provider: '', name: '', value: '', models: '*' };
      this.keyFormError = '';
      this.keyModalOpen = true;
      if (!this.bifrostProviders.length) this.loadBifrostProviders();
    },
    async createProvider() {
      const name = (this.providerForm.name || '').trim();
      if (!name) {
        this.providerFormError = this.t('providers.nameRequired', 'Provider name is required.');
        return;
      }
      this.providersSaving = true;
      this.providerFormError = '';
      try {
        const res = await fetch('/v1/providers', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ provider: name }),
        });
        if (res.ok) {
          this.providerModalOpen = false;
          await this.loadBifrostProviders();
          await this.loadProviders();
          if (window.gmToast) window.gmToast({ message: this.t('providers.created', 'Provider created.'), type: 'success' });
          return;
        }
        const data = await res.json().catch(() => ({}));
        if (res.status === 409) {
          this.providerFormError = this.t('providers.conflict', 'Provider already exists (base providers cannot be created via POST).');
        } else {
          this.providerFormError = data.error || this.t('providers.createFailed', 'Could not create provider.');
        }
      } catch (_e) {
        this.providerFormError = this.t('providers.createFailed', 'Could not create provider.');
      } finally {
        this.providersSaving = false;
      }
    },
    async createKey() {
      const provider = (this.keyForm.provider || '').trim();
      const keyName = (this.keyForm.name || '').trim();
      const value = this.keyForm.value || '';
      if (!provider || !keyName || !value) {
        this.keyFormError = this.t('providers.keyRequired', 'Provider, key name and value are required.');
        return;
      }
      const models = String(this.keyForm.models || '*').split(',').map((s) => s.trim()).filter(Boolean);
      const body = {
        id: (crypto.randomUUID && crypto.randomUUID()) || String(Date.now()),
        name: keyName,
        value: { value, env_var: '', from_env: false },
        models: models.length ? models : ['*'],
        enabled: true,
      };
      this.providersSaving = true;
      this.keyFormError = '';
      try {
        const res = await fetch('/v1/providers/' + encodeURIComponent(provider) + '/keys', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(body),
        });
        if (res.ok) {
          this.keyModalOpen = false;
          await this.loadBifrostProviders();
          if (window.gmToast) window.gmToast({ message: this.t('providers.keyCreated', 'Key created.'), type: 'success' });
          return;
        }
        const data = await res.json().catch(() => ({}));
        this.keyFormError = data.error || this.t('providers.keyCreateFailed', 'Could not create key.');
      } catch (_e) {
        this.keyFormError = this.t('providers.keyCreateFailed', 'Could not create key.');
      } finally {
        this.providersSaving = false;
      }
    },
    async deleteProvider(p) {
      const name = this.providerName(p);
      if (!name) return;
      const ok = window.gmConfirm
        ? await window.gmConfirm({
            title: this.t('models.providersDelete', 'Delete provider'),
            message: this.t('models.providersDeleteConfirm', 'Delete provider {name}?', { name }),
            confirmText: this.t('common.delete', 'Delete'),
            danger: true,
          })
        : false;
      if (!ok) return;
      this.providersSaving = true;
      try {
        const res = await fetch('/v1/providers/' + encodeURIComponent(name), {
          method: 'DELETE',
          credentials: 'include',
        });
        if (!res.ok && res.status !== 204) {
          const data = await res.json().catch(() => ({}));
          this.providersError = data.error || this.t('models.providersDeleteFailed', 'Could not delete provider.');
          return;
        }
        await this.loadBifrostProviders();
        await this.loadProviders();
      } catch (_e) {
        this.providersError = this.t('models.providersDeleteFailed', 'Could not delete provider.');
      } finally {
        this.providersSaving = false;
      }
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
      return { type: 'llm', name: '', provider: '', modelName: '', baseUrl: '', maxInput: '', maxOutput: '', temperature: '', reasoningEffort: '', enabled: true, hasTokenQuota: false, tqLimit: '', tqPeriod: 'day', tqPeriodDays: '30', tqTimezone: 'UTC' };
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
        baseUrl: pgText(m.baseURL ?? m.base_url),
        maxInput: pgInt(m.maxInputTokens ?? m.max_input_tokens) || '',
        maxOutput: pgInt(m.maxOutputTokens ?? m.max_output_tokens) || '',
        temperature: pgFloat(m.temperature) || '',
        reasoningEffort: pgText(m.reasoningEffort ?? m.reasoning_effort),
        enabled: pgBool(m.enabled) !== false,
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
        baseUrl: pgText(m.baseURL ?? m.base_url),
        maxInput: pgInt(m.maxInputTokens ?? m.max_input_tokens) || '',
        maxOutput: pgInt(m.maxOutputTokens ?? m.max_output_tokens) || '',
        temperature: pgFloat(m.temperature) || '',
        reasoningEffort: pgText(m.reasoningEffort ?? m.reasoning_effort),
        enabled: pgBool(m.enabled) !== false,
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
        this.testResult = {
          ok: !!data.success,
          msg: data.success
            ? (this.form.type === 'embeddings' ? 'Connection OK — embedding model responded via Bifrost.' : 'Connection OK — model responded via Bifrost.')
            : (data.error || 'Connection failed.'),
        };
      } catch (_e) {
        this.testResult = { ok: false, msg: 'Connection error while testing.' };
      } finally {
        this.testing = false;
      }
    },

    async toggle(m) {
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
  }));
});
